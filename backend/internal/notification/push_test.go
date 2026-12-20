package notification

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/push"
	"github.com/securepatrol/backend/internal/repository"
)

func TestAvailablePushEventsByRole(t *testing.T) {
	all := PushEvents()
	if len(all) != 12 {
		t.Fatalf("push events = %v", all)
	}
	cases := map[string][]string{
		roleAdmin: all,
		roleSupervisor: {EventSOS, EventSOSUnacknowledged, EventIncidentHigh, EventIncidentFiled, EventPatrolNotStarted,
			EventSLAMissed, EventAbsent, EventLateClockIn, EventAttendanceReview, EventDefectOpened},
		roleHR:           {EventAbsent, EventLateClockIn},
		roleClient:       {EventIncidentHigh, EventPatrolNotStarted},
		"platform-admin": {},
	}
	for role, want := range cases {
		if got := AvailablePushEvents([]string{role}); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", role, got, want)
		}
	}
	// Roles add up, in catalogue order.
	if got := AvailablePushEvents([]string{roleHR, roleClient}); !slices.Equal(got,
		[]string{EventIncidentHigh, EventPatrolNotStarted, EventAbsent, EventLateClockIn}) {
		t.Errorf("hr+client = %v", got)
	}
}

func TestPushDefaultsAndPreferences(t *testing.T) {
	sup := []string{roleSupervisor}
	for ev, want := range map[string]bool{
		EventSOS: true, EventSOSUnacknowledged: true, EventIncidentHigh: true, EventIncidentFiled: false,
		EventLateClockIn: false, EventAbsent: true, EventDevicePending: false,
	} {
		if got := PushWanted(sup, nil, ev); got != want {
			t.Errorf("supervisor default %s = %v, want %v", ev, got, want)
		}
	}
	client := []string{roleClient}
	if PushWanted(client, nil, EventIncidentHigh) || PushWanted(client, nil, EventPatrolNotStarted) {
		t.Error("client-readonly events must default to off")
	}
	if !PushWanted(client, map[string]bool{EventIncidentHigh: true}, EventIncidentHigh) {
		t.Error("client-readonly opt-in ignored")
	}
	if PushWanted(client, map[string]bool{EventSOS: true}, EventSOS) {
		t.Error("an override must not grant an event the role cannot receive")
	}
	if PushWanted(sup, map[string]bool{EventSOS: false}, EventSOS) {
		t.Error("opt-out of SOS ignored")
	}
	// A client who is also admin gets the admin default.
	if !PushWanted([]string{roleClient, roleAdmin}, nil, EventIncidentHigh) {
		t.Error("admin default lost with an extra client role")
	}
	eff := EffectivePushPrefs([]string{roleHR}, map[string]bool{EventLateClockIn: true, EventSOS: true})
	if len(eff) != 2 || !eff[EventLateClockIn] || !eff[EventAbsent] || eff[EventAttendanceReview] {
		t.Errorf("effective hr prefs = %v", eff)
	}
}

func TestWebPayloadFor(t *testing.T) {
	cases := []struct{ event, ref, url, tag, severity string }{
		{EventSOS, "a1", "/incidents?tab=sos", "sos-a1", "critical"},
		{EventSOSUnacknowledged, "a1", "/incidents?tab=sos", "sos-a1", "critical"},
		{EventIncidentHigh, "i1", "/incidents?id=i1", "incident_high-i1", "high"},
		{EventIncidentFiled, "", "/incidents", "incident_filed", "normal"},
		{EventPatrolNotStarted, "e1", "/patrol", "patrol_not_started-e1", "high"},
		{EventAttendanceReview, "r1", "/attendance?tab=review", "attendance_review-r1", "normal"},
		{EventAbsent, "r2", "/attendance", "absent-r2", "high"},
		{EventDefectOpened, "d1", "/incidents?tab=defects", "defect_opened-d1", "normal"},
		{EventDevicePending, "dev", "/settings?tab=devices", "device_pending-dev", "normal"},
		{EventDeviceUnhealthy, "dev", "/settings?tab=devices", "device_unhealthy-dev", "high"},
		{EventPushTest, "", "/notifications", "test", "normal"},
	}
	for _, c := range cases {
		p := WebPayloadFor(c.event, c.ref, "s1", "T", "B")
		if p.URL != c.url || p.Tag != c.tag || p.Severity != c.severity || p.Event != c.event || p.SiteID != "s1" || p.Title != "T" {
			t.Errorf("%s: %+v", c.event, p)
		}
	}
}

func TestPushLanesAndTabletTypes(t *testing.T) {
	for _, ev := range []string{EventSOSUnacknowledged, push.TabletSOSAck} {
		if LaneFor(ev) != LaneSOS {
			t.Errorf("%s must use the sos lane", ev)
		}
	}
	for _, ev := range []string{EventDeviceUnhealthy, push.TabletSync, push.TabletDeviceStatus, EventAttendanceReview} {
		if LaneFor(ev) != LaneNormal {
			t.Errorf("%s must use the normal lane", ev)
		}
	}
	if tabletTypeFor(EventSOS) != push.TabletSOS || tabletTypeFor(EventPatrolNotStarted) != push.TabletPatrolNotStarted ||
		tabletTypeFor(EventIncidentHigh) != "" {
		t.Error("tablet message mapping")
	}
	if !IsPushOnly(EventDevicePending) || IsPushOnly(EventSOSUnacknowledged) || slices.Contains(EventTypes, EventAttendanceReview) {
		t.Error("push-only events must not be rule events")
	}
	if !slices.Contains(EventTypes, EventSOSUnacknowledged) {
		t.Error("sos_unacknowledged must be a rule event")
	}
}

func TestPushTemplatesRenderInBothLanguages(t *testing.T) {
	params := map[string]string{"guard": "Budi", "site": "Gudang A", "device": "Pos 1", "reason": "x", "minutes": "3",
		"escalation": "1", "time": "10:00", "actor": "sari", "status": "aktif"}
	for _, ev := range []string{EventSOSUnacknowledged, EventAttendanceReview, EventDevicePending, EventDeviceUnhealthy,
		push.TabletSOSAck, push.TabletDeviceStatus, EventPushTest} {
		for _, lang := range []string{"id", "en"} {
			s, b := Render(ev, lang, params)
			if s == ev || b == ev || strings.Contains(s+b, "{") {
				t.Errorf("%s/%s renders %q / %q", ev, lang, s, b)
			}
		}
	}
	s, _ := Render(EventPushTest, "en", nil)
	if !strings.Contains(s, "GARDA") {
		t.Errorf("test push title %q lacks the product name", s)
	}
}

// Every channel keeps its delivery policy: rule channels count in
// sp_notifications_total and alarm when they give up (ops alert for an SOS,
// sp_notifications_failed_total); push counts in sp_push_sent_total, drops a
// gone target or a missing transport at once, and never alarms.
func TestDeliveryPolicyPerChannel(t *testing.T) {
	gone := fmt.Errorf("%w: status 410", push.ErrGone)
	busy := errors.New("status 503")
	last := sosMaxAttempts - 1
	cases := []struct {
		name, channel string
		push          bool  // registered as a push transport
		missing       bool  // no sender registered
		sendErr       error // what the sender returns
		attempts      int
		outcome       string // sent | retry | failed
		counter       *prometheus.CounterVec
		result        string
		alarm         bool
	}{
		{"email sent", "email", false, false, nil, 0, "sent", metrics.Notifications, metrics.ResultSent, false},
		{"email retries", "email", false, false, busy, 0, "retry", metrics.Notifications, metrics.ResultRetry, false},
		{"email ignores push gone", "email", false, false, gone, 0, "retry", metrics.Notifications, metrics.ResultRetry, false},
		{"email gives up", "email", false, false, busy, last, "failed", metrics.Notifications, metrics.ResultFailed, true},
		{"unknown channel retries", "pigeon", false, true, nil, 0, "retry", metrics.Notifications, metrics.ResultRetry, false},
		{"unknown channel gives up", "pigeon", false, true, nil, last, "failed", metrics.Notifications, metrics.ResultFailed, true},
		{"webpush sent", "webpush", true, false, nil, 0, "sent", metrics.PushSent, metrics.ResultSent, false},
		{"webpush retries", "webpush", true, false, busy, 0, "retry", metrics.PushSent, metrics.ResultRetry, false},
		{"webpush gone", "webpush", true, false, gone, 0, "failed", metrics.PushSent, metrics.ResultGone, false},
		{"webpush gives up", "webpush", true, false, busy, last, "failed", metrics.PushSent, metrics.ResultFailed, false},
		{"webpush without transport", "webpush", true, true, nil, 0, "failed", metrics.PushSent, metrics.ResultGone, false},
		{"fcm sent", "fcm", true, false, nil, 0, "sent", metrics.PushSent, metrics.ResultSent, false},
		{"fcm gone", "fcm", true, false, gone, 0, "failed", metrics.PushSent, metrics.ResultGone, false},
		{"fcm gives up", "fcm", true, false, busy, last, "failed", metrics.PushSent, metrics.ResultFailed, false},
		{"fcm without transport", "fcm", true, true, nil, 0, "failed", metrics.PushSent, metrics.ResultGone, false},
	}
	others := map[*prometheus.CounterVec]*prometheus.CounterVec{metrics.Notifications: metrics.PushSent, metrics.PushSent: metrics.Notifications}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := newFakeStore(delivery("d", LaneSOS, c.channel, EventSOS, c.attempts))
			w := policyWorker(store, c.channel, c.push, c.missing, c.sendErr)
			w.notifier = &Notifier{}
			counted := func(v *prometheus.CounterVec, result string) float64 {
				return counterValue(t, v.WithLabelValues(c.channel, EventSOS, result))
			}
			before, otherBefore := counted(c.counter, c.result), counted(others[c.counter], c.result)
			failedBefore := counterValue(t, metrics.NotificationsFailed.WithLabelValues(EventSOS))

			w.claimAndSend(context.Background(), []string{LaneSOS})

			_, sent := store.sent["d"]
			_, retried := store.retried["d"]
			_, failed := store.failed["d"]
			if got := map[string]bool{"sent": sent, "retry": retried, "failed": failed}; !got[c.outcome] || sent && retried || retried && failed {
				t.Fatalf("outcome sent=%v retried=%v failed=%q, want %s", sent, retried, store.failed["d"], c.outcome)
			}
			if d := counted(c.counter, c.result) - before; d != 1 {
				t.Errorf("%s counter rose by %v, want 1", c.result, d)
			}
			if d := counted(others[c.counter], c.result) - otherBefore; d != 0 {
				t.Errorf("the other family's %s counter rose by %v", c.result, d)
			}
			if store.alerted["d"] != c.alarm {
				t.Errorf("ops alert staged = %v, want %v", store.alerted["d"], c.alarm)
			}
			want := 0.0
			if c.alarm {
				want = 1
			}
			if d := counterValue(t, metrics.NotificationsFailed.WithLabelValues(EventSOS)) - failedBefore; d != want {
				t.Errorf("sp_notifications_failed_total rose by %v, want %v", d, want)
			}
			if c.missing && failed && !strings.Contains(store.failed["d"], map[bool]string{true: "not configured", false: "unsupported channel"}[c.push]) {
				t.Errorf("failed with %q", store.failed["d"])
			}
		})
	}
}

func counterValue(t *testing.T, c prometheus.Counter) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

// policyWorker routes one channel to a sender that returns sendErr.
func policyWorker(store deliveryStore, channel string, asPush, missing bool, sendErr error) *Worker {
	w := testWorker(store, nil, 2)
	switch {
	case missing: // unrouted; push keeps the disabled route NewWorker gives it
	case asPush:
		w.channels[channel] = pushRoute(func(context.Context, *repository.Delivery) error { return sendErr })
	default:
		w.channels[channel] = ruleRoute(&fakeChannel{fail: sendErr})
	}
	return w
}
