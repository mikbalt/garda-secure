// Package metrics defines the Prometheus metrics of the API and the worker
// (audit BE-O1). Metric names are a contract with the alert rules in infra/;
// do not rename them.
//
// The API registers only the HTTP metrics and the worker only the worker
// metrics, so an alert on e.g. the worker heartbeat never sees a zero series
// exported by the API. Updating a metric that is not registered is harmless.
package metrics

import (
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Notification results used in sp_notifications_total and sp_push_sent_total.
const (
	ResultSent   = "sent"
	ResultRetry  = "retry"
	ResultFailed = "failed"
	// ResultGone: the push service no longer knows the target (404/410,
	// FCM UNREGISTERED); the subscription or token was removed.
	ResultGone = "gone"
)

var (
	// HTTPRequests counts API requests by Fiber route pattern (not raw path);
	// the probe routes are not counted (probeRoutes).
	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_http_requests_total",
		Help: "API requests by method, route pattern and final status code; /health, /ready and /metrics are not counted.",
	}, []string{"method", "route", "status"})

	// HTTPDuration observes request latency by route pattern.
	HTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "sp_http_request_duration_seconds",
		Help:    "API request duration by method and route pattern.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"method", "route"})

	// Notifications counts delivery attempts (result = sent | retry | failed).
	Notifications = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_notifications_total",
		Help: "Notification delivery attempts by channel, event type and result (sent, retry, failed).",
	}, []string{"channel", "event", "result"})

	// PushSent counts push attempts (kind = webpush | fcm; result = sent |
	// retry | failed | gone). Push is kept out of sp_notifications_total so
	// expired browser subscriptions never fire the notification alerts.
	PushSent = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_push_sent_total",
		Help: "Push attempts by kind (webpush, fcm), event type and result (sent, retry, failed, gone).",
	}, []string{"kind", "event", "result"})

	// QueueDepth is the number of queued deliveries per lane (sos | normal).
	QueueDepth = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sp_notification_queue_depth",
		Help: "Deliveries waiting in notification_log (status queued) per lane.",
	}, []string{"lane"})

	// NotificationsFailed counts deliveries that permanently failed.
	NotificationsFailed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_notifications_failed_total",
		Help: "Deliveries that gave up after all retries, by event type.",
	}, []string{"event"})

	// SOSUnacknowledged is the number of unacknowledged SOS alerts (all sites).
	SOSUnacknowledged = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "sp_sos_unacknowledged",
		Help: "SOS alerts not yet acknowledged, all sites.",
	})

	// SOSDelivery observes SOS raised (delivery queued) -> delivery sent, per
	// channel. SLO: 99 % within 60 s (alerts.yml securepatrol-slo).
	SOSDelivery = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "sp_sos_delivery_seconds",
		Help:    "Seconds from an SOS being raised to its delivery being sent, by channel.",
		Buckets: []float64{1, 5, 15, 30, 60, 120, 300, 900},
	}, []string{"channel"})

	// WorkerHeartbeat is set while the dispatcher and the scheduler are alive.
	WorkerHeartbeat = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "sp_worker_heartbeat_timestamp_seconds",
		Help: "Unix time of the last moment both the notification dispatcher and the scheduler were ticking.",
	})

	// JobRuns counts scheduled job runs (result = success | error | skipped).
	JobRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_job_runs_total",
		Help: "Scheduled job runs by job and result (success, error, skipped = another replica holds the lock).",
	}, []string{"job", "result"})

	// JobLastSuccess is the Unix time of each job's last successful run.
	JobLastSuccess = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sp_job_last_success_timestamp_seconds",
		Help: "Unix time of the last successful run per job.",
	}, []string{"job"})

	// DeviceOutboxPendingSum is the outbox backlog the active tablets of a
	// realm last reported, set by the device_health job (worker); realm = the
	// device's realm.
	// Replaces the per-device sp_device_outbox_pending (one series per
	// tablet, never deleted).
	DeviceOutboxPendingSum = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sp_device_outbox_pending_sum",
		Help: "Pending outbox items last reported by the active tablets of a realm (health beacon).",
	}, []string{"realm"})

	// DeviceBeacons counts stored tablet health beacons by the device's realm.
	DeviceBeacons = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_device_beacons_total",
		Help: "Tablet health beacons stored, by the device's realm.",
	}, []string{"realm"})

	// DeviceBeaconLegacyFields counts beacon fields received in the legacy
	// app shape (D-144; field = sos_pending, outbox_paused, pin_failures,
	// errors). Zero for a while = the fleet runs the fixed app.
	DeviceBeaconLegacyFields = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_device_beacon_legacy_fields_total",
		Help: "Tablet health beacon fields received in the legacy app shape, by field.",
	}, []string{"field"})

	// RetentionItems counts records/objects handled by the retention job
	// (kind = visitor_log, visitor_photo, selfie, attendance_gps, scan_gps,
	// notification_log, incident_photo, defect_photo, checkpoint_photo,
	// visitor_id_encrypted, push_delivery; result = done | failed).
	RetentionItems = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_retention_items_total",
		Help: "Items purged, cleared or encrypted by the retention job, by kind and result (done, failed).",
	}, []string{"kind", "result"})

	// BackupLastSuccess is the finish time of the newest successful backup
	// (0 = no successful backup yet).
	BackupLastSuccess = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "sp_backup_last_success_timestamp_seconds",
		Help: "Unix time the newest successful database backup finished (0 = none yet).",
	})

	// Chain verify metrics of the hourly chain_verify job. Labels = the site's
	// realm and fixed enums: never a site, seq, hash or key
	// (docs/observability.md §10). source = scheduled | online | proofpack
	// (only the job counts today); result = valid | unproven | broken | error.
	ChainVerifyRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sp_chain_verify_runs_total",
		Help: "Chain verifications, one per site, by the site's realm, source and result.",
	}, []string{"realm", "source", "result"})
	ChainBreakDetected = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sp_chain_break_detected",
		Help: "1 while the last scheduled verify found a broken chain in a site of the realm.",
	}, []string{"realm"})
	ChainLastVerified = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sp_chain_last_verified_timestamp_seconds",
		Help: "Unix time of the last scheduled verify in which every site of the realm held.",
	}, []string{"realm"})
)

// TenancyErrors counts stored client-company values that break the rules
// (TAQ-25); API process.
var TenancyErrors = prometheus.NewGauge(prometheus.GaugeOpts{
	Name: "sp_tenancy_errors",
	Help: "Stored client company data that does not fit VENDOR_REALM / KEYCLOAK_REALMS (see the API log).",
})

// AuditWriteFailures counts audit_log inserts that failed (the request
// itself still succeeded); API process.
var AuditWriteFailures = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "sp_audit_write_failures_total",
	Help: "Audit log rows that could not be written (see the API log for the error).",
})

// RegisterAPI registers the API metrics and the Go/process collectors.
func RegisterAPI(r prometheus.Registerer) {
	r.MustRegister(HTTPRequests, HTTPDuration, DeviceBeacons, DeviceBeaconLegacyFields, PushSent, TenancyErrors,
		AuditWriteFailures)
	registerRuntime(r)
}

// RegisterWorker registers the worker metrics and the Go/process collectors.
func RegisterWorker(r prometheus.Registerer) {
	r.MustRegister(Notifications, QueueDepth, NotificationsFailed, SOSUnacknowledged, SOSDelivery,
		DeviceOutboxPendingSum, WorkerHeartbeat, JobRuns, JobLastSuccess, BackupLastSuccess, RetentionItems, PushSent,
		ChainVerifyRuns, ChainBreakDetected, ChainLastVerified)
	registerRuntime(r)
}

// registerRuntime adds the Go and process collectors unless the registry
// already has them (the default registry does).
func registerRuntime(r prometheus.Registerer) {
	for _, c := range []prometheus.Collector{
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	} {
		if err := r.Register(c); err != nil {
			if _, dup := err.(prometheus.AlreadyRegisteredError); !dup {
				panic(err)
			}
		}
	}
}

// probeRoutes are polled by Docker, Prometheus and the blackbox exporter, not by
// users; counting them would dilute the API SLO and the latency (D-163).
var probeRoutes = map[string]bool{"/health": true, "/ready": true, "/metrics": true}

// Fiber returns a middleware that records request count and latency per
// route pattern. Mount it before the request logger so the status is final
// (the logger renders handler errors).
func Fiber() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		if err != nil {
			// Render the error now so the recorded status is the real one.
			if herr := c.App().ErrorHandler(c, err); herr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
			err = nil
		}
		route := "unmatched"
		if r := c.Route(); r != nil && r.Path != "" {
			route = r.Path
		}
		if probeRoutes[route] {
			return err
		}
		// c.Method() is a view into fasthttp's request buffer, which the next
		// request on the connection overwrites; a label value must be a copy
		// or the stored series keep changing and /metrics fails with
		// "collected before with the same name and label values".
		method := strings.Clone(c.Method())
		HTTPRequests.WithLabelValues(method, route, strconv.Itoa(c.Response().StatusCode())).Inc()
		HTTPDuration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
		return err
	}
}

// Heartbeat records the last time a loop made progress. Safe for concurrent use.
type Heartbeat struct{ unixNano atomic.Int64 }

// Beat records now.
func (h *Heartbeat) Beat() { h.unixNano.Store(time.Now().UnixNano()) }

// Last returns the time of the last beat (zero if never).
func (h *Heartbeat) Last() time.Time {
	n := h.unixNano.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// Fresh reports whether the last beat is within maxAge of now.
func (h *Heartbeat) Fresh(now time.Time, maxAge time.Duration) bool {
	last := h.Last()
	return !last.IsZero() && now.Sub(last) <= maxAge
}
