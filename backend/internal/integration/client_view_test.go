//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/config"
)

// D-141: a client user reads no vendor-internal value and changes nothing.

// vendorOnly are the JSON keys (with the parent where the name is common) that
// are empty for a client user, on every route.
var vendorOnly = []string{
	"flags", "scan_flags", "flagged_scans", "device_id", "override_reason", "needs_review", "selfie_object_key",
	"amendments.reason", "amended_by", "created_by", "keycloak_realm", "client_id", "employee_id",
	"sos_alerts_unacknowledged", "open_defects", "attendance_pending_review",
}

// clientKeys are all other JSON keys a client user may receive. A field that is
// new in any answer fails the test until it is listed here, or blanked in
// handler/client_view.go and listed above.
var clientKeys = strings.Fields(`
	absent absent_today active active_patrols amended amendments anchor_seq attendance_id attendance_pct
	attended_today available can_edit_targets chained_at changes checked checked_at checkpoints class client
	client_org_id clock_in_at completion_pct compliance_pct config_json content_type created_at current date
	days_absent days_late days_present days_upcoming description due_at early_out early_out_days early_out_minutes
	enabled entries entry_hash events expectation_id expected fcm first_break from from_seq guard_id guard_name
	guards heads height hours_worked id incident incident_high incident_id incidents_by_severity key kind language
	last_scan_at late late_minutes late_start location message method missed month name newest_head_seq object_key
	occurred_at on_time_pct open_incidents order_index origin patrol_completion_pct patrol_compliance
	patrol_not_started patrol_sessions pending photo_object_keys photos present previous previous_month progress
	qr_code qr_signed qr_version reason received_at record record_id records_not_checked route_id route_name rows
	scan_id scanned scanned_at scanned_by scanned_count schedule_compliance_pct scheduled_days scheduled_patrols
	scheduled_shifts seq session session_id severity shift_end shift_id shift_start shifts shifts_today site_id
	site_name sites size_bytes sla_breaches sos_acknowledged sos_alerts sos_response_minutes started_at
	started_on_time state status summary targets timezone to to_seq tone total total_checkpoints total_hours
	totals trust type updated_at uploaded url valid valid_pinned vapid_public_key webpush weekly_attendance width`)

// clientWrites are the only calls besides GET that a client user may make:
// the ticket of the live view and the user's own push settings.
var clientWrites = []string{
	"POST /api/v1/ws/ticket",
	"POST /api/v1/push/subscriptions", "DELETE /api/v1/push/subscriptions/:id",
	"PUT /api/v1/push/preferences", "POST /api/v1/push/test",
	"POST /api/v1/reports/share-audit", // the audit row of the client's own share (D-138)
}

// eachKey calls fn for every key of a JSON value with the name of its parent.
func eachKey(parent string, v any, fn func(parent, key string, v any)) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			eachKey(parent, e, fn)
		}
	case map[string]any:
		for k, e := range x {
			fn(parent, k, e)
			eachKey(k, e, fn)
		}
	}
}

func emptyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func TestClientUserIsReadOnly(t *testing.T) {
	s3 := &fakeS3{objs: map[string]fakeObj{}}
	srv := httptest.NewServer(s3)
	defer srv.Close()
	e := clientsEnv(t, func(c *config.Config) { c.MinioEndpoint = strings.TrimPrefix(srv.URL, "http://") })
	ctx := context.Background()
	now := time.Now().Add(-time.Minute).In(mustLoc(t, "Asia/Jakarta"))
	today, from, to := now.Format("2006-01-02"), now.AddDate(0, 0, -2).Format("2006-01-02"), now.AddDate(0, 0, 5).Format("2006-01-02")

	// Both kinds of client user (D-108): bound to a client of the vendor realm by
	// the client_org claim, and a reader in the client's own realm without one.
	run := uuid.NewString()[:8]
	adminV, adminD := e.web(realmV, "cv-admin-v", "admin"), e.web(realmD, "cv-admin-d", "admin")
	shared := e.newClient(adminV, "cv shared "+run, "")
	e.newClient(adminV, "cv dedicated "+run, realmD)
	inVendor, inOwn := e.newTenant(realmV, adminV, "cv-v-"+run), e.newTenant(realmD, adminD, "cv-d-"+run)
	e.expect(e.setClient(adminV, inVendor.site, shared), 200, "group")
	sites := []string{inVendor.site, inOwn.site}
	for _, q := range []string{
		`DELETE FROM notification_log WHERE status = 'queued' AND site_id = ANY($1)`,
		`UPDATE sites SET client_id = 'cv-ref' WHERE id = ANY($1)`,
		`UPDATE guards SET employee_id = 'CV-' || id::text WHERE site_id = ANY($1)`,
		`UPDATE attendance_records SET flags = '{guard_unverified}', override_reason = 'cv-internal', selfie_object_key = 'cv' WHERE site_id = ANY($1)`,
		`UPDATE patrol_sessions SET flags = '{guard_unverified}' WHERE site_id = ANY($1)`,
		`UPDATE checkpoint_scans SET flags = '{gps_far}' WHERE session_id IN (SELECT id FROM patrol_sessions WHERE site_id = ANY($1))`,
		`UPDATE incidents SET flags = '{guard_unverified}' WHERE site_id = ANY($1)`,
	} {
		if _, err := e.pool.Exec(ctx, q, sites); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, tn := range []*tenant{inVendor, inOwn} {
		e.expect(e.do("POST", "/api/v1/incidents/"+tn.incident+"/amendments", adminV, "", map[string]any{
			"changes": map[string]any{"location": "Dock"}, "reason": "cv-internal"}), 201, "amendment")
	}

	type call struct{ route, path string }
	calls := []call{}
	paths := map[string]bool{}
	for _, c := range scopedRoutes(today, from, to) {
		if !c.tablet || !paths[c.route] {
			calls, paths[c.route] = append(calls, call{c.route, c.path}), true
		}
	}
	for _, l := range listRoutes {
		calls, paths[l.route] = append(calls, call{l.route, strings.ReplaceAll(l.path, "{span}", "from="+from+"&to="+to)}), true
	}
	for _, r := range unscopedRoutes["public"] { // no token at all: a client role changes nothing
		paths[r] = true
	}
	param := regexp.MustCompile(`:\w+`)
	for _, r := range e.app.GetRoutes(true) {
		if name := r.Method + " " + strings.TrimSuffix(r.Path, "/"); r.Method != "HEAD" && !paths[name] {
			calls = append(calls, call{name, param.ReplaceAllString(strings.TrimPrefix(r.Path, "/api/v1"), uuid.NewString())})
		}
	}

	// seen are the vendor-only keys that staff really get a value under.
	seen := map[string]bool{}
	vendorKey := func(parent, key string) string {
		for _, k := range []string{key, parent + "." + key} {
			if slices.Contains(vendorOnly, k) {
				return k
			}
		}
		return ""
	}
	written := func() [2]int {
		return [2]int{e.count(`SELECT count(*) FROM recap_runs`), e.count(`SELECT count(*) FROM record_chain`)}
	}
	for _, who := range []struct {
		name, token, staff string
		tenant             *tenant
	}{
		{"client user", e.claims(realmV, "cv-bound", bound([]string{shared}, []string{"by-client"}), "client-readonly"), adminV, inVendor},
		{"reader of a client's own realm", e.web(realmD, "cv-reader", "client-readonly"), adminD, inOwn},
	} {
		answered := 0
		for _, c := range calls {
			method, _, _ := strings.Cut(c.route, " ")
			path := "/api/v1" + who.tenant.fill(c.path)
			var body any
			if method != "GET" {
				body = map[string]any{"site_id": who.tenant.site}
			}
			before := written()
			r := e.do(method, path, who.token, "", body)
			if after := written(); after != before {
				t.Errorf("%s: %s wrote to the chain: recap_runs, record_chain %v -> %v", who.name, c.route, before, after)
			}
			if method != "GET" {
				if !slices.Contains(clientWrites, c.route) && r.status != 403 {
					t.Errorf("%s: %s: %d %.200s, want 403", who.name, c.route, r.status, r.raw)
				}
				continue
			}
			var answer any
			if r.status != 200 || json.Unmarshal(r.raw, &answer) != nil {
				continue
			}
			answered++
			eachKey("", answer, func(parent, key string, v any) {
				switch {
				case c.route == "GET /api/v1/me": // the caller's own token
				case key == "reason" && strings.HasSuffix(c.route, "/chain"): // why the check proves nothing, a code
				case parent == "changes" || parent == "incidents_by_severity": // keyed by value
				case vendorKey(parent, key) != "":
					if !emptyJSON(v) {
						t.Errorf("%s: %s shows %s.%s = %v", who.name, c.route, parent, key, v)
					}
				case !slices.Contains(clientKeys, key):
					t.Errorf("%s: %s has the new field %s.%s: list it in clientKeys or blank it in client_view.go", who.name, c.route, parent, key)
				}
			})
			var all any
			_ = json.Unmarshal(e.do(method, path, who.staff, "", nil).raw, &all)
			eachKey("", all, func(parent, key string, v any) {
				if k := vendorKey(parent, key); k != "" && !emptyJSON(v) {
					seen[k] = true
				}
			})
		}
		if answered < 20 {
			t.Errorf("%s: only %d reads answered: the test proves too little", who.name, answered)
		}

		// The same values in the file formats, which staff keep.
		get := func(token, path string) []byte {
			t.Helper()
			return e.expect(e.do("GET", "/api/v1"+who.tenant.fill(path), token, "", nil), 200, path).raw
		}
		for path, texts := range map[string][]string{
			"/reports/attendance/daily?site_id={site}&date=" + today + "&format=csv":             {"Employee ID", "Override reason", "cv-internal"},
			"/reports/patrol/sessions?site_id={site}&from=" + from + "&to=" + to + "&format=csv": {"Flagged scans"},
		} {
			for _, s := range texts {
				if !bodyHas(get(who.staff, path), s) || bodyHas(get(who.token, path), s) {
					t.Errorf("%s: %s: want %q for staff only", who.name, path, s)
				}
			}
		}
		t.Run("incident PDF/"+who.name, func(t *testing.T) { // skipped without pdftotext
			staffPDF := pdfText(t, get(who.staff, "/incidents/{incident}/pdf"))
			clientPDF := pdfText(t, get(who.token, "/incidents/{incident}/pdf"))
			for _, s := range []string{"guard_unverified", "cv-internal", "cv-admin-v"} {
				if !strings.Contains(staffPDF, s) || strings.Contains(clientPDF, s) {
					t.Errorf("want %q for staff only", s)
				}
			}
			if !strings.Contains(clientPDF, "location:Dock") {
				t.Errorf("the PDF does not show what was amended:\n%s", clientPDF)
			}
		})

		// The proof pack (D-143): of their own sites, made now, recorded; not the kept copy, the bundle or the log.
		month := now.Format("2006-01")
		pack := "/sites/{site}/proof-pack?lang=en&month=" + month
		other := inOwn
		if who.tenant == inOwn {
			other = inVendor
		}
		audited := func() int { return e.count(`SELECT count(*) FROM export_audit WHERE kind = 'proof_pack'`) }
		before := audited()
		staffPack, clientPack := get(who.staff, pack), get(who.token, pack)
		if n := audited() - before; n != 2 {
			t.Errorf("%s: %d export audit rows for 2 packs", who.name, n)
		}
		for path, want := range map[string]int{
			who.tenant.fill(pack + "&stored=true"):                                   403,
			who.tenant.fill("/sites/{site}/chain/export?from=" + from + "&to=" + to): 403,
			who.tenant.fill("/sites/{site}/chain/exports"):                           403,
			other.fill(pack): 404,
		} {
			if r := e.do("GET", "/api/v1"+path, who.token, "", nil); r.status != want {
				t.Errorf("%s: %s: %d %.200s, want %d", who.name, path, r.status, r.raw, want)
			}
		}
		t.Run("proof pack/"+who.name, func(t *testing.T) { // skipped without pdftotext
			staffPDF, clientPDF := pdfText(t, staffPack), pdfText(t, clientPack)
			for _, s := range []string{"guard_unverified", "Scanswithawarningflag"} {
				if !strings.Contains(staffPDF, s) || strings.Contains(clientPDF, s) {
					t.Errorf("want %q for staff only", s)
				}
			}
			// The updates above changed chained records, so the chain check fails.
			if s := "didnotverify.Contactyourprovider."; strings.Contains(staffPDF, s) || !strings.Contains(clientPDF, s) {
				t.Errorf("want the banner %q for the client only", s)
			}
		})

		// A tablet shares GET /patrol/sessions/:id and keeps the flags.
		tablet := e.expect(e.do("GET", "/api/v1/patrol/sessions/"+who.tenant.session, who.tenant.tablet, who.tenant.guard, nil), 200, "tablet")
		if !bodyHas(tablet.raw, "guard_unverified") || !bodyHas(tablet.raw, "gps_far") {
			t.Errorf("the tablet lost the session flags: %s", tablet.raw)
		}
	}
	for _, k := range vendorOnly {
		if !seen[k] {
			t.Errorf("staff never got a value under %q: the test proves nothing about it", k)
		}
	}
}
