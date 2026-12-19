//go:build integration

package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
)

// Every tablet create is insert-or-get on the tablet's id (TAQ-77): the
// outbox retry of a write gets the same row back, 200 instead of 201, and the
// table still holds one row.
func TestTabletWriteRetriesLandTheSameRow(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm1, "admin-retry", "admin")
	siteID := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "Retry Site"}), 201, "site").str("id")
	guard := e.expect(e.do("POST", "/api/v1/guards", admin, "", map[string]any{
		"name": "Retry", "site_id": siteID, "role": "guard",
	}), 201, "guard").str("id")
	tablet := e.token(realm1, "device-retry", "securepatrol-tablet", "device")
	dev := e.expect(e.do("POST", "/api/v1/device/register", tablet, "", map[string]any{"name": "Retry"}), 200, "register").str("id")
	e.expect(e.do("PUT", "/api/v1/devices/"+dev, admin, "", map[string]any{"status": "active", "site_id": siteID}), 200, "approve")
	now := time.Now().UTC()
	e.expect(e.do("POST", "/api/v1/shifts", admin, "", map[string]any{
		"site_id": siteID, "guard_id": guard, "start_time": rfc(now.Add(-2 * time.Minute)), "end_time": rfc(now.Add(8 * time.Hour)),
	}), 201, "shift")
	routeID := e.expect(e.do("POST", "/api/v1/patrol/routes", admin, "", map[string]any{
		"site_id": siteID, "name": "Retry Route",
		"checkpoints": []map[string]any{{"name": "Gate", "qr_code": "QR-RETRY", "order_index": 0}},
	}), 201, "route").str("id")
	sessionID := uuid.NewString()

	// Ordered: the scan needs the session.
	cases := []struct {
		name, path, table string
		body              func(id string) map[string]any
		id                string
	}{
		{name: "clock-in", path: "/api/v1/attendance/clock-in", table: "attendance_records",
			body: func(id string) map[string]any { return map[string]any{"id": id} }},
		{name: "patrol session", path: "/api/v1/patrol/sessions", table: "patrol_sessions", id: sessionID,
			body: func(id string) map[string]any {
				return map[string]any{"id": id, "route_id": routeID, "started_at": rfc(now.Add(-time.Minute))}
			}},
		{name: "scan", path: "/api/v1/patrol/sessions/" + sessionID + "/scans", table: "checkpoint_scans",
			body: func(id string) map[string]any { return map[string]any{"id": id, "qr_code": "QR-RETRY", "method": "qr"} }},
		{name: "incident", path: "/api/v1/incidents", table: "incidents",
			body: func(id string) map[string]any {
				return map[string]any{"id": id, "type": "theft", "severity": "low", "photo_object_keys": []string{}}
			}},
		{name: "defect", path: "/api/v1/defects", table: "defect_reports",
			body: func(id string) map[string]any { return map[string]any{"id": id, "defect_type": "lamp"} }},
		{name: "visitor", path: "/api/v1/visitors", table: "visitor_logs",
			body: func(id string) map[string]any { return map[string]any{"id": id, "visitor_name": "Tamu"} }},
		{name: "sos", path: "/api/v1/sos", table: "sos_alerts",
			body: func(id string) map[string]any { return map[string]any{"id": id} }},
	}
	for _, tc := range cases {
		id := tc.id
		if id == "" {
			id = uuid.NewString()
		}
		first := e.expect(e.do("POST", tc.path, tablet, guard, tc.body(id)), 201, tc.name)
		retry := e.expect(e.do("POST", tc.path, tablet, guard, tc.body(id)), 200, tc.name+" retry")
		if first.str("id") != id || retry.str("id") != id {
			t.Fatalf("%s: ids %q, %q, want %q", tc.name, first.str("id"), retry.str("id"), id)
		}
		if string(first.raw) != string(retry.raw) {
			t.Fatalf("%s: retry returned another body\nfirst: %s\nretry: %s", tc.name, first.raw, retry.raw)
		}
		if n := e.count(`SELECT count(*) FROM `+tc.table+` WHERE id = $1`, id); n != 1 {
			t.Fatalf("%s: %d rows with id %s, want 1", tc.name, n, id)
		}
	}
}

// Parallel inserts with the same id leave one row, and every caller gets it:
// exactly one reports created (the helper behind every tablet create).
func TestInsertOrGetConcurrentSameID(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm1, "admin-iog", "admin")
	siteID := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "IOG Site"}), 201, "site").str("id")
	guard := e.expect(e.do("POST", "/api/v1/guards", admin, "", map[string]any{
		"name": "IOG", "site_id": siteID, "role": "guard",
	}), 201, "guard").str("id")

	id := uuid.NewString()
	defectType := "lamp"
	const n = 2
	type result struct {
		id      string
		created bool
		err     error
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			d, created, err := repository.CreateDefect(context.Background(), e.pool, model.DefectReport{
				SiteID: siteID, GuardID: guard, DefectType: &defectType, CreatedAt: time.Now(),
			}, &id)
			results[i] = result{created: created, err: err}
			if d != nil {
				results[i].id = d.ID
			}
		}(i)
	}
	close(start)
	wg.Wait()
	created := 0
	for _, r := range results {
		if r.err != nil || r.id != id {
			t.Fatalf("parallel insert-or-get: %+v", results)
		}
		if r.created {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1 (%+v)", created, results)
	}
	if c := e.count(`SELECT count(*) FROM defect_reports WHERE id = $1`, id); c != 1 {
		t.Fatalf("rows = %d, want 1", c)
	}
}
