//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/repository"
)

// A clock-in that commits while an admin edits the shift wins: the edit is
// refused with 409, not applied over the attendance (TAQ-125).
func TestShiftEditRacingAClockInIsRefused(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := roster{e, e.web(realm2, "su-admin", "admin")}
	site := r.site("SU site", "UTC")
	g := r.guard("SU guard", site)
	start := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	shift := e.expect(r.shift(site, g, start, start.Add(8*time.Hour)), 201, "shift").str("id")

	// A clock-in as the service does it: lock the shift, write the attendance, not committed yet.
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := repository.LockShift(ctx, tx, shift); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, _, err := repository.InsertClockIn(ctx, tx, repository.ClockInParams{ShiftID: shift, GuardID: g, SiteID: site,
		ClockInAt: now, Status: "present", ReceivedAt: now}); err != nil {
		t.Fatal(err)
	}
	type out struct {
		status int
		body   string
	}
	done := make(chan out, 1)
	go func() {
		res := e.doRaw("PUT", "/api/v1/shifts/"+shift, r.admin, "", map[string]any{
			"start_time": rfc(start.Add(time.Hour)), "end_time": rfc(start.Add(9 * time.Hour))})
		if res == nil {
			done <- out{-1, ""}
			return
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		done <- out{res.StatusCode, string(raw)}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query ILIKE '%shifts%'`).Scan(&waiting)
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the shift edit never waited for the clock-in")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := <-done
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if got.status != 409 || body["code"] != "shift_has_attendance" {
		t.Fatalf("edit racing a clock-in: %d %s, want 409 shift_has_attendance", got.status, got.body)
	}
	if n := r.count(`SELECT count(*) FROM shifts WHERE id = $1 AND start_time = $2`, shift, start); n != 1 {
		t.Fatal("the shift moved under its attendance")
	}
}
