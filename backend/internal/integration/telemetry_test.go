//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/securepatrol/backend/internal/metrics"
)

func TestDeviceTelemetryAndIncidentGPS(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm4, "tel-admin", "admin")
	f := e.newFieldSite(realm4, admin, "Telemetry Site")
	beacon := map[string]any{
		"app_version": "1.4.0", "app_build": "42", "platform": "android", "os_version": "14",
		"outbox_pending": 3, "outbox_failed": 1, "sos_pending": 0, "clock_offset_ms": -1200,
		"private_ca": true, "errors": []string{"sync: timeout"}, "sent_at": rfc(time.Now()),
	}
	beacons := func() float64 { return metricValue(metrics.DeviceBeacons.WithLabelValues(realm4)) }
	// The device_health job sets the gauge per realm and drops a realm without active tablets.
	pendingSum := func() map[string]float64 {
		if err := e.sched.CheckDeviceHealth(context.Background()); err != nil {
			t.Fatal(err)
		}
		ch := make(chan prometheus.Metric, 64)
		metrics.DeviceOutboxPendingSum.Collect(ch)
		close(ch)
		out := map[string]float64{}
		for m := range ch {
			var d dto.Metric
			_ = m.Write(&d)
			out[d.GetLabel()[0].GetValue()] = d.GetGauge().GetValue()
		}
		return out
	}
	metrics.DeviceOutboxPendingSum.WithLabelValues("gone-realm").Set(5)
	beaconsBefore := beacons()
	e.expect(e.do("POST", "/api/v1/device/telemetry", f.tablet, "", beacon), 204, "telemetry")
	if n := beacons() - beaconsBefore; n != 1 {
		t.Fatalf("sp_device_beacons_total{realm} += %v, want 1", n)
	}
	pendingAfterFirst := pendingSum()
	if _, ok := pendingAfterFirst["gone-realm"]; ok {
		t.Fatal("sp_device_outbox_pending_sum kept a realm without active tablets")
	}
	if r := e.do("POST", "/api/v1/device/telemetry", f.tablet, "", beacon); r.status != 429 {
		t.Fatalf("second beacon within a minute: %d %s", r.status, r.raw)
	}
	e.mr.FlushAll()
	beacon["errors"] = make([]string, 11)
	if r := e.do("POST", "/api/v1/device/telemetry", f.tablet, "", beacon); r.str("code") != "too_many_errors" {
		t.Fatalf("too many errors: %d %s", r.status, r.raw)
	}
	e.expect(e.do("POST", "/api/v1/device/telemetry", admin, "", beacon), 403, "web user")
	found := false
	for _, d := range e.expect(e.do("GET", "/api/v1/devices", admin, "", nil), 200, "devices").list() {
		m := d.(map[string]any)
		if hh, ok := m["health"].(map[string]any); ok && m["name"] == "Telemetry Site" {
			_, ca := hh["private_ca"] // sent by apps before D-195, no longer kept: every tablet trusts system CAs only
			found = hh["outbox_pending"] == float64(3) && hh["app_version"] == "1.4.0" && m["health_at"] != nil && hh["received_at"] != nil && !ca
		}
	}
	if !found {
		t.Fatal("device health not exposed in GET /devices")
	}

	// D-144: the shape the current Flutter app sends (health.dart payload()).
	e.mr.FlushAll()
	flutter := map[string]any{
		"app_version": "1.4.1", "app_build": "43", "platform": "android", "os_version": "14",
		"outbox_pending": 2, "outbox_failed": 0, "outbox_paused": "device_inactive", "sos_pending": true,
		"last_sync": nil, "roster_synced_at": nil, "clock_offset_ms": 0, "private_ca": false,
		"pin_failures": map[string]int{"g1": 2, "g2": 1}, "push": "active",
		"errors":  []map[string]any{{"at": rfc(time.Now()), "src": "zone", "error": "boom", "stack": "#0 main"}},
		"sent_at": rfc(time.Now()),
	}
	e.expect(e.do("POST", "/api/v1/device/telemetry", f.tablet, "", flutter), 204, "flutter-shaped telemetry")
	// Same tablet, backlog 3 -> 2; rejected beacons in between are not counted.
	if n := beacons() - beaconsBefore; n != 2 {
		t.Fatalf("sp_device_beacons_total{realm} += %v after two stored beacons, want 2", n)
	}
	if d := pendingSum()[realm4] - pendingAfterFirst[realm4]; d != -1 {
		t.Fatalf("sp_device_outbox_pending_sum{realm} moved by %v, want -1", d)
	}
	var stored map[string]any
	for _, d := range e.expect(e.do("GET", "/api/v1/devices", admin, "", nil), 200, "devices").list() {
		if m := d.(map[string]any); m["name"] == "Telemetry Site" {
			stored, _ = m["health"].(map[string]any)
		}
	}
	if stored["app_version"] != "1.4.1" || stored["outbox_paused"] != true || stored["sos_pending"] != float64(1) ||
		stored["pin_failures"] != float64(3) || len(stored["errors"].([]any)) != 1 || stored["errors"].([]any)[0] != "boom" {
		t.Fatalf("flutter beacon not stored canonically: %v", stored)
	}
	e.mr.FlushAll()
	flutter["outbox_paused"] = "paused"
	if r := e.do("POST", "/api/v1/device/telemetry", f.tablet, "", flutter); r.status != 400 || r.str("code") != "invalid_body" {
		t.Fatalf("unknown pause code: %d %s", r.status, r.raw)
	}

	if r := e.do("POST", "/api/v1/incidents", f.tablet, f.guard, map[string]any{"type": "fire", "gps_lat": 95.0, "gps_lng": 106.8}); r.str("code") != "invalid_gps" {
		t.Fatalf("bad gps: %d %s", r.status, r.raw)
	}
	if r := e.do("POST", "/api/v1/incidents", f.tablet, f.guard, map[string]any{"type": "fire", "gps_lat": -6.2}); r.str("code") != "invalid_gps" {
		t.Fatalf("half gps: %d %s", r.status, r.raw)
	}
	inc := e.expect(e.do("POST", "/api/v1/incidents", f.tablet, f.guard, map[string]any{"type": "fire", "gps_lat": -6.2, "gps_lng": 106.8}), 201, "gps incident").obj()
	if inc["gps_lat"] != -6.2 || inc["gps_lng"] != 106.8 {
		t.Fatalf("incident gps = %v", inc)
	}
	det := e.expect(e.do("GET", "/api/v1/incidents/"+inc["id"].(string), admin, "", nil), 200, "detail").obj()
	if det["incident"].(map[string]any)["gps_lng"] != 106.8 {
		t.Fatalf("detail gps = %v", det)
	}
	_, _, csv := e.raw("GET", "/api/v1/reports/incidents?site_id="+f.site+"&format=csv", admin, nil)
	if !strings.Contains(string(csv), "-6.200000,106.800000") {
		t.Fatalf("csv lacks gps: %s", csv)
	}
}

func metricValue(m prometheus.Metric) float64 {
	var out dto.Metric
	_ = m.Write(&out)
	return out.GetCounter().GetValue() + out.GetGauge().GetValue()
}
