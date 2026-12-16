//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/service"
)

// D-142: one row per site in the caller's scope, counted in the site's own day
// like the page the row opens, and for vendor staff only.
func TestSitesOverview(t *testing.T) {
	w := newWorld(clientsEnv(t))
	ctx := context.Background()
	insert := func(sql string, args ...any) string {
		t.Helper()
		id := uuid.NewString()
		if _, err := w.pool.Exec(ctx, sql, append([]any{id}, args...)...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	overview := func(token string) map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, it := range w.expect(w.do("GET", "/api/v1/dashboard/sites", token, "", nil), 200, "overview").list() {
			row := it.(map[string]any)
			out[row["site_id"].(string)] = row
		}
		return out
	}

	// Two sites whose days start 25 hours apart, so a wrong zone shows at any hour.
	zones := map[string]string{w.a1: "Pacific/Kiritimati", w.a2: "Pacific/Pago_Pago"}
	for site, zone := range zones {
		insert(`UPDATE sites SET timezone = $3 WHERE id = $2 AND $1::uuid IS NOT NULL`, site, zone)
		today, tomorrow, err := service.DayRange("", mustLoc(t, zone))
		if err != nil {
			t.Fatal(err)
		}
		guard := func(status string) string {
			return insert(`INSERT INTO guards (id, name, role, site_id, status) VALUES ($1, 'Overview guard', 'guard', $2, $3)`, site, status)
		}
		g := guard("active")
		guard("inactive")
		route := insert(`INSERT INTO routes (id, site_id, name) VALUES ($1, $2, 'r')`, site)
		// Each record once yesterday, today and tomorrow: only today's counts.
		for _, at := range []time.Time{today.Add(-time.Hour), today, tomorrow} {
			shift := insert(`INSERT INTO shifts (id, guard_id, site_id, start_time, end_time) VALUES ($1, $2, $3, $4, $5)`, g, site, at, at.Add(time.Minute))
			insert(`INSERT INTO attendance_records (id, shift_id, guard_id, site_id, status) VALUES ($1, $2, $3, $4, 'absent')`, shift, g, site)
			insert(`INSERT INTO patrol_expectations (id, route_id, site_id, due_at, grace_until, status) VALUES ($1, $2, $3, $4, $4, 'missed')`, route, site, at)
			session := insert(`INSERT INTO patrol_sessions (id, route_id, site_id, guard_id, started_at, status) VALUES ($1, $2, $3, $4, $5, 'completed')`, route, site, g, at)
			insert(`INSERT INTO sla_breaches (id, session_id, checkpoint_id, due_at) VALUES ($1, $2, 'c', $3)`, session, at)
		}
		insert(`INSERT INTO shifts (id, guard_id, site_id, start_time, end_time) VALUES ($1, $2, $3, $4, $5)`, g, site, today.Add(2*time.Hour), today.Add(3*time.Hour))
		insert(`INSERT INTO patrol_expectations (id, route_id, site_id, due_at, grace_until, status) VALUES ($1, $2, $3, $4, $4, 'started')`, route, site, today.Add(time.Hour))
		insert(`INSERT INTO patrol_sessions (id, route_id, site_id, guard_id, started_at) VALUES ($1, $2, $3, $4, $5)`, route, site, g, today)
		for _, status := range []string{"open", "in_progress", "resolved"} {
			insert(`INSERT INTO incidents (id, guard_id, site_id, type, description, severity, status, occurred_at) VALUES ($1, $2, $3, 'theft', 'x', 'low', $4, '2026-01-01')`, g, site, status)
		}
		// A seal of a month that was still running is not final.
		for month, closed := range map[string]any{"2026-03-01": "2026-04-02", "2026-04-01": "2026-05-02", "2026-05-01": "2026-05-20", "2026-06-01": nil} {
			insert(`INSERT INTO recap_runs (id, client_id, site_id, period_month, rule_set_hash, closed_at) VALUES ($1, $2, $3, $4::text::date, 'x', $5::text::timestamptz)`, w.a, site, month, closed)
		}
	}
	// A guard of another site placed at a1 counts there; one who left does not.
	for _, ended := range []any{nil, time.Now()} {
		g := insert(`INSERT INTO guards (id, name, role, site_id) VALUES ($1, 'Placed', 'guard', $2)`, w.b1)
		insert(`INSERT INTO guard_sites (guard_id, site_id, ended_at) SELECT $2, $3, $4 WHERE $1::uuid IS NOT NULL`, g, w.a1, ended)
	}

	all := overview(w.admin)
	for site, guards := range map[string]float64{w.a1: 2, w.a2: 1} {
		for key, want := range map[string]any{
			"open_incidents": 2.0, "missed_patrols": 1.0, "absent_guards": 1.0, "shifts_today": 2.0, "active_patrols": 1.0,
			"sla_breaches": 1.0, "active_guards": guards, "last_sealed_month": "2026-04",
			"client": map[string]any{"id": w.a, "name": "A " + w.run},
		} {
			if got := all[site][key]; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: %s = %v, want %v", zones[site], key, got, want)
			}
		}
		// The page a row opens says the same.
		sum := w.expect(w.do("GET", "/api/v1/dashboard/summary?site_id="+site, w.admin, "", nil), 200, "summary").obj()
		for key, same := range map[string]string{"open_incidents": "open_incidents", "absent_guards": "absent_today", "shifts_today": "shifts_today", "active_patrols": "active_patrols"} {
			if all[site][key] != sum[same] {
				t.Errorf("%s: %s = %v, but the dashboard says %v", zones[site], key, all[site][key], sum[same])
			}
		}
	}
	if free := all[w.free]; free == nil || free["client"] != nil || free["last_sealed_month"] != nil || free["active_guards"] != 0.0 {
		t.Errorf("a site without a client or records: %v", free)
	}

	// Who sees which sites.
	names := map[string]string{w.a1: "a1", w.a2: "a2", w.b1: "b1", w.free: "free", w.d1: "d1"}
	for _, c := range []struct {
		who, token string
		want       []string
	}{
		{"vendor admin", w.admin, []string{"a1", "a2", "b1", "free", "d1"}},
		{"vendor supervisor", w.web(realmV, "ov-spv", "supervisor"), []string{"a1", "a2", "b1", "free", "d1"}},
		{"supervisor limited to two sites", w.webSites(realmV, "ov-limited", []string{w.a2, w.d1}, "supervisor"), []string{"a2", "d1"}},
		{"admin limited to no site", w.webSites(realmV, "ov-none", []string{uuid.NewString()}, "admin"), []string{}},
		{"admin of another realm", w.dedAdmin, []string{"d1"}},
	} {
		got := []string{}
		for id := range overview(c.token) {
			if n, ok := names[id]; ok {
				got = append(got, n)
			}
		}
		if !sameSet(got, c.want...) {
			t.Errorf("%s sees %v, want %v", c.who, got, c.want)
		}
	}
	for who, token := range map[string]string{
		"hr":             w.web(realmV, "ov-hr", "hr"),
		"platform-admin": w.web(realmV, "ov-platform", "platform-admin"),
		"client user":    w.claims(realmV, "ov-client", bound([]string{w.a}, []string{"by-client"}), "client-readonly"),
		"client user who also has the admin role": w.claims(realmV, "ov-client-admin", bound([]string{w.a}, []string{"by-client"}), "admin"),
		"reader of a client's own realm":          w.web(realmD, "ov-reader", "client-readonly"),
		"tablet":                                  w.token(realmV, "ov-tablet", "securepatrol-tablet", "device"),
	} {
		w.expect(w.do("GET", "/api/v1/dashboard/sites", token, "", nil), 403, who)
	}
	w.expect(w.do("GET", "/api/v1/dashboard/sites", "", "", nil), 401, "no token")

	w.expect(w.do("PATCH", "/api/v1/sites/"+w.free+"/deactivate", w.admin, "", nil), 200, "deactivate")
	if overview(w.admin)[w.free] != nil {
		t.Error("a deactivated site is listed")
	}
}
