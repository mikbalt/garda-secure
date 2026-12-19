//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TAQ-33 PR 1: payroll rule CRUD under the client of a site the caller may
// see. Covers every rule kind, the per-kind CHECK, scope precedence columns,
// and the access rules (siteFor, admin role, foreign client hidden as 404).
func TestPayrollRuleCRUD(t *testing.T) {
	e := clientsEnv(t)
	admin := e.web(realmV, "pay-admin", "admin")
	client := e.newClient(admin, "Pay Acme", "")
	site := e.newSite(admin, map[string]any{"name": "pay site", "client_org_id": client}).str("id")
	otherClient := e.newClient(admin, "Pay Other", "")
	otherSite := e.newSite(admin, map[string]any{"name": "pay other", "client_org_id": otherClient}).str("id")

	today := time.Now().UTC().Format("2006-01-02")

	// A rule with site_without_client is refused.
	noClient := e.newSite(admin, map[string]any{"name": "pay unclaimed"}).str("id")
	e.wantCode(e.do("POST", "/api/v1/payroll/rules", admin, "",
		map[string]any{"site_id": noClient, "scope": "client", "rule_kind": "overtime_daily",
			"params": map[string]any{"threshold_hours": 8, "multiplier": 1.5}, "valid_from": today}),
		400, "site_without_client", "no-client site")

	// A supervisor / HR cannot create or list payroll rules.
	for _, role := range []string{"supervisor", "hr", "client-readonly"} {
		tok := e.web(realmV, "pay-"+role, role)
		e.expect(e.do("GET", "/api/v1/payroll/rules?site_id="+site, tok, "", nil), 403, role+" list")
		e.expect(e.do("POST", "/api/v1/payroll/rules", tok, "",
			map[string]any{"site_id": site, "scope": "client", "rule_kind": "overtime_daily",
				"params": map[string]any{"threshold_hours": 8, "multiplier": 1.5}, "valid_from": today}),
			403, role+" create")
	}

	create := func(body map[string]any) resp {
		return e.do("POST", "/api/v1/payroll/rules", admin, "", body)
	}

	// Every rule kind accepts its params and rejects malformed ones.
	cases := []struct {
		kind   string
		good   map[string]any
		bad    map[string]any
		badVal string
	}{
		{"overtime_daily", map[string]any{"threshold_hours": 8, "multiplier": 1.5}, map[string]any{"threshold_hours": -1, "multiplier": 1.5}, "threshold_hours"},
		{"night_diff", map[string]any{"window_start": "22:00", "window_end": "05:00", "multiplier": 1.25}, map[string]any{"window_start": "25:00", "window_end": "05:00", "multiplier": 1.25}, "window_start"},
		{"shift_allowance", map[string]any{"amount_rupiah": 25000, "applies_to": "night"}, map[string]any{"amount_rupiah": 25000, "applies_to": "weekend"}, "applies_to"},
	}
	for _, c := range cases {
		r := e.expect(create(map[string]any{"site_id": site, "scope": "client", "rule_kind": c.kind,
			"params": c.good, "valid_from": today}), 201, c.kind+" good").obj()
		if r["client_id"] != client || r["rule_kind"] != c.kind {
			t.Errorf("%s create: %+v", c.kind, r)
		}
		e.wantCode(create(map[string]any{"site_id": site, "scope": "client", "rule_kind": c.kind,
			"params": c.bad, "valid_from": today}), 400, "payroll_params", c.kind+" bad "+c.badVal)
	}

	// Kinds the recap never applied are refused (TAQ-81).
	for _, kind := range []string{"overtime_weekly", "holiday_multiplier"} {
		e.wantCode(create(map[string]any{"site_id": site, "scope": "client", "rule_kind": kind,
			"params": map[string]any{"threshold_hours": 40, "multiplier": 2}, "valid_from": today}), 400, "payroll_rule_kind", kind)
	}

	// A second active rule at the same scope and kind is rejected by the
	// partial unique index.
	e.wantCode(create(map[string]any{"site_id": site, "scope": "client", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 7, "multiplier": 1.75}, "valid_from": today}),
		409, "duplicate", "second active client-level rule")

	// A site-level rule is distinct from a client-level one.
	siteRule := e.expect(create(map[string]any{"site_id": site, "scope": "site", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 7, "multiplier": 1.75}, "valid_from": today}),
		201, "site-level").obj()
	if siteRule["site_id"] != site {
		t.Errorf("site-level rule stored site_id = %v, want %s", siteRule["site_id"], site)
	}

	// A guard-group scope needs guard_group_id; a bad UUID is rejected.
	e.wantCode(create(map[string]any{"site_id": site, "scope": "guard_group", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 6, "multiplier": 2}, "valid_from": today}),
		400, "payroll_group_required", "group without id")
	e.wantCode(create(map[string]any{"site_id": site, "scope": "guard_group", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 6, "multiplier": 2}, "valid_from": today,
		"guard_group_id": "not-a-uuid"}),
		400, "payroll_group_required", "group with bad uuid")
	groupID := uuid.NewString()
	groupRule := e.expect(create(map[string]any{"site_id": site, "scope": "guard_group", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 6, "multiplier": 2}, "valid_from": today,
		"guard_group_id": groupID}),
		201, "guard-group rule").obj()
	if groupRule["guard_group_id"] != groupID {
		t.Errorf("group rule stored guard_group_id = %v, want %s", groupRule["guard_group_id"], groupID)
	}

	// List returns every rule of this client, nothing of the other.
	otherRule := e.expect(create(map[string]any{"site_id": otherSite, "scope": "client", "rule_kind": "overtime_daily",
		"params": map[string]any{"threshold_hours": 8, "multiplier": 1.5}, "valid_from": today}),
		201, "other client's rule").obj()
	list := e.expect(e.do("GET", "/api/v1/payroll/rules?site_id="+site, admin, "", nil), 200, "list").list()
	gotIDs := map[string]bool{}
	for _, r := range list {
		gotIDs[r.(map[string]any)["id"].(string)] = true
	}
	if gotIDs[otherRule["id"].(string)] {
		t.Errorf("list leaks another client's rule")
	}
	wantN := len(cases) + 2 // one of each kind + site rule + group rule
	if len(list) != wantN {
		t.Errorf("list has %d rules, want %d", len(list), wantN)
	}

	// Update changes params and validity; kind stays.
	updated := e.expect(e.do("PUT", "/api/v1/payroll/rules/"+siteRule["id"].(string), admin, "",
		map[string]any{"params": map[string]any{"threshold_hours": 7.5, "multiplier": 2.0},
			"valid_from": today, "valid_to": today}), 200, "update").obj()
	if updated["rule_kind"] != "overtime_daily" {
		t.Errorf("rule_kind must not change: %+v", updated)
	}

	// A rule under another client is a 404 for an admin who may not see it.
	otherRealmAdmin := e.web(realm1, "pay-other-realm", "admin")
	e.expect(e.do("GET", "/api/v1/payroll/rules?site_id="+site, otherRealmAdmin, "", nil), 404, "foreign list")
	e.expect(e.do("PUT", "/api/v1/payroll/rules/"+siteRule["id"].(string), otherRealmAdmin, "",
		map[string]any{"params": map[string]any{"threshold_hours": 8, "multiplier": 1.5}, "valid_from": today}),
		404, "foreign update")
	e.expect(e.do("DELETE", "/api/v1/payroll/rules/"+siteRule["id"].(string), otherRealmAdmin, "", nil),
		404, "foreign delete")

	// Delete removes the row.
	e.expect(e.do("DELETE", "/api/v1/payroll/rules/"+siteRule["id"].(string), admin, "", nil), 204, "delete")
	var left int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM payroll_rules WHERE id = $1`, siteRule["id"].(string)).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("rule still in DB after delete")
	}

	// Cleanup so the test leaves no payroll rows behind.
	t.Cleanup(func() { ownerExec(t, e.pool, `DELETE FROM payroll_rules`) })
}
