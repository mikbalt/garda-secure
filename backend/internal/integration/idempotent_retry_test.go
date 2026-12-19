//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
)

// The outbox retry of every tablet create gets the same row back, 200 instead
// of 201, and the table still holds one row (TAQ-77). A sequential clock-in
// retry is answered by its lookup by id before the shift is resolved, not by
// insertOrGet; TestClockInSameIDOnAnotherShift and
// TestClockInRaceWithAForeignIDIsAConflict cover that path.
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
		t.Run(tc.name, func(t *testing.T) {
			id := tc.id
			if id == "" {
				id = uuid.NewString()
			}
			first := e.do("POST", tc.path, tablet, guard, tc.body(id))
			retry := e.do("POST", tc.path, tablet, guard, tc.body(id))
			if first.status != 201 || retry.status != 200 {
				t.Fatalf("statuses %d, %d, want 201, 200\nfirst: %s\nretry: %s", first.status, retry.status, first.raw, retry.raw)
			}
			if first.str("id") != id || retry.str("id") != id {
				t.Fatalf("ids %q, %q, want %q", first.str("id"), retry.str("id"), id)
			}
			if string(first.raw) != string(retry.raw) {
				t.Fatalf("retry returned another body\nfirst: %s\nretry: %s", first.raw, retry.raw)
			}
			if n := e.count(`SELECT count(*) FROM `+tc.table+` WHERE id = $1`, id); n != 1 {
				t.Fatalf("%d rows with id %s, want 1", n, id)
			}
		})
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

// The same id written under a second shift (a racing retry with another clock-in
// time) returns the stored record with created=false instead of a unique
// violation. Kills InsertClockIn bypassing insertOrGet.
func TestClockInSameIDOnAnotherShift(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm3, "admin-clock-shift", "admin")
	a := e.newFieldSite(realm3, admin, "Clock Shift")
	ctx := context.Background()
	shift := func(start time.Time) string {
		var id string
		if err := e.pool.QueryRow(ctx, `INSERT INTO shifts (guard_id, site_id, start_time, end_time)
			VALUES ($1, $2, $3::timestamptz, $3::timestamptz + interval '8 hours') RETURNING id`, a.guard, a.site, start).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	s1, s2 := shift(time.Now().Add(-time.Hour)), shift(time.Now().Add(9*time.Hour))
	id := uuid.NewString()
	p := repository.ClockInParams{ID: &id, ShiftID: s1, GuardID: a.guard, SiteID: a.site, ClockInAt: time.Now(), Status: "present", ReceivedAt: time.Now()}
	if _, created, err := repository.InsertClockIn(ctx, e.pool, p); err != nil || !created {
		t.Fatalf("first: created=%v err=%v", created, err)
	}
	p.ShiftID = s2
	rec, created, err := repository.InsertClockIn(ctx, e.pool, p)
	if err != nil || created || rec == nil || rec.ShiftID == nil || *rec.ShiftID != s1 {
		t.Fatalf("second: rec=%+v created=%v err=%v", rec, created, err)
	}
	if n := e.count(`SELECT count(*) FROM attendance_records WHERE id = $1`, id); n != 1 {
		t.Fatalf("rows = %d", n)
	}
}

// Another site's tablet sends an id whose owner's clock-in is still
// uncommitted: the lookup by id misses, the insert loses the race, and the
// stored record must not be returned (409 id_conflict). Kills the clock-in
// path skipping CheckReplay on a lost insert.
func TestClockInRaceWithAForeignIDIsAConflict(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm3, "admin-clock-race", "admin")
	a := e.newFieldSite(realm3, admin, "Clock Owner")
	b := e.newFieldSite(realm3, admin, "Clock Other")
	ctx := context.Background()
	now := time.Now().UTC()
	e.expect(e.do("POST", "/api/v1/shifts", admin, "", map[string]any{
		"site_id": b.site, "guard_id": b.guard, "start_time": rfc(now.Add(-time.Minute)), "end_time": rfc(now.Add(8 * time.Hour)),
	}), 201, "shift b")
	var ownerShift string
	if err := e.pool.QueryRow(ctx, `INSERT INTO shifts (guard_id, site_id, start_time, end_time)
		VALUES ($1, $2, $3::timestamptz, $3::timestamptz + interval '8 hours') RETURNING id`, a.guard, a.site, now.Add(-time.Minute)).Scan(&ownerShift); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	tx, err := e.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repository.InsertClockIn(ctx, tx, repository.ClockInParams{ID: &id, ShiftID: ownerShift, GuardID: a.guard, SiteID: a.site, ClockInAt: now, Status: "present", ReceivedAt: now}); err != nil {
		t.Fatal(err)
	}
	type out struct {
		status int
		body   string
	}
	done := make(chan out, 1)
	go func() {
		r := e.doRaw("POST", "/api/v1/attendance/clock-in", b.tablet, b.guard, map[string]any{"id": id})
		if r == nil {
			done <- out{-1, ""}
			return
		}
		defer r.Body.Close()
		raw, _ := io.ReadAll(r.Body)
		done <- out{r.StatusCode, string(raw)}
	}()
	// Wait until the foreign insert blocks on the owner's uncommitted row.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query ILIKE '%INSERT INTO attendance_records%'`).Scan(&waiting)
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			_ = tx.Rollback(ctx)
			t.Fatal("foreign clock-in never blocked on the owner's insert")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := <-done
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if got.status != 409 || body["code"] != "id_conflict" {
		t.Fatalf("foreign racing clock-in: %d %s, want 409 id_conflict", got.status, got.body)
	}
}
