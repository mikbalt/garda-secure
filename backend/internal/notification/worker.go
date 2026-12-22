package notification

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/push"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/settings"
)

const (
	// sendTimeout bounds one delivery attempt (dial + TLS + protocol).
	sendTimeout = 30 * time.Second
	// leaseFor is how long a claimed row stays invisible to other workers;
	// longer than sendTimeout so a slow send is never sent twice.
	leaseFor = sendTimeout + 30*time.Second
	// pollInterval is the fallback when no Redis wake-up arrives.
	pollInterval = 2 * time.Second
	// dbTimeout bounds the bookkeeping queries of one delivery.
	dbTimeout = 10 * time.Second
	// gaugeInterval is how often queue depth and unacknowledged SOS are sampled.
	gaugeInterval = 15 * time.Second
)

// Retry schedules (audit BE-R2). SOS keeps trying for at least 30 minutes:
// 10 s, 20 s, 30 s, then every 60 s; other events back off to 30 minutes and
// give up after 5 attempts (~42 min).
var (
	sosDelays      = []time.Duration{10 * time.Second, 20 * time.Second, 30 * time.Second}
	sosLaterDelay  = time.Minute
	sosMaxAttempts = 33 // 10+20+30 s + 29 × 60 s = 30 min of waiting
	normalDelays   = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}
)

// RetryDelay returns the wait before the next attempt after `attempts`
// failed attempts on a lane, or ok=false when the delivery should give up.
// An admin retry of a failed delivery therefore gets exactly one attempt.
func RetryDelay(lane string, attempts int) (time.Duration, bool) {
	if attempts < 1 {
		attempts = 1
	}
	if lane == LaneSOS {
		if attempts >= sosMaxAttempts {
			return 0, false
		}
		if attempts <= len(sosDelays) {
			return sosDelays[attempts-1], true
		}
		return sosLaterDelay, true
	}
	if attempts > len(normalDelays) {
		return 0, false
	}
	return normalDelays[attempts-1], true
}

// Worker sends queued deliveries with a pool of goroutines. Goroutine 0 only
// serves the SOS lane, so an SOS never waits behind a slow e-mail; the others
// serve SOS first, then the normal lane.
type Worker struct {
	db       *pgxpool.Pool // nil in unit tests (no gauges)
	store    deliveryStore
	rdb      *redis.Client
	config   func(context.Context) (settings.Channels, error)
	channels map[string]route
	notifier *Notifier
	workers  int
	log      zerolog.Logger

	poll       time.Duration
	heartbeat  metrics.Heartbeat
	wakeMu     sync.Mutex
	wakeCh     chan struct{}
	redisAlive bool
}

// NewWorker creates a dispatcher with the v1 channels (e-mail, WhatsApp).
// workers < 2 is raised to 2 (one goroutine is reserved for SOS).
func NewWorker(pool *pgxpool.Pool, rdb *redis.Client, st *settings.Store, n *Notifier, workers int, log zerolog.Logger) *Worker {
	if workers < 2 {
		workers = 2
	}
	return &Worker{
		db: pool, store: pgStore{pool}, rdb: rdb, config: st.Channels, channels: routes(senders()),
		notifier: n, workers: workers,
		log:    log.With().Str("component", "notification-worker").Logger(),
		poll:   pollInterval,
		wakeCh: make(chan struct{}),
	}
}

// route is how the worker sends on one channel and treats the outcome.
type route struct {
	send    func(context.Context, settings.Channels, *repository.Delivery) error
	counter *prometheus.CounterVec // sp_notifications_total or sp_push_sent_total
	// bestEffort (push): a gone target or a disabled transport drops the
	// delivery at once, and giving up raises neither an ops alert nor
	// sp_notifications_failed_total.
	bestEffort bool
}

func ruleRoute(ch Channel) route {
	return route{counter: metrics.Notifications, send: func(ctx context.Context, cfg settings.Channels, d *repository.Delivery) error {
		return ch.Send(ctx, cfg, d.Recipient, d.Subject, d.Body)
	}}
}

// routes routes every rule channel (F10) to its sender; push stays disabled
// until UsePush.
func routes(rules map[string]Channel) map[string]route {
	out := map[string]route{
		repository.ChannelWebPush: pushRoute(pushDisabled),
		repository.ChannelFCM:     pushRoute(pushDisabled),
	}
	for n, ch := range rules {
		out[n] = ruleRoute(ch)
	}
	return out
}

// SendTest delivers a test message immediately, bypassing the queue, so an
// admin can verify channel settings from the web UI.
func SendTest(ctx context.Context, st *settings.Store, channel, recipient string) error {
	spec, ok := Channels[channel]
	if !ok {
		return fmt.Errorf("%w: unsupported channel %q", ErrNotConfigured, channel)
	}
	ch := spec.New()
	cfg, err := st.Channels(ctx)
	if err != nil {
		return err
	}
	sctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return ch.Send(sctx, cfg, recipient, "GARDA test", "Test notification from GARDA / Notifikasi uji dari GARDA.")
}

// Heartbeat reports when a dispatch loop last made progress.
func (w *Worker) Heartbeat() time.Time { return w.heartbeat.Last() }

// Run dispatches until ctx is cancelled, then waits for in-flight sends to
// finish (each is bounded by sendTimeout) and returns.
func (w *Worker) Run(ctx context.Context) {
	w.heartbeat.Beat()
	initFailedSeries()
	var wg sync.WaitGroup
	for i := 0; i < w.workers; i++ {
		lanes := []string{LaneSOS, LaneNormal}
		if i == 0 {
			lanes = []string{LaneSOS}
		}
		wg.Add(1)
		go func(lanes []string) {
			defer wg.Done()
			w.loop(ctx, lanes)
		}(lanes)
	}
	wg.Add(1)
	go func() { defer wg.Done(); w.listen(ctx) }()
	if w.db != nil {
		wg.Add(1)
		go func() { defer wg.Done(); w.sampleGauges(ctx) }()
	}
	wg.Wait()
	w.log.Info().Msg("notification worker stopped")
}

// initFailedSeries creates the failure counter of every rule event at 0.
// Prometheus' increase() cannot see a series that is born at 1, so without
// this the first permanent failure of an event type after a worker start
// would not fire NotificationsFailing.
func initFailedSeries() {
	for _, types := range [][]string{EventTypes, OpsEventTypes} {
		for _, ev := range types {
			metrics.NotificationsFailed.WithLabelValues(ev)
		}
	}
}

// loop claims and sends due deliveries of its lanes (in priority order).
func (w *Worker) loop(ctx context.Context, lanes []string) {
	for ctx.Err() == nil {
		w.heartbeat.Beat()
		woken := w.wakeSignal() // taken before claiming so no wake-up is lost
		if w.claimAndSend(ctx, lanes) {
			continue
		}
		t := time.NewTimer(w.poll)
		select {
		case <-ctx.Done():
		case <-woken:
		case <-t.C:
		}
		t.Stop()
	}
}

// claimAndSend sends one due delivery of the first lane that has one.
func (w *Worker) claimAndSend(ctx context.Context, lanes []string) bool {
	for _, lane := range lanes {
		cctx, cancel := context.WithTimeout(ctx, dbTimeout)
		d, err := w.store.Claim(cctx, lane, leaseFor)
		cancel()
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error().Err(err).Str("lane", lane).Msg("claim delivery failed")
			}
			return false
		}
		w.deliver(d)
		return true
	}
	return false
}

// deliver sends one claimed delivery and records the outcome. It does not
// use the run context: on shutdown an in-flight send finishes (bounded by
// sendTimeout) instead of being cut off half-way.
func (w *Worker) deliver(d *repository.Delivery) {
	log := w.log.With().Str("id", d.ID).Str("event", d.EventType).Str("channel", d.Channel).
		Str("lane", d.Lane).Int("attempt", d.Attempts+1).Logger()
	if d.RequestID != nil {
		log = log.With().Str("request_id", *d.RequestID).Logger()
	}

	r, sendErr := w.send(d)

	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	if sendErr == nil {
		if err := w.store.MarkSent(ctx, d.ID); err != nil {
			log.Error().Err(err).Msg("mark sent failed (may be sent again after the lease)")
		}
		r.count(d, metrics.ResultSent)
		if d.EventType == EventSOS {
			// created_at is set in the transaction that raised the SOS.
			metrics.SOSDelivery.WithLabelValues(d.Channel).Observe(time.Since(d.CreatedAt).Seconds())
		}
		log.Info().Msg("notification sent")
		return
	}

	msg := sendErr.Error()
	if r.bestEffort && (errors.Is(sendErr, push.ErrGone) || errors.Is(sendErr, push.ErrDisabled)) {
		// The subscription/token is gone (already removed) or push was
		// switched off: retrying cannot help.
		if err := w.store.MarkFailed(ctx, d.ID, msg, nil); err != nil {
			log.Error().Err(err).Msg("mark failed failed")
		}
		r.count(d, metrics.ResultGone)
		log.Info().Str("error", msg).Msg("push target gone; delivery dropped")
		return
	}
	// A rule channel stores a reason code the dashboard translates (TAQ-146);
	// the raw error may hold provider response text and goes to the log only.
	stored := msg
	if !r.bestEffort {
		stored = FailureReason(sendErr)
		log = log.With().Str("reason", stored).Logger()
		var se *StatusError
		if errors.As(sendErr, &se) {
			log = log.With().Int("provider_status", se.Status).Int("provider_code", se.Code).Logger()
		}
	}
	attempts := d.Attempts + 1
	delay, retry := RetryDelay(d.Lane, attempts)
	if retry {
		next := time.Now().Add(delay)
		if err := w.store.MarkRetry(ctx, d.ID, stored, next); err != nil {
			log.Error().Err(err).Msg("mark retry failed")
		}
		r.count(d, metrics.ResultRetry)
		log.Warn().Str("error", msg).Dur("retry_in", delay).Msg("delivery failed; will retry")
		return
	}

	// An SOS that gives up tells the ops recipients, in the transaction that
	// records the failure: a failed SOS without its ops alert would never be
	// claimed again, so nobody would learn the alarm did not go out.
	var staged Staged
	var alert func(repository.DBTX) error
	if !r.bestEffort && d.EventType == EventSOS && w.notifier != nil {
		alert = func(db repository.DBTX) (err error) {
			staged, err = w.notifier.Stage(ctx, db, sosUndelivered(d, msg))
			return err
		}
	}
	if err := w.store.MarkFailed(ctx, d.ID, stored, alert); err != nil {
		log.Error().Err(err).Msg("mark failed failed (attempted again after the lease)")
		return
	}
	r.count(d, metrics.ResultFailed)
	log.Error().Str("error", msg).Msg("delivery failed permanently")
	if r.bestEffort {
		return // best effort: never an ops alert or a NotificationsFailing page
	}
	metrics.NotificationsFailed.WithLabelValues(d.EventType).Inc()
	if alert != nil {
		w.notifier.Wake(ctx, staged)
	}
}

// count records a delivery attempt in the route's counter.
func (r route) count(d *repository.Delivery, result string) {
	r.counter.WithLabelValues(d.Channel, d.EventType, result).Inc()
}

// sosUndelivered is the ops alert for an SOS delivery that gave up.
func sosUndelivered(d *repository.Delivery, reason string) Event {
	return Event{
		Type: EventOpsSOSUndelivered, DedupeKey: "ops:sos_failed:" + d.ID,
		Subject: "[OPS] SOS tidak terkirim / not delivered: " + d.Subject,
		Body: "Pengiriman ke / delivery to " + d.Channel + " " + d.Recipient + " gagal / gave up after " +
			strconv.Itoa(d.Attempts+1) + " attempts: " + reason +
			"\n\nHubungi lokasi secara langsung / contact the site directly.\n\n---\n" + d.Body,
	}
}

// send sends d on its channel's route; an unknown channel fails like a rule
// channel.
func (w *Worker) send(d *repository.Delivery) (route, error) {
	r, ok := w.channels[d.Channel]
	if !ok {
		return route{counter: metrics.Notifications}, errors.New("unsupported channel " + d.Channel)
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	cfg, err := w.config(ctx)
	if err != nil {
		return r, err
	}
	return r, r.send(ctx, cfg, d)
}

// ── Store ────────────────────────────────────────────────────────────────────

// deliveryStore is the worker's view of notification_log.
type deliveryStore interface {
	Claim(ctx context.Context, lane string, lease time.Duration) (*repository.Delivery, error)
	MarkSent(ctx context.Context, id string) error
	MarkRetry(ctx context.Context, id, msg string, next time.Time) error
	// MarkFailed records the give-up. also, when not nil, runs in the same
	// transaction: both commit or neither does.
	MarkFailed(ctx context.Context, id, msg string, also func(repository.DBTX) error) error
}

type pgStore struct{ db *pgxpool.Pool }

func (s pgStore) Claim(ctx context.Context, lane string, lease time.Duration) (*repository.Delivery, error) {
	return repository.ClaimDelivery(ctx, s.db, lane, lease)
}
func (s pgStore) MarkSent(ctx context.Context, id string) error {
	return repository.MarkDeliverySent(ctx, s.db, id)
}
func (s pgStore) MarkRetry(ctx context.Context, id, msg string, next time.Time) error {
	return repository.MarkDeliveryRetry(ctx, s.db, id, msg, next)
}
func (s pgStore) MarkFailed(ctx context.Context, id, msg string, also func(repository.DBTX) error) error {
	if also == nil {
		return repository.MarkDeliveryFailed(ctx, s.db, id, msg)
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := repository.MarkDeliveryFailed(ctx, tx, id, msg); err != nil {
			return err
		}
		return also(tx)
	})
}

// ── Wake-ups ─────────────────────────────────────────────────────────────────

// wakeSignal returns a channel closed by the next wake-up.
func (w *Worker) wakeSignal() <-chan struct{} {
	w.wakeMu.Lock()
	defer w.wakeMu.Unlock()
	return w.wakeCh
}

// broadcast wakes every waiting dispatch loop.
func (w *Worker) broadcast() {
	w.wakeMu.Lock()
	close(w.wakeCh)
	w.wakeCh = make(chan struct{})
	w.wakeMu.Unlock()
}

// listen turns Redis wake-ups into broadcasts. Without Redis the loops poll.
func (w *Worker) listen(ctx context.Context) {
	if w.rdb == nil {
		<-ctx.Done()
		return
	}
	w.redisAlive = true
	for ctx.Err() == nil {
		_, err := w.rdb.BRPop(ctx, time.Second, wakeKey).Result()
		switch {
		case err == nil:
			if !w.redisAlive {
				w.log.Info().Msg("redis wake-ups restored")
				w.redisAlive = true
			}
			w.broadcast()
		case errors.Is(err, redis.Nil) || ctx.Err() != nil:
		default:
			if w.redisAlive {
				w.log.Warn().Err(err).Msg("redis unavailable; dispatching by polling postgres")
				w.redisAlive = false
			}
			sleep(ctx, time.Second)
		}
	}
}

// sampleGauges keeps the queue-depth and unacknowledged-SOS gauges current.
func (w *Worker) sampleGauges(ctx context.Context) {
	t := time.NewTicker(gaugeInterval)
	defer t.Stop()
	for {
		qctx, cancel := context.WithTimeout(ctx, dbTimeout)
		if counts, err := repository.CountQueuedByLane(qctx, w.db); err == nil {
			for _, lane := range []string{LaneSOS, LaneNormal} {
				metrics.QueueDepth.WithLabelValues(lane).Set(float64(counts[lane]))
			}
		} else if ctx.Err() == nil {
			w.log.Warn().Err(err).Msg("sample queue depth failed")
		}
		if n, err := repository.CountUnacknowledgedSos(qctx, w.db); err == nil {
			metrics.SOSUnacknowledged.Set(float64(n))
		} else if ctx.Err() == nil {
			w.log.Warn().Err(err).Msg("sample unacknowledged SOS failed")
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
