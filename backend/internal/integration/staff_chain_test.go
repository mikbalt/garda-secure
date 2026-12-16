//go:build integration

package integration

import (
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/config"
)

// chainWriters are the only routes a staff token may append to the record chain
// with. Tablet routes (clock-in, clock-out, POST /incidents, scans) append too,
// but refuse staff; the other callers are background jobs (internal/jobs:
// retention, absentees, the monthly recap), which no route exposes.
//
// To check the list, run from backend/ and follow each hit up to handler.go:
//
//	grep -rnE 'chain_append\(|INTO (recap_runs|record_chain)' --include=*.go --include=*.up.sql internal migrations
//	grep -rnE 'chainAppend\(|clearChained\(' internal/repository
//	grep -rnE '(CloseRun|CloseRecapRun|ApplyPayrollOverride|InsertClockIn|ApplyClockInToAbsent|SetClockOut|OverrideAttendance|MarkAttendanceReviewed|FlagAbsentees|CreateIncident|UpdateIncidentStatus|CreateAmendment|InsertScan|ClearSelfie|ClearAttendanceGPS|ClearScanGPS|ClearScanPhoto|ClearIncidentPhotos)\(' --include=*.go internal
//	grep -rn 'closedPayroll(' internal/handler
var chainWriters = []string{
	"GET /api/v1/reports/payroll/monthly", "GET /api/v1/reports/payroll/export", // closedPayroll -> CloseRun
	"POST /api/v1/reports/payroll/override",
	"POST /api/v1/attendance/:id/review", "PUT /api/v1/attendance/shifts/:shiftId/override",
	"PUT /api/v1/incidents/:id/status", "POST /api/v1/incidents/:id/amendments",
}

// TestStaffChainWrites is TestClientUserIsReadOnly for staff: only chainWriters
// may grow recap_runs or record_chain, and each of them really does.
func TestStaffChainWrites(t *testing.T) {
	s3 := &fakeS3{objs: map[string]fakeObj{}}
	srv := httptest.NewServer(s3)
	defer srv.Close()
	e, admin := payrollEnv(t, func(c *config.Config) {
		c.MinioEndpoint = strings.TrimPrefix(srv.URL, "http://")
		c.PlatformAdminRealms = []string{realmV}
	})
	// What the calls below leave in tables that other tests read.
	t.Cleanup(func() {
		ownerExec(t, e.pool, `DELETE FROM payroll_export_templates WHERE client_id IS NOT NULL`, `DELETE FROM sla_targets`, `DELETE FROM backups`, `DELETE FROM system_settings`)
	})
	now := time.Now().Add(-time.Minute).In(mustLoc(t, "Asia/Jakarta"))
	today, from, to := now.Format("2006-01-02"), now.AddDate(0, 0, -2).Format("2006-01-02"), now.AddDate(0, 0, 5).Format("2006-01-02")

	calls, known := []matrixCall{}, map[string]bool{}
	for _, c := range scopedRoutes(today, from, to) {
		if !c.tablet || !known[c.route] {
			calls, known[c.route] = append(calls, c), true
		}
	}
	for _, l := range listRoutes {
		calls, known[l.route] = append(calls, matrixCall{route: l.route, path: strings.ReplaceAll(l.path, "{span}", "from="+from+"&to="+to)}), true
	}
	param := regexp.MustCompile(`:\w+`)
	for _, r := range e.app.GetRoutes(true) {
		if name := r.Method + " " + strings.TrimSuffix(r.Path, "/"); r.Method != "HEAD" && !known[name] {
			calls = append(calls, matrixCall{route: name, path: strings.TrimPrefix(r.Path, "/api/v1"),
				body: map[string]any{"site_id": "{site}", "name": "{mark} " + r.Method}})
		}
	}

	written := func() (runs, chain int) {
		return e.count(`SELECT count(*) FROM recap_runs`), e.count(`SELECT count(*) FROM record_chain`)
	}
	wrote := map[string]bool{}
	for _, role := range []string{"admin", "supervisor", "hr", "platform-admin"} {
		// Its own site of a client, as the calls change and delete records.
		mark := "sc-" + role + "-" + uuid.NewString()[:8]
		tn, token := e.newTenant(realmV, admin, mark), e.web(realmV, mark, role)
		client := e.newClient(admin, mark, "")
		e.expect(e.setClient(admin, tn.site, client), 200, "client")
		run := e.payrollReport(admin, tn.site, payrollMonth)["recap_run_id"]
		columns := []any{map[string]any{"our_field": "guard_name", "their_column": "Name"}}
		rule := e.expect(e.do("POST", "/api/v1/payroll/rules", admin, "", map[string]any{"site_id": tn.site, "scope": "site",
			"rule_kind": "overtime_daily", "params": map[string]any{"threshold_hours": 9, "multiplier": 2}, "valid_from": "2026-03-01"}), 201, "payroll rule").str("id")
		template := e.expect(e.do("POST", "/api/v1/payroll/export-templates", admin, "", map[string]any{
			"client_id": client, "name": mark, "format": "csv", "column_mapping": columns}), 201, "export template").str("id")
		ids := strings.NewReplacer("/payroll/rules/{rule}", "/payroll/rules/"+rule, "/payroll/export-templates/{rule}", "/payroll/export-templates/"+template,
			"/clients/:id", "/clients/"+client, "/sites/:id", "/sites/"+tn.site)
		for _, c := range calls {
			method, _, _ := strings.Cut(c.route, " ")
			var body any
			if method != "GET" && c.body != nil {
				body = tn.fillAny(c.body)
			}
			switch c.route {
			case "GET /api/v1/reports/payroll/export": // a month that no call before it closed
				c.path = strings.Replace(c.path, "period="+today[:7], "period=2026-01", 1)
			case "POST /api/v1/reports/payroll/override": // the closed month above, which has no lines
				body = map[string]any{"recap_run_id": run, "reason": "test", "after_lines": []any{}}
			case "POST /api/v1/payroll/export-templates":
				body = map[string]any{"client_id": client, "name": mark + " 2", "format": "csv", "column_mapping": columns}
			case "PUT /api/v1/sites/:id/client":
				body = map[string]any{"client_org_id": client}
			}
			path := param.ReplaceAllString(tn.fill(ids.Replace(c.path)), uuid.NewString())
			runs, chain := written()
			if c.route == "POST /api/v1/sites/:id/floorplans" {
				e.uploadPlan(token, tn.site, mark)
			} else {
				e.do(method, "/api/v1"+path, token, "", body)
			}
			runsAfter, chainAfter := written()
			if runsAfter == runs && chainAfter == chain {
				continue
			}
			wrote[c.route] = true
			if !slices.Contains(chainWriters, c.route) {
				t.Errorf("%s: %s wrote to the chain and is not in chainWriters: recap_runs %d -> %d (%+d), record_chain %d -> %d (%+d)",
					role, c.route, runs, runsAfter, runsAfter-runs, chain, chainAfter, chainAfter-chain)
			}
		}
	}
	for _, route := range chainWriters {
		if !wrote[route] {
			t.Errorf("%s is in chainWriters but no staff call wrote to the chain: remove it or fix its request", route)
		}
	}
}
