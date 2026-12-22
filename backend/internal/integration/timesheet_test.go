//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TAQ-144/149 (D-190): payroll stops at hours. The payroll report, its vendor
// export, the override, the export templates and the payroll rules are gone;
// the timesheet lists hours instead.
func TestPayrollReportIsGone(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm4, "ts-gone-admin", "admin")
	site := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "TS Gone", "timezone": "Asia/Jakarta"}), 201, "site").str("id")
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/reports/payroll/monthly?site_id=" + site + "&period=2026-11"},
		{"GET", "/api/v1/reports/payroll/export?site_id=" + site + "&period=2026-11"},
		{"POST", "/api/v1/reports/payroll/override"},
		{"GET", "/api/v1/payroll/export-templates?site_id=" + site},
		{"GET", "/api/v1/payroll/rules?site_id=" + site},
		{"POST", "/api/v1/payroll/rules"},
		{"PUT", "/api/v1/payroll/rules/00000000-0000-0000-0000-000000000001"},
		{"DELETE", "/api/v1/payroll/rules/00000000-0000-0000-0000-000000000001"},
	} {
		e.expect(e.do(c.method, c.path, admin, "", map[string]any{}), 404, c.method+" "+c.path)
	}
}

// The timesheet answers every shift of the period with its clock-in, clock-out
// and hours; the day is the site-local day the shift starts.
func TestTimesheetListsShiftsOfThePeriod(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin := e.web(realm4, "ts-admin", "admin")
	site := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "TS Papua", "timezone": "Asia/Jayapura"}), 201, "site").str("id")
	guard := e.expect(e.do("POST", "/api/v1/guards", admin, "", map[string]any{"name": "TS Budi", "site_id": site}), 201, "guard").str("id")
	wit := mustLoc(t, "Asia/Jayapura")
	// Nov 30 22:00 WIT is Nov 30 13:00 UTC; the shift counts on Nov 30, not Dec 1.
	in := time.Date(2026, 11, 30, 22, 0, 0, 0, wit)
	out := in.Add(8*time.Hour + 30*time.Minute)
	var shift string
	if err := e.pool.QueryRow(ctx, `INSERT INTO shifts (guard_id, site_id, start_time, end_time) VALUES ($1, $2, $3, $4) RETURNING id`,
		guard, site, in, in.Add(9*time.Hour)).Scan(&shift); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO attendance_records (shift_id, guard_id, site_id, status, clock_in_at, clock_out_at)
		VALUES ($1, $2, $3, 'present', $4, $5)`, shift, guard, site, in, out); err != nil {
		t.Fatal(err)
	}

	r := e.expect(e.do("GET", "/api/v1/reports/attendance/timesheet?site_id="+site+"&from=2026-11-01&to=2026-11-30", admin, "", nil), 200, "november").obj()
	rows, _ := r["rows"].([]any)
	if len(rows) != 1 || r["timezone"] != "Asia/Jayapura" {
		t.Fatalf("november: %v", r)
	}
	row := rows[0].(map[string]any)
	at := func(k string) time.Time {
		v, _ := time.Parse(time.RFC3339, row[k].(string))
		return v
	}
	if row["guard_name"] != "TS Budi" || row["hours_worked"] != 8.5 || !at("clock_in_at").Equal(in) || !at("clock_out_at").Equal(out) {
		t.Fatalf("row: %v", row)
	}
	dec := e.expect(e.do("GET", "/api/v1/reports/attendance/timesheet?site_id="+site+"&from=2026-12-01&to=2026-12-31", admin, "", nil), 200, "december").obj()
	if rows, _ := dec["rows"].([]any); len(rows) != 0 {
		t.Fatalf("december holds the November shift: %v", dec)
	}
	bad := e.expect(e.do("GET", "/api/v1/reports/attendance/timesheet?site_id="+site+"&from=2026-12-01&to=2026-11-30", admin, "", nil), 400, "end before start")
	if !strings.Contains(string(bad.raw), `"code"`) {
		t.Fatalf("no error code: %s", bad.raw)
	}
	// Hours are for staff: a client user is refused.
	client := e.web(realm4, "ts-client", "client-readonly")
	e.expect(e.do("GET", "/api/v1/reports/attendance/timesheet?site_id="+site+"&from=2026-11-01&to=2026-11-30", client, "", nil), 403, "client")
}
