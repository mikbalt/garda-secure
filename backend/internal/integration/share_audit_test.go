//go:build integration

package integration

import "testing"

// TAQ-65 (D-138): a report handed to WhatsApp leaves one audit row, and a
// refused request leaves none.
func TestShareAudit(t *testing.T) {
	e := newEnv(t)
	site := packSite(t, e, "share").site
	share := func(token, report, from, to string) resp {
		return e.do("POST", "/api/v1/reports/share-audit", token, "", map[string]any{"site_id": site, "report": report, "from": from, "to": to})
	}
	client := e.web(realm4, "share-client", "client-readonly")

	e.expect(share(e.web(realm1, "share-foreign", "admin"), "daily", "2026-11-01", "2026-11-01"), 404, "another realm")
	e.wantCode(share(client, "salaries of Budi", "2026-11-01", "2026-11-30"), 400, "invalid_report", "free text")
	e.wantCode(share(client, "monthly", "", ""), 400, "invalid_date", "no period")
	e.wantCode(share(client, "monthly", "2026-11-30", "2026-11-01"), 400, "invalid_range", "reversed period")
	if n := e.count(`SELECT count(*) FROM export_audit WHERE site_id = $1`, site); n != 0 {
		t.Fatalf("refused requests left %d rows", n)
	}

	e.expect(share(client, "monthly", "2026-11-01", "2026-11-30"), 204, "client user")
	rows := e.expect(e.do("GET", "/api/v1/sites/"+site+"/chain/exports?kind=share_whatsapp", e.web(realm4, "share-admin", "admin"), "", nil), 200, "export list").obj()["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want 1", rows)
	}
	row := rows[0].(map[string]any)
	for k, want := range map[string]any{"actor": realm4 + "/share-client", "detail": "report monthly", "result": "ok"} {
		if row[k] != want {
			t.Errorf("%s = %v, want %v", k, row[k], want)
		}
	}
	if n := e.count(`SELECT count(*) FROM export_audit WHERE site_id = $1 AND range_from = '2026-11-01Z' AND range_to = '2026-12-01Z'`, site); n != 1 {
		t.Errorf("the row does not cover November: %+v", row)
	}
}
