//go:build integration

package integration

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/middleware"
)

// TAQ-158 (D-194, D-196, D-200): a guard QR pairs the guard's own phone as a
// PWA, only after the issuer's Setujui; the phone gets a session cookie, opens
// with the guard's PIN and may patrol and send SOS, nothing else. Each test
// names the PairToken.tla rule it covers.

const phoneLabel = "Chrome, Android 14"

type phoneEnv struct {
	*pairEnv
	guard string
}

func newPhoneEnv(t *testing.T, opts ...func(*config.Config)) *phoneEnv {
	t.Helper()
	p := newPairEnv(t, opts...)
	g := p.expect(p.do("POST", "/api/v1/guards", p.admin, "", map[string]any{"name": "Budi " + t.Name(), "site_id": p.site}), 201, "guard").str("id")
	p.expect(p.do("PUT", "/api/v1/guards/"+g+"/pin", p.admin, "", map[string]any{"pin": "4826"}), 200, "set pin")
	return &phoneEnv{pairEnv: p, guard: g}
}

func (p *phoneEnv) issueGuard() (id, code string) {
	p.t.Helper()
	r := p.expect(p.do("POST", "/api/v1/pair-tokens", p.admin, "", map[string]any{"scope": "guard", "site_id": p.site, "guard_id": p.guard}), 201, "issue guard QR").obj()
	return r["id"].(string), r["code"].(string)
}

func (p *phoneEnv) redeemPhone(code, install string) resp {
	p.t.Helper()
	return p.do("POST", "/api/v1/pair/redeem", "", "", map[string]any{"code": code, "install_id": install, "client": "phone", "label": phoneLabel})
}

// collect polls until the phone holds its credential and returns the cookie value.
func (p *phoneEnv) collect(code, install string) (string, map[string]any) {
	p.t.Helper()
	r := p.expect(p.redeemPhone(code, install), 200, "collect")
	sc := r.hdr.Get("Set-Cookie")
	for _, want := range []string{"path=/", "secure", "httponly", "samesite=strict", "max-age=2592000"} { // attribute names ignore case
		if !strings.HasPrefix(sc, "__Host-garda_phone=") || !strings.Contains(strings.ToLower(sc), want) {
			p.t.Fatalf("Set-Cookie %q lacks %q", sc, want)
		}
	}
	v := strings.TrimPrefix(strings.SplitN(sc, ";", 2)[0], "__Host-garda_phone=")
	if len(v) < 43 {
		p.t.Fatalf("phone secret too short: %d chars", len(v))
	}
	return v, r.obj()
}

// pair runs issue, scan, Setujui and collect for one phone install.
func (p *phoneEnv) pair(install string) string {
	p.t.Helper()
	id, code := p.issueGuard()
	p.expect(p.redeemPhone(code, install), 202, "scan")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 200, "Setujui")
	c, _ := p.collect(code, install)
	return c
}

// phone sends a request as the paired phone: its cookie, X-Garda-Client and
// an optional guard token.
func (p *phoneEnv) phone(method, path, cookie, guardToken string, body any) resp {
	p.t.Helper()
	h := map[string]string{"Cookie": "__Host-garda_phone=" + cookie, "X-Garda-Client": "phone"}
	if guardToken != "" {
		h[middleware.GuardTokenHeader] = guardToken
	}
	return p.doH(method, path, "", "", body, h)
}

func (p *phoneEnv) unlock(cookie string) string {
	p.t.Helper()
	r := p.expect(p.phone("POST", "/api/v1/device/guard-sessions", cookie, "", map[string]any{"guard_id": p.guard, "pin": "4826"}), 200, "PIN unlock")
	if r.str("token") == "" || r.str("guard_id") != p.guard {
		p.t.Fatalf("guard session = %s", r.raw)
	}
	return r.str("token")
}

// The happy path, NoCredentialWithoutApproval, OneDeviceGetsTheCredential,
// the PIN gate and the patrol + SOS scope.
func TestPairGuardPhoneByQR(t *testing.T) {
	p := newPhoneEnv(t)
	id, code := p.issueGuard()

	// A tablet that scans a guard QR is refused and does not use up the code.
	p.wantCode(p.redeem(code, installB), 409, "pair_wrong_device", "tablet scans a guard QR")
	if p.state(id) != "open" {
		t.Fatal("a wrong-device scan used up the code")
	}

	p.expect(p.redeemPhone(code, installA), 202, "scan")
	if w := p.expect(p.redeemPhone(code, installA), 202, "poll before Setujui"); w.hdr.Get("Set-Cookie") != "" {
		t.Fatal("a cookie before Setujui")
	}
	// NoCredentialWithoutApproval: no phone session exists before Setujui.
	if n := p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1`, p.guard); n != 0 {
		t.Fatal("a phone session exists before Setujui")
	}
	// OneDeviceGetsTheCredential: another phone that scans the copy loses.
	p.wantCode(p.redeemPhone(code, installB), 409, "pair_code_used", "second phone before Setujui")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 200, "Setujui")
	p.wantCode(p.redeemPhone(code, installB), 409, "pair_code_used", "second phone after Setujui")

	cookie, en := p.collect(code, installA)
	guard, _ := en["guard"].(map[string]any)
	site, _ := en["site"].(map[string]any)
	if en["kind"] != "phone" || guard["id"] != p.guard || guard["name"] != "Budi "+t.Name() || site["id"] != p.site || site["time_zone"] == nil {
		t.Fatalf("enrollment = %v", en)
	}
	sum := sha256.Sum256([]byte(cookie))
	if p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1 AND site_id = $2 AND secret_hash = $3 AND label = $4
		AND revoked_at IS NULL AND keycloak_realm = $5`, p.guard, p.site, sum[:], phoneLabel, realm4) != 1 {
		t.Fatal("no active guard_phones row holding sha256(secret)")
	}
	if p.count(`SELECT count(*) FROM pair_tokens t JOIN guard_phones g ON g.id = t.guard_phone_id WHERE t.id = $1 AND g.paired_via = t.id`, id) != 1 {
		t.Fatal("pair_tokens.guard_phone_id not set")
	}
	if st := p.expect(p.do("GET", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 200, "status").obj(); st["device"].(map[string]any)["kind"] != "phone" {
		t.Fatalf("status after collection = %v", st)
	}
	if n := p.count(`SELECT count(*) FROM audit_log WHERE position($1 in coalesce(after_state::text, '') || coalesce(summary::text, '')) > 0
		OR position($2 in coalesce(after_state::text, '') || coalesce(summary::text, '')) > 0`, code, cookie); n != 0 {
		t.Fatalf("%d audit rows hold the code or the phone secret", n)
	}

	// The cookie alone is not enough (CSRF): X-Garda-Client is required.
	if r := p.doH("GET", "/api/v1/device/routes", "", "", nil, map[string]string{"Cookie": "__Host-garda_phone=" + cookie}); r.status != 401 {
		t.Fatalf("cookie without X-Garda-Client: %d %s", r.status, r.raw)
	}
	p.expect(p.phone("GET", "/api/v1/device/routes", "not-a-session", "", nil), 401, "unknown cookie")

	// PIN gate: the wrong PIN is refused, the right one gives the guard token;
	// the phone can never unlock another guard.
	p.wantCode(p.phone("POST", "/api/v1/device/guard-sessions", cookie, "", map[string]any{"guard_id": p.guard, "pin": "0000"}), 401, "invalid_pin", "wrong PIN")
	other := p.expect(p.do("POST", "/api/v1/guards", p.admin, "", map[string]any{"name": "Other", "site_id": p.site}), 201, "guard").str("id")
	p.expect(p.do("PUT", "/api/v1/guards/"+other+"/pin", p.admin, "", map[string]any{"pin": "5937"}), 200, "set pin")
	p.wantCode(p.phone("POST", "/api/v1/device/guard-sessions", cookie, "", map[string]any{"guard_id": other, "pin": "5937"}), 403, "guard_not_allowed", "another guard's PIN")
	tok := p.unlock(cookie)

	// Patrol: routes, start, scan, end, all as this guard.
	route := p.expect(p.do("POST", "/api/v1/patrol/routes", p.admin, "", map[string]any{
		"site_id": p.site, "name": "Keliling", "checkpoints": []map[string]any{{"name": "Gerbang", "qr_code": "PHONE-GATE", "order_index": 0}},
	}), 201, "route").str("id")
	if rs := p.expect(p.phone("GET", "/api/v1/device/routes", cookie, "", nil), 200, "routes").list(); len(rs) != 1 {
		t.Fatalf("routes = %v", rs)
	}
	sess := p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route}), 201, "start patrol")
	if sess.str("guard_id") != p.guard {
		t.Fatalf("session = %s", sess.raw)
	}
	// X-Guard-ID cannot switch the acting guard.
	h := map[string]string{"Cookie": "__Host-garda_phone=" + cookie, "X-Garda-Client": "phone", middleware.GuardTokenHeader: tok}
	scan := p.expect(p.doH("POST", "/api/v1/patrol/sessions/"+sess.str("id")+"/scans", "", other, map[string]any{"qr_code": "PHONE-GATE", "method": "qr"}, h), 201, "scan")
	if scan.str("guard_id") != p.guard {
		t.Fatalf("scan = %s", scan.raw)
	}
	p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sess.str("id")+"/end", cookie, tok, nil), 200, "end patrol")
	if p.count(`SELECT count(*) FROM checkpoint_scans WHERE guard_id = $1 AND device_id IS NULL`, p.guard) != 1 {
		t.Fatal("the phone's scan is not stored for its guard")
	}

	// SOS works, also from the PIN screen without the guard token.
	p.expect(p.phone("POST", "/api/v1/sos", cookie, "", map[string]any{"gps_lat": -6.2, "gps_lng": 106.8}), 201, "SOS")

	// Nothing else: no clock-in, no hours, no incidents, no web routes.
	for _, r := range [][2]string{
		{"POST", "/attendance/clock-in"}, {"POST", "/attendance/clock-out"}, {"GET", "/device/shifts"},
		{"GET", "/device/status"}, {"POST", "/incidents"},
	} {
		p.wantCode(p.phone(r[0], "/api/v1"+r[1], cookie, tok, map[string]any{}), 403, "phone_not_allowed", r[0]+" "+r[1])
	}
	for _, r := range [][2]string{{"GET", "/sites"}, {"GET", "/guards"}, {"GET", "/attendance/daily"}, {"GET", "/reports/attendance/timesheet"}} {
		p.expect(p.phone(r[0], "/api/v1"+r[1], cookie, tok, nil), 403, r[0]+" "+r[1])
	}
}

// One active phone per guard (OneActivePhonePerGuard): pairing phone B
// revokes phone A, which is rejected from then on.
func TestGuardPhoneAutoReplace(t *testing.T) {
	p := newPhoneEnv(t)
	a := p.pair(installA)
	p.expect(p.phone("GET", "/api/v1/device/routes", a, "", nil), 200, "phone A before B")
	b := p.pair(installB)

	r := p.phone("GET", "/api/v1/device/routes", a, "", nil)
	if r.status != 401 || r.str("code") != "phone_revoked" || r.str("reason") != "replaced" {
		t.Fatalf("phone A after B paired: %d %s", r.status, r.raw)
	}
	p.expect(p.phone("GET", "/api/v1/device/routes", b, "", nil), 200, "phone B")
	if p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1 AND revoked_at IS NULL`, p.guard) != 1 ||
		p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1 AND revoked_reason = 'replaced'`, p.guard) != 1 {
		t.Fatal("not exactly one active phone and one replaced")
	}
	if _, err := p.pool.Exec(t.Context(), `UPDATE guard_phones SET revoked_at = NULL, revoked_reason = NULL WHERE guard_id = $1`, p.guard); err == nil {
		t.Fatal("the schema allows two active phones for one guard")
	}
}

// A lost answer is collected again with the same install; the previous
// secret stops working (RevokedStaysRevoked for the old generation). After
// the collection window the code is spent (replay).
func TestGuardPhoneCollectAgainAndReplay(t *testing.T) {
	p := newPhoneEnv(t)
	id, code := p.issueGuard()
	p.expect(p.redeemPhone(code, installA), 202, "scan")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 200, "Setujui")
	first, _ := p.collect(code, installA)
	second, _ := p.collect(code, installA)
	if first == second {
		t.Fatal("collecting again returned the same secret")
	}
	p.expect(p.phone("GET", "/api/v1/device/routes", first, "", nil), 401, "previous secret")
	p.expect(p.phone("GET", "/api/v1/device/routes", second, "", nil), 200, "new secret")
	if p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1`, p.guard) != 1 {
		t.Fatal("collecting again made a second phone")
	}
	p.advance(10*time.Minute + time.Second)
	p.wantCode(p.redeemPhone(code, installA), 409, "pair_code_used", "collect after the window")

	// A session idle for 30 days expires.
	p.advance(30*24*time.Hour + time.Minute)
	p.expect(p.phone("GET", "/api/v1/device/routes", second, "", nil), 401, "idle 30 days")
}

// NeverScannedLate, NeverApprovedLate, DeadStaysDead for guard QRs; the
// wrong guard is refused at issue and the guard must work at the site.
func TestGuardPhoneTokenWindowsAndScope(t *testing.T) {
	p := newPhoneEnv(t)
	{ // scan window
		_, code := p.issueGuard()
		p.advance(10 * time.Minute)
		p.wantCode(p.redeemPhone(code, installA), 410, "pair_code_expired", "scan at expiry")
	}
	{ // approval window
		id, code := p.issueGuard()
		p.expect(p.redeemPhone(code, installA), 202, "scan")
		p.advance(5 * time.Minute)
		p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 410, "pair_approval_expired", "late Setujui")
		p.wantCode(p.redeemPhone(code, installA), 410, "pair_approval_expired", "poll after the approval window")
	}
	{ // Tolak
		id, code := p.issueGuard()
		p.expect(p.redeemPhone(code, installA), 202, "scan")
		p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/deny", p.admin, "", nil), 200, "Tolak")
		p.wantCode(p.redeemPhone(code, installA), 403, "pair_denied", "poll after Tolak")
	}
	if n := p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1`, p.guard); n != 0 {
		t.Fatalf("%d phones from dead tokens", n)
	}

	// Wrong guard: one who does not work at the site, or of another realm.
	issue := func(token, site, guard string) resp {
		return p.do("POST", "/api/v1/pair-tokens", token, "", map[string]any{"scope": "guard", "site_id": site, "guard_id": guard})
	}
	otherSite := p.expect(p.do("POST", "/api/v1/sites", p.admin, "", map[string]any{"name": "Pos lain"}), 201, "site").str("id")
	elsewhere := p.expect(p.do("POST", "/api/v1/guards", p.admin, "", map[string]any{"name": "Elsewhere", "site_id": otherSite}), 201, "guard").str("id")
	p.wantCode(issue(p.admin, p.site, elsewhere), 404, "not_found", "guard of another site")
	p.wantCode(issue(p.admin, p.site, "not-a-uuid"), 404, "not_found", "malformed guard id")
	p.wantCode(issue(p.admin, p.site, ""), 400, "guard_id_required", "no guard id")
	p.expect(issue(p.web(realm1, "phone-r1", "admin"), p.site, p.guard), 404, "admin of another realm")
	p.expect(issue(p.web(realm4, "phone-hr", "hr"), p.site, p.guard), 403, "hr")
	p.expect(issue(p.web(realm4, "phone-sup", "supervisor"), p.site, p.guard), 201, "supervisor")

	// A phone cannot redeem a site (tablet) QR, and the code stays usable.
	_, siteCode := p.issue()
	p.wantCode(p.redeemPhone(siteCode, installA), 409, "pair_wrong_device", "phone scans a tablet QR")
	p.expect(p.redeem(siteCode, installA), 202, "the tablet still scans it")
}

// D-196 + D-170: deactivating a guard revokes their phone in the same
// transaction (guard_deactivated); the phone is rejected at its next request.
func TestGuardDeactivationRevokesPhone(t *testing.T) {
	p := newPhoneEnv(t)
	cookie := p.pair(installA)
	p.expect(p.do("PUT", "/api/v1/guards/"+p.guard, p.admin, "", map[string]any{"name": "Budi " + t.Name(), "site_id": p.site, "status": "inactive"}), 200, "deactivate")
	r := p.phone("GET", "/api/v1/device/routes", cookie, "", nil)
	if r.status != 401 || r.str("code") != "phone_revoked" || r.str("reason") != "guard_deactivated" {
		t.Fatalf("phone of a deactivated guard: %d %s", r.status, r.raw)
	}
	if p.count(`SELECT count(*) FROM guard_phones WHERE guard_id = $1 AND revoked_reason = 'guard_deactivated' AND revoked_at IS NOT NULL`, p.guard) != 1 {
		t.Fatal("the phone row is not revoked as guard_deactivated")
	}
}

// D-196: a supervisor lists a guard's phones and revokes one ("Lepas HP");
// the phone is rejected at its next request. Scope: other realms see 404,
// roles without pairing rights 403.
func TestSupervisorRevokesPhone(t *testing.T) {
	p := newPhoneEnv(t)
	cookie := p.pair(installA)
	sup := p.web(realm4, "phone-revoke-sup", "supervisor")
	list := p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", sup, "", nil), 200, "list phones").list()
	if len(list) != 1 {
		t.Fatalf("phones = %v", list)
	}
	ph := list[0].(map[string]any)
	if ph["label"] != phoneLabel || ph["revoked_at"] != nil || ph["site_id"] != p.site {
		t.Fatalf("phone = %v", ph)
	}
	id := ph["id"].(string)
	p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", p.web(realm1, "phone-r1-admin", "admin"), "", nil), 404, "list by another realm")
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, p.web(realm1, "phone-r1-admin", "admin"), "", nil), 404, "revoke by another realm")
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, p.web(realm4, "phone-revoke-hr", "hr"), "", nil), 403, "revoke by hr")
	p.expect(p.phone("GET", "/api/v1/device/routes", cookie, "", nil), 200, "phone before the revoke")

	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, sup, "", nil), 204, "Lepas HP")
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, sup, "", nil), 204, "revoking again is a no-op")
	if n := p.count(`SELECT count(*) FROM audit_log WHERE action = 'pair_revoke' AND resource_id = $1`, id); n != 2 {
		t.Fatalf("pair_revoke audit rows = %d", n) // D-202
	}
	r := p.phone("GET", "/api/v1/device/routes", cookie, "", nil)
	if r.status != 401 || r.str("code") != "phone_revoked" || r.str("reason") != "supervisor" {
		t.Fatalf("revoked phone: %d %s", r.status, r.raw)
	}
	after := p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", sup, "", nil), 200, "list after").list()
	if a := after[0].(map[string]any); a["revoked_reason"] != "supervisor" || a["revoked_at"] == nil {
		t.Fatalf("phone after revoke = %v", a)
	}
}

// D-196 "Revoked mid-shift": a revoked phone still delivers what it recorded
// before the revocation (within D-006's window), flagged
// device_revoked_later; anything later, and every other route, gets 401
// phone_revoked. SOS is always accepted.
func TestRevokedPhoneGrace(t *testing.T) {
	p := newPhoneEnv(t)
	cookie := p.pair(installA)
	tok := p.unlock(cookie)
	route := p.expect(p.do("POST", "/api/v1/patrol/routes", p.admin, "", map[string]any{
		"site_id": p.site, "name": "Keliling", "checkpoints": []map[string]any{
			{"name": "Gerbang", "qr_code": "GRACE-GATE", "order_index": 0}, {"name": "Gudang", "qr_code": "GRACE-WH", "order_index": 1}},
	}), 201, "route").str("id")
	id := p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", p.admin, "", nil), 200, "phones").list()[0].(map[string]any)["id"].(string)
	now := *p.clock
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, p.admin, "", nil), 204, "revoke")

	has := func(r resp, flag string) bool {
		fl, _ := r.obj()["flags"].([]any)
		for _, f := range fl {
			if f == flag {
				return true
			}
		}
		return false
	}
	sess := p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route, "started_at": rfc(now.Add(-20 * time.Minute))}), 201, "queued start")
	if !has(sess, "device_revoked_later") {
		t.Fatalf("queued start not flagged: %s", sess.raw)
	}
	scan := p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sess.str("id")+"/scans", cookie, tok,
		map[string]any{"qr_code": "GRACE-GATE", "method": "qr", "scanned_at": rfc(now.Add(-10 * time.Minute))}), 201, "queued scan")
	if !has(scan, "device_revoked_later") {
		t.Fatalf("queued scan not flagged: %s", scan.raw)
	}
	for name, at := range map[string]any{"scan after the revoke": rfc(now.Add(time.Second)), "scan without a time": nil} {
		body := map[string]any{"qr_code": "GRACE-WH", "method": "qr"}
		if at != nil {
			body["scanned_at"] = at
		}
		p.wantCode(p.phone("POST", "/api/v1/patrol/sessions/"+sess.str("id")+"/scans", cookie, tok, body), 401, "phone_revoked", name)
	}
	p.wantCode(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route}), 401, "phone_revoked", "new patrol after the revoke")
	p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sess.str("id")+"/end", cookie, tok, map[string]any{"ended_at": rfc(now.Add(-time.Minute))}), 200, "queued end")
	p.wantCode(p.phone("GET", "/api/v1/device/routes", cookie, tok, nil), 401, "phone_revoked", "routes after the revoke")
	p.wantCode(p.phone("POST", "/api/v1/device/guard-sessions", cookie, "", map[string]any{"guard_id": p.guard, "pin": "4826"}), 401, "phone_revoked", "PIN after the revoke")
	if sos := p.expect(p.phone("POST", "/api/v1/sos", cookie, "", map[string]any{}), 201, "SOS after the revoke"); !has(sos, "device_revoked_later") {
		t.Fatalf("SOS from a revoked phone not flagged: %s", sos.raw)
	}
	if p.count(`SELECT count(*) FROM checkpoint_scans WHERE guard_id = $1`, p.guard) != 1 {
		t.Fatal("a scan after the revocation was stored")
	}
}
