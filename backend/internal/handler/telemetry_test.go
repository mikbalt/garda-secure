package handler

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/securepatrol/backend/internal/metrics"
)

// flutterBeacon is what HealthBeacon.payload() (mobile/lib/core/services/
// health.dart) sends today: a paused outbox, a pending SOS, failed PINs for
// two guards and one ErrorLog entry.
const flutterBeacon = `{
  "app_version": "1.4.0", "app_build": "42", "platform": "android", "os_version": "14",
  "outbox_pending": 3, "outbox_failed": 1,
  "outbox_paused": "device_revoked",
  "sos_pending": true,
  "last_sync": "2026-12-19T08:00:00.000Z", "roster_synced_at": null,
  "clock_offset_ms": -1200, "private_ca": true,
  "pin_failures": {"6f1c0e0a-0000-4000-8000-000000000001": 2, "6f1c0e0a-0000-4000-8000-000000000002": 3},
  "db_key_reset": true, "push": "active",
  "errors": [{"at": "2026-12-19T07:59:00.000Z", "src": "zone", "error": "SocketException: timeout", "stack": "#0 main\n#1 run"}],
  "sent_at": "2026-12-19T08:01:00.000Z"
}`

// documentedBeacon is the same report in the shape docs/api.md documents.
const documentedBeacon = `{
  "app_version": "1.4.0", "app_build": "42", "platform": "android", "os_version": "14",
  "outbox_pending": 3, "outbox_failed": 1,
  "outbox_paused": true,
  "sos_pending": 1,
  "last_sync": "2026-12-19T08:00:00.000Z",
  "clock_offset_ms": -1200, "private_ca": true,
  "pin_failures": 5,
  "db_key_reset": true,
  "errors": ["SocketException: timeout"],
  "sent_at": "2026-12-19T08:01:00.000Z"
}`

func decodeBeacon(t *testing.T, body string) deviceHealth {
	t.Helper()
	var b deviceHealth
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return b
}

func legacyCount(field string) float64 {
	var m dto.Metric
	_ = metrics.DeviceBeaconLegacyFields.WithLabelValues(field).Write(&m)
	return m.GetCounter().GetValue()
}

func TestBeaconFlutterAndDocumentedShapesStoreTheSame(t *testing.T) {
	fields := []string{"sos_pending", "outbox_paused", "pin_failures", "errors"}
	before := map[string]float64{}
	for _, f := range fields {
		before[f] = legacyCount(f)
	}

	legacy := decodeBeacon(t, flutterBeacon)
	for _, f := range fields {
		if got := legacyCount(f) - before[f]; got != 1 {
			t.Errorf("legacy counter %s += %v, want 1", f, got)
		}
	}
	documented := decodeBeacon(t, documentedBeacon)
	for _, f := range fields {
		if got := legacyCount(f) - before[f]; got != 1 {
			t.Errorf("documented shape bumped legacy counter %s (+%v)", f, got-1)
		}
	}

	a, _ := json.Marshal(legacy)
	b, _ := json.Marshal(documented)
	if string(a) != string(b) {
		t.Fatalf("stored beacons differ:\nflutter    %s\ndocumented %s", a, b)
	}
	if !strings.Contains(string(a), `"outbox_paused":true,"sos_pending":1`) || !strings.Contains(string(a), `"pin_failures":5`) ||
		!strings.Contains(string(a), `"errors":["SocketException: timeout"]`) {
		t.Fatalf("stored beacon not canonical: %s", a)
	}
}

func TestBeaconFieldShapes(t *testing.T) {
	cases := []struct {
		body string
		want deviceHealth
	}{
		{`{"sos_pending": false}`, deviceHealth{SOSPending: 0}},
		{`{"sos_pending": 2}`, deviceHealth{SOSPending: 2}},
		{`{"outbox_paused": false}`, deviceHealth{OutboxPaused: ptr(pausedFlag(false))}},
		{`{"outbox_paused": "device_unregistered"}`, deviceHealth{OutboxPaused: ptr(pausedFlag(true))}},
		{`{"outbox_paused": null}`, deviceHealth{}},
		{`{"pin_failures": {}}`, deviceHealth{PinFailures: ptr(pinCount(0))}},
		{`{"pin_failures": 0}`, deviceHealth{PinFailures: ptr(pinCount(0))}},
		{`{"errors": null}`, deviceHealth{}},
		{`{"errors": []}`, deviceHealth{Errors: errorList{}}},
		{`{"errors": ["a", {"src": "push", "error": "b"}, {"src": "zone"}]}`, deviceHealth{Errors: errorList{"a", "b", `{"src":"zone"}`}}},
	}
	for _, c := range cases {
		if got := decodeBeacon(t, c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s decoded to %+v, want %+v", c.body, got, c.want)
		}
	}
}

func TestBeaconRejectsInvalidValues(t *testing.T) {
	for _, body := range []string{
		`{"outbox_paused": "paused"}`, // not a pause code the app knows
		`{"outbox_paused": ""}`,
		`{"outbox_paused": 1}`,
		`{"sos_pending": "1"}`,
		`{"sos_pending": 1.5}`,
		`{"pin_failures": {"g": -1}}`,
		`{"pin_failures": {"g": "2"}}`,
		`{"pin_failures": true}`,
		`{"errors": [1]}`,
		`{"errors": [["nested"]]}`,
		`{"errors": "one"}`,
	} {
		var b deviceHealth
		if err := json.Unmarshal([]byte(body), &b); err == nil {
			t.Errorf("%s accepted: %+v", body, b)
		}
	}
}

func ptr[T any](v T) *T { return &v }
