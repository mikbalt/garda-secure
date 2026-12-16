//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// TAQ-33 PR 3 (D-135). Lives here, not in internal/handler, because CI runs the
// integration tag on this package only (the embedded Postgres is its TestMain).

const payrollMonth = "2026-02"

// payrollSite is a site of a client with one guard per entry of hours, who each
// worked one shift of that length in payrollMonth.
func (e *env) payrollSite(admin, name string, hours ...int) (site string, guards []string) {
	e.t.Helper()
	ctx := context.Background()
	client := e.newClient(admin, name, "")
	site = e.newSite(admin, map[string]any{"name": name, "client_org_id": client}).str("id")
	start := time.Date(2026, 2, 2, 8, 0, 0, 0, time.UTC)
	for _, h := range hours {
		var guard, shift, att string
		for _, q := range []struct {
			sql  string
			args []any
			out  *string
		}{
			{`INSERT INTO guards (name, role, site_id) VALUES ('G', 'guard', $1) RETURNING id`, []any{site}, &guard},
			{`INSERT INTO shifts (guard_id, site_id, start_time, end_time) VALUES ($1, $2, $3, $4) RETURNING id`,
				[]any{&guard, site, start, start.Add(8 * time.Hour)}, &shift},
			{`INSERT INTO attendance_records (shift_id, guard_id, site_id, status, clock_in_at, clock_out_at)
				VALUES ($1, $2, $3, 'present', $4, $5) RETURNING id`,
				[]any{&shift, &guard, site, start, start.Add(time.Duration(h) * time.Hour)}, &att},
		} {
			if err := e.pool.QueryRow(ctx, q.sql, q.args...).Scan(q.out); err != nil {
				e.t.Fatal(err)
			}
		}
		if _, err := e.pool.Exec(ctx, `SELECT chain_append('attendance', $1)`, att); err != nil {
			e.t.Fatal(err)
		}
		guards = append(guards, guard)
	}
	return site, guards
}

// setHours changes the hours every guard of the site worked, as a later
// attendance correction would (chained, so the chain stays intact).
func (e *env) setHours(site string, hours int) {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE attendance_records
		SET clock_out_at = clock_in_at + make_interval(hours => $2) WHERE site_id = $1`, site, hours); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `SELECT chain_append('attendance', id) FROM attendance_records WHERE site_id = $1`, site); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) payrollReport(token, site, period string) map[string]any {
	e.t.Helper()
	return e.expect(e.do("GET", "/api/v1/reports/payroll/monthly?site_id="+site+"&period="+period, token, "", nil), 200, "payroll report").obj()
}

// edited is a deep copy of the report's lines with one field of every line set.
func edited(t *testing.T, report map[string]any, field string, v any) []any {
	t.Helper()
	raw, _ := json.Marshal(report["lines"])
	var lines []any
	if err := json.Unmarshal(raw, &lines); err != nil || len(lines) == 0 {
		t.Fatalf("report lines %s: %v", raw, err)
	}
	for _, l := range lines {
		l.(map[string]any)[field] = v
	}
	return lines
}

func (e *env) wantIntactChain(site, what string) {
	e.t.Helper()
	b, err := repository.FirstChainBreak(context.Background(), e.pool, site)
	if err != nil || b != nil {
		e.t.Fatalf("%s: chain break %+v, err %v", what, b, err)
	}
	if n := e.count(`SELECT count(*) FROM chain_links_break($1::uuid, 1)`, site); n != 0 {
		e.t.Fatalf("%s: chain_links_break reports a break", what)
	}
}

func payrollEnv(t *testing.T) (*env, string) {
	t.Helper()
	e := clientsEnv(t)
	// Runs before clientsEnv's wipe: the RESTRICT of payroll_overrides and the
	// plain FK of payroll_rules would block its DELETE FROM client_orgs.
	t.Cleanup(func() { ownerExec(t, e.pool, `DELETE FROM payroll_overrides`, `DELETE FROM payroll_rules`) })
	return e, e.web(realmV, "ovr-admin", "admin")
}

func TestPayrollOverride(t *testing.T) {
	e, admin := payrollEnv(t)
	const path = "/api/v1/reports/payroll/override"
	site, guards := e.payrollSite(admin, "Override Acme", 9, 8)

	report := e.payrollReport(admin, site, payrollMonth)
	run := report["recap_run_id"].(string)
	if report["overridden"] != false || len(report["lines"].([]any)) != len(guards) {
		t.Fatalf("computed report: %+v", report)
	}
	var oldHash string
	hashOf := func() (h string) {
		t.Helper()
		if err := e.pool.QueryRow(context.Background(), `SELECT totals_hash FROM recap_runs WHERE id = $1`, run).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	oldHash = hashOf()
	body := func(lines any) map[string]any {
		return map[string]any{"recap_run_id": run, "reason": "bonus agreed with client", "after_lines": lines}
	}
	good := edited(t, report, "gross_rupiah", 3_000_000)

	// Who may not, and what is refused.
	for _, role := range []string{"supervisor", "hr", "client-readonly"} {
		e.expect(e.do("POST", path, e.web(realmV, "ovr-"+role, role), "", body(good)), 403, role)
	}
	e.expect(e.do("POST", path, e.web(realm1, "ovr-foreign", "admin"), "", body(good)), 404, "admin of another realm")
	noReason := body(good)
	noReason["reason"] = "  "
	e.wantCode(e.do("POST", path, admin, "", noReason), 400, "reason_required", "blank reason")
	for what, lines := range map[string]any{
		"negative": edited(t, report, "base_hours", -1), "other site": edited(t, report, "site_id", guards[0]),
		"unknown guard": edited(t, report, "guard_id", site), "missing guard": good[:1], "none": nil,
	} {
		e.wantCode(e.do("POST", path, admin, "", body(lines)), 400, "override_lines_invalid", what)
	}
	if n := e.count(`SELECT count(*) FROM payroll_overrides WHERE recap_run_id = $1`, run); n != 0 || hashOf() != oldHash {
		t.Fatalf("a refused override left %d rows or changed the hash", n)
	}

	// The override: row, new seal and chain entry.
	out := e.expect(e.do("POST", path, admin, "", body(good)), 201, "override").obj()
	if h := hashOf(); h == oldHash || h != out["new_totals_hash"] || out["recap_run_id"] != run {
		t.Fatalf("totals_hash %s (was %s), response %+v", h, oldHash, out)
	}
	if n := e.count(`SELECT count(*) FROM payroll_overrides WHERE id = $1 AND recap_run_id = $2 AND actor = $3
		AND reason = 'bonus agreed with client' AND before_lines->0->>'gross_rupiah' = '0' AND after_lines->0->>'gross_rupiah' = '3000000'`,
		out["override_id"], run, realmV+"/ovr-admin"); n != 1 {
		t.Fatal("payroll_overrides does not hold the correction")
	}
	if n := e.count(`SELECT count(*) FROM record_chain WHERE record_id = $1 AND kind = 'payroll_close' AND origin = 'override'`, run); n != 1 {
		t.Fatalf("override chain entries = %d, want 1", n)
	}
	e.wantIntactChain(site, "after the override")

	// The corrected month stays as corrected, whatever changes later.
	e.setHours(site, 4)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO payroll_rules (id, client_id, rule_kind, params, valid_from, created_by)
		SELECT gen_random_uuid(), client_org_id, 'shift_allowance', '{"amount_rupiah":99999,"applies_to":"every_shift"}', '2026-01-01', 'test'
		FROM sites WHERE id = $1`, site); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do("GET", "/api/v1/reports/scorecard?site_id="+site+"&month="+payrollMonth, admin, "", nil), 200, "scorecard closes the month too")
	report = e.payrollReport(admin, site, payrollMonth)
	if report["overridden"] != true || report["recap_run_id"] != run || report["totals"].(map[string]any)["gross_rupiah"] != 6_000_000.0 {
		t.Fatalf("report after the override: %+v", report)
	}
	if n := e.count(`SELECT count(*) FROM recap_runs WHERE site_id = $1 AND period_month = '2026-02-01'`, site); n != 1 {
		t.Fatalf("runs of the corrected month = %d, want 1", n)
	}

	// A second correction starts from the first.
	out = e.expect(e.do("POST", path, admin, "", body(edited(t, report, "gross_rupiah", 4_000_000))), 201, "second override").obj()
	if n := e.count(`SELECT count(*) FROM payroll_overrides WHERE id = $1 AND before_lines->0->>'gross_rupiah' = '3000000'`, out["override_id"]); n != 1 {
		t.Fatal("before_lines of the second override are not the first one's after_lines")
	}
	e.wantIntactChain(site, "after the second override")
}

func TestPayrollOverrideRefusesAStaleOrOpenMonth(t *testing.T) {
	e, admin := payrollEnv(t)
	const path = "/api/v1/reports/payroll/override"
	site, _ := e.payrollSite(admin, "Override Stale", 8)

	report := e.payrollReport(admin, site, payrollMonth)
	body := map[string]any{"recap_run_id": report["recap_run_id"], "reason": "r", "after_lines": report["lines"]}
	e.setHours(site, 5)
	e.wantCode(e.do("POST", path, admin, "", body), 409, "override_totals_recompute_failed", "attendance changed since")
	if n := e.count(`SELECT count(*) FROM recap_runs WHERE site_id = $1`, site); n != 1 {
		t.Fatalf("the refused override left %d runs, want 1", n)
	}

	now := service.Now()
	zone, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	open := e.payrollReport(admin, site, now.In(zone).Format("2006-01"))
	e.wantCode(e.do("POST", path, admin, "", map[string]any{
		"recap_run_id": open["recap_run_id"], "reason": "r", "after_lines": open["lines"]}), 409, "payroll_period_open", "current month")
}

// Admins saving together take turns: each override starts from the one before
// it, and the newest row is the one the seal covers.
func TestPayrollOverridesTakeTurns(t *testing.T) {
	e, admin := payrollEnv(t)
	site, _ := e.payrollSite(admin, "Override Race", 8)
	report := e.payrollReport(admin, site, payrollMonth)
	const n = 6
	res := make([]resp, n)
	var wg sync.WaitGroup
	for i := range n {
		lines := edited(t, report, "gross_rupiah", (i+1)*1000)
		wg.Go(func() {
			res[i] = e.do("POST", "/api/v1/reports/payroll/override", admin, "",
				map[string]any{"recap_run_id": report["recap_run_id"], "reason": "race", "after_lines": lines})
		})
	}
	wg.Wait()
	for _, r := range res {
		e.expect(r, 201, "concurrent override")
	}
	if c := e.count(`SELECT count(*) FROM (SELECT before_lines, lag(after_lines) OVER (ORDER BY created_at) AS prev
		FROM payroll_overrides WHERE recap_run_id = $1) o WHERE before_lines = prev`, report["recap_run_id"]); c != n-1 {
		t.Fatalf("%d of %d overrides start from the one before", c, n-1)
	}
	e.payrollReport(admin, site, payrollMonth) // 500 when the newest row is not the sealed one
	e.wantIntactChain(site, "after concurrent overrides")
}
