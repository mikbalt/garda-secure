package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/securepatrol/backend/internal/metrics"
)

// A failure counter must exist at 0 before the first failure: the
// NotificationsFailing alert uses increase(), which sees no rise in a series
// whose first sample is already 1.
func TestFailureCountersExistBeforeTheFirstFailure(t *testing.T) {
	initFailedSeries()
	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NotificationsFailed)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "event" {
					seen[l.GetValue()] = true
				}
			}
		}
	}
	for _, ev := range []string{EventSOS, EventSOSUnacknowledged, EventAbsent, EventOpsSOSUndelivered, EventOpsBackupFailed} {
		if !seen[ev] {
			t.Errorf("sp_notifications_failed_total has no series for %q before any failure", ev)
		}
	}
}

// sp_sos_delivery_seconds feeds the SOS delivery SLO: one observation per sent
// SOS delivery, measured from the moment the SOS was raised; other events and
// failed sends are not observed.
func TestSOSDeliveryLatencyIsObservedOnSend(t *testing.T) {
	sent := delivery("sos", LaneSOS, "sos-test-ok", EventSOS, 0)
	sent.CreatedAt = time.Now().Add(-90 * time.Second)
	store := newFakeStore(
		sent,
		delivery("absent", LaneNormal, "sos-test-ok", EventAbsent, 0),
		delivery("sos-fail", LaneSOS, "sos-test-fail", EventSOS, 0),
	)
	w := testWorker(store, map[string]Channel{
		"sos-test-ok":   &fakeChannel{},
		"sos-test-fail": &fakeChannel{fail: errors.New("smtp 451")},
	}, 1)
	for w.claimAndSend(context.Background(), []string{LaneSOS, LaneNormal}) {
	}

	h := histogram(t, "sos-test-ok")
	if h.GetSampleCount() != 1 {
		t.Fatalf("observations = %d, want 1 (the SOS only)", h.GetSampleCount())
	}
	if s := h.GetSampleSum(); s < 90 || s > 100 {
		t.Errorf("latency = %vs, want ~90s", s)
	}
	for _, b := range h.GetBucket() {
		if b.GetUpperBound() == 60 && b.GetCumulativeCount() != 0 {
			t.Errorf("a 90 s delivery landed in le=60")
		}
	}
	if n := histogram(t, "sos-test-fail").GetSampleCount(); n != 0 {
		t.Errorf("failed send observed %d times", n)
	}
}

func histogram(t *testing.T, channel string) *dto.Histogram {
	t.Helper()
	var m dto.Metric
	if err := metrics.SOSDelivery.WithLabelValues(channel).(prometheus.Histogram).Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetHistogram()
}
