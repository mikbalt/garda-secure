//go:build integration

package integration

import (
	"strings"
	"testing"
)

// TAQ-33 PR 5 (D-137): an admin keeps a client's own export templates.

func column(field, label string) any {
	return map[string]any{"our_field": field, "their_column": label}
}

func TestPayrollTemplateCRUD(t *testing.T) {
	e, admin := payrollEnv(t)
	site, _ := e.payrollSite(admin, "Template Acme", 8)
	client := e.siteClient(site)
	t.Cleanup(func() {
		ownerExec(t, e.pool, `ALTER TABLE export_audit DISABLE TRIGGER USER`, `DELETE FROM export_audit WHERE template_id IS NOT NULL`,
			`ALTER TABLE export_audit ENABLE TRIGGER USER`, `DELETE FROM payroll_export_templates WHERE NOT is_bundled`)
	})
	const path = "/api/v1/payroll/export-templates"
	body := func(name string, cols ...any) map[string]any {
		return map[string]any{"client_id": client, "name": name, "format": "csv", "column_mapping": cols}
	}
	gross := column("gross_rupiah", "Total")

	// is_bundled is not the caller's to set, and the column order is kept.
	b := body(" Acme payroll ", gross, column("guard_name", " Nama "))
	b["is_bundled"] = true
	made := e.expect(e.do("POST", path, admin, "", b), 201, "create").obj()
	id := made["id"].(string)
	cols := made["column_mapping"].([]any)
	if made["name"] != "Acme payroll" || made["client_id"] != client || made["is_bundled"] != false || len(cols) != 2 ||
		cols[0].(map[string]any)["their_column"] != "Total" || cols[1].(map[string]any)["their_column"] != "Nama" {
		t.Fatalf("created %+v", made)
	}
	if got := e.expect(e.do("GET", path+"/"+id, admin, "", nil), 200, "read"); got.str("name") != "Acme payroll" {
		t.Fatalf("read %s", got.raw)
	}
	e.wantCode(e.do("POST", path, admin, "", body("Acme payroll", gross)), 409, "duplicate", "same name")

	// What create and update refuse alike.
	for what, bad := range map[string]map[string]any{
		"unknown field":    body("x", column("salary", "Salary")),
		"duplicate label":  body("x", gross, column("guard_name", " Total")),
		"duplicate field":  body("x", gross, column("gross_rupiah", "Other")),
		"empty label":      body("x", column("gross_rupiah", "  ")),
		"control in label": body("x", column("gross_rupiah", "a\x00b")),
		"no columns":       body("x"),
	} {
		e.wantCode(e.do("POST", path, admin, "", bad), 400, "template_columns_invalid", "create: "+what)
		e.wantCode(e.do("PUT", path+"/"+id, admin, "", bad), 400, "template_columns_invalid", "update: "+what)
	}
	e.wantCode(e.do("POST", path, admin, "", body("  ", gross)), 400, "name_required", "no name")
	e.wantCode(e.do("POST", path, admin, "", body("x", column("gross_rupiah", strings.Repeat("x", 101)))), 400, "field_too_long", "long label")
	asObject := body("x")
	asObject["column_mapping"] = map[string]any{"gross_rupiah": "Total"}
	e.wantCode(e.do("POST", path, admin, "", asObject), 400, "invalid_body", "mapping without an order")
	pdf := body("x", gross)
	pdf["format"] = "pdf"
	e.wantCode(e.do("POST", path, admin, "", pdf), 400, "invalid_format", "pdf")

	// Bundled templates are for reading only.
	bundled := path + "/" + gadjianTemplate
	e.expect(e.do("GET", bundled, admin, "", nil), 200, "read bundled")
	e.wantCode(e.do("PUT", bundled, admin, "", body("mine", gross)), 403, "bundled_template_readonly", "update bundled")
	e.wantCode(e.do("DELETE", bundled, admin, "", nil), 403, "bundled_template_readonly", "delete bundled")

	// Another client's admin, and staff who are not admins.
	foreign := e.web(realm1, "tpl-foreign", "admin")
	hr := e.web(realmV, "tpl-hr", "hr")
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"GET", path + "/" + id, nil}, {"POST", path, body("theirs", gross)}, {"PUT", path + "/" + id, body("theirs", gross)}, {"DELETE", path + "/" + id, nil},
	} {
		e.wantCode(e.do(r.method, r.path, foreign, "", r.body), 404, "not_found", "foreign "+r.method)
		e.expect(e.do(r.method, r.path, hr, "", r.body), 403, "hr "+r.method)
	}

	// An update changes the name and the columns only, with both states in the audit log.
	change := body("Acme v2", column("guard_name", "Petugas"), gross)
	change["format"], change["client_id"] = "xlsx", site
	if got := e.expect(e.do("PUT", path+"/"+id, admin, "", change), 200, "update").obj(); got["name"] != "Acme v2" || got["format"] != "csv" || got["client_id"] != client {
		t.Fatalf("updated %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE resource_id = $1
		AND before_state::text LIKE '%Acme payroll%' AND after_state::text LIKE '%Acme v2%'`, id); n != 1 {
		t.Fatalf("audit rows of the update = %d, want 1", n)
	}

	// The export writes the new columns; from then on the audit needs the template.
	file := e.expect(e.do("GET", "/api/v1/reports/payroll/export?site_id="+site+"&period="+payrollMonth+"&template_id="+id, admin, "", nil), 200, "export")
	if !strings.HasPrefix(string(file.raw), "\xEF\xBB\xBFPetugas;Total\r\n") {
		t.Fatalf("export %q", file.raw)
	}
	e.wantCode(e.do("DELETE", path+"/"+id, admin, "", nil), 409, "template_in_use", "delete an exported template")
	e.expect(e.do("GET", path+"/"+id, admin, "", nil), 200, "still there")

	unused := e.expect(e.do("POST", path, admin, "", body("Unused", gross)), 201, "create unused").str("id")
	e.expect(e.do("DELETE", path+"/"+unused, admin, "", nil), 204, "delete unused")
	e.wantCode(e.do("GET", path+"/"+unused, admin, "", nil), 404, "not_found", "deleted")
}
