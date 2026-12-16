//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// TAQ-33 PR 4 (D-136).

const (
	gadjianTemplate = "0a25c5f0-0000-4000-8000-000000000001"
	talentaTemplate = "0a25c5f0-0000-4000-8000-000000000002"
)

func TestPayrollExport(t *testing.T) {
	e, admin := payrollEnv(t)
	ctx := context.Background()
	site, guards := e.payrollSite(admin, "Export Acme", 9, 8)
	client := e.siteClient(site)
	t.Cleanup(func() { ownerExec(t, e.pool, `DELETE FROM payroll_export_templates WHERE NOT is_bundled`) })
	const foreign = "0a25c5f0-0000-4000-8000-0000000000ff"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE guards SET name = 'Budi', employee_id = '0017' WHERE id = $1`, []any{guards[0]}},
		// Figures stay exportable after the guard left the site.
		{`UPDATE guards SET name = 'Siti', status = 'inactive' WHERE id = $1`, []any{guards[1]}},
		{`INSERT INTO payroll_rules (id, client_id, rule_kind, params, valid_from, created_by)
			VALUES (gen_random_uuid(), $1, 'shift_allowance', '{"amount_rupiah":25000,"applies_to":"every_shift"}', '2026-01-01', 'test')`, []any{client}},
		{`INSERT INTO payroll_export_templates (id, client_id, name, format, column_mapping) VALUES ($1, $2, 'Foreign', 'csv', '[{"our_field":"guard_name","their_column":"N"}]')`,
			[]any{foreign, e.newClient(admin, "Export Other", "")}},
	} {
		if _, err := e.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}

	// The templates offered: bundled ones, not another client's.
	hr := e.web(realmV, "exp-hr", "hr")
	var names []string
	for _, tmpl := range e.expect(e.do("GET", "/api/v1/payroll/export-templates?site_id="+site, hr, "", nil), 200, "templates for HR").list() {
		names = append(names, tmpl.(map[string]any)["name"].(string))
	}
	if got := strings.Join(names, "|"); got != "Gadjian ringkasan bulanan|Talenta monthly payroll" {
		t.Fatalf("templates %s", got)
	}

	export := func(token, template string) resp {
		return e.do("GET", "/api/v1/reports/payroll/export?site_id="+site+"&period="+payrollMonth+"&template_id="+template, token, "", nil)
	}
	audited := func() int {
		return e.count(`SELECT count(*) FROM export_audit WHERE site_id = $1 AND kind = 'payroll'`, site)
	}
	csvCells := func(r resp) map[string][]string {
		t.Helper()
		cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(r.raw, []byte("\xEF\xBB\xBF"))))
		cr.Comma = ';'
		rows, err := cr.ReadAll()
		if err != nil || len(rows) != 3 || strings.Join(rows[0], ";") != "NIK;Nama Karyawan;Jam Kerja;Lembur (jam);Tunjangan (Rp);Total Kotor (Rp)" {
			t.Fatalf("csv %q: %v", rows, err)
		}
		return map[string][]string{rows[1][1]: rows[1], rows[2][1]: rows[2]}
	}

	// Who may not, and what is refused: nothing is recorded.
	e.expect(export(e.web(realmV, "exp-client", "client-readonly"), gadjianTemplate), 403, "client user")
	e.expect(export(e.web(realm1, "exp-foreign", "admin"), gadjianTemplate), 404, "admin of another realm")
	e.wantCode(export(admin, foreign), 404, "not_found", "another client's template")
	e.wantCode(export(admin, ""), 404, "not_found", "no template")
	if n := audited(); n != 0 {
		t.Fatalf("refused exports left %d audit rows", n)
	}

	rows := csvCells(e.expect(export(hr, gadjianTemplate), 200, "gadjian"))
	if got := fmt.Sprint(rows["Budi"], rows["Siti"]); got != "[0017 Budi 9.0 1.0 25000 25000] [ Siti 8.0 0.0 25000 25000]" {
		t.Fatalf("csv rows %s", got)
	}
	if n := e.count(`SELECT count(*) FROM export_audit WHERE site_id = $1 AND kind = 'payroll' AND template_id = $2
		AND actor = $3 AND result = 'ok' AND bytes > 0 AND to_char(range_from AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') = '2026-02-01'`,
		site, gadjianTemplate, realmV+"/exp-hr"); n != 1 {
		t.Fatalf("audit rows of the export = %d, want 1", n)
	}
	page := e.expect(e.do("GET", "/api/v1/sites/"+site+"/chain/exports?kind=payroll", admin, "", nil), 200, "export list").obj()
	if l := page["rows"].([]any); len(l) != 1 || l[0].(map[string]any)["detail"] != "template Gadjian ringkasan bulanan" {
		t.Fatalf("export list %+v", page)
	}

	// After a correction the file holds the corrected figures.
	report := e.payrollReport(admin, site, payrollMonth)
	e.expect(e.do("POST", "/api/v1/reports/payroll/override", admin, "", map[string]any{
		"recap_run_id": report["recap_run_id"], "reason": "bonus", "after_lines": edited(t, report, "gross_rupiah", 3_000_000)}), 201, "override")
	f, err := excelize.OpenReader(bytes.NewReader(e.expect(export(admin, talentaTemplate), 200, "talenta").raw))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cells, err := f.GetRows("Payroll")
	if err != nil || len(cells) != 4 || fmt.Sprint(cells[3]) != "[ Total 17 1 3 0 50000 6000000]" {
		t.Fatalf("sheet %q: %v", cells, err)
	}
	if n := audited(); n != 2 {
		t.Fatalf("audit rows = %d, want 2", n)
	}
	for role, want := range map[string]int{"admin": 200, "hr": 200, "supervisor": 200, "guard": 403, "client-readonly": 403, "device": 403} {
		token := e.web(realmV, "exp-role-"+role, role)
		e.expect(e.do("GET", "/api/v1/payroll/export-templates?site_id="+site, token, "", nil), want, "templates as "+role)
		e.expect(export(token, gadjianTemplate), want, "export as "+role)
	}
}

// The calendar of migration 025 decides which hours are holiday hours; a client
// can add a day or opt out of one.
func TestPayrollHolidaysFollowTheClient(t *testing.T) {
	e, admin := payrollEnv(t)
	site, _ := e.payrollSite(admin, "Holiday Acme", 8) // one 8-hour shift on 2026-02-02
	hours := func() float64 {
		return e.payrollReport(admin, site, payrollMonth)["totals"].(map[string]any)["holiday_hours"].(float64)
	}
	set := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	if h := hours(); h != 0 {
		t.Fatalf("holiday hours on a working day = %v", h)
	}
	set(`INSERT INTO client_holidays (client_id, date, name) VALUES ($1, '2026-02-02', 'Company day')`, e.siteClient(site))
	if h := hours(); h != 8 {
		t.Fatalf("holiday hours on the client's own holiday = %v, want 8", h)
	}
	set(`DELETE FROM client_holidays`)
	set(`UPDATE shifts SET start_time = start_time + interval '15 days', end_time = end_time + interval '15 days' WHERE site_id = $1`, site)
	if h := hours(); h != 8 { // 2026-02-17, Imlek
		t.Fatalf("holiday hours on a national holiday = %v, want 8", h)
	}
	set(`INSERT INTO client_holidays (client_id, date, name) VALUES ($1, '2026-02-17', '')`, e.siteClient(site))
	if h := hours(); h != 0 {
		t.Fatalf("holiday hours after the client opted out = %v, want 0", h)
	}
}
