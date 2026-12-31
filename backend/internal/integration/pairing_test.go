//go:build integration

package integration

import (
	"context"
	"crypto/sha256"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/kcadmin/kcfake"
	"github.com/securepatrol/backend/internal/service"
)

// TAQ-157 (D-194, D-195): one site QR pairs one tablet, and only after the
// issuer's Setujui. Each test names the PairToken.tla rule it covers.

const (
	installA = "0123456789abcdef0123456789abcdef" // the tablet the issuer handed the QR to
	installB = "fedcba9876543210fedcba9876543210" // a WhatsApp copy of the QR
)

type pairEnv struct {
	*env
	kc    *kcfake.Server
	admin string // the issuer
	site  string
	clock *time.Time
}

func newPairEnv(t *testing.T, opts ...func(*config.Config)) *pairEnv {
	t.Helper()
	kc := kcfake.New("securepatrol-admin-api", map[string]string{realm4: "kc-secret"})
	t.Cleanup(kc.Close)
	e := newEnv(t, func(c *config.Config) {
		c.KeycloakAdmin = config.KeycloakAdmin{InternalURL: kc.URL, ClientID: "securepatrol-admin-api",
			Secrets: map[string]string{realm4: "kc-secret"}, Timeout: 5 * time.Second}
		c.KeycloakPublicURL = "https://sp.test/auth"
		c.KeycloakTabletClient = "securepatrol-tablet"
		c.AppPublicURL = "https://sp.test"
		for _, o := range opts {
			o(c)
		}
	})
	now := time.Now().UTC()
	orig := service.Now
	service.Now = func() time.Time { return now }
	t.Cleanup(func() { service.Now = orig })
	admin := e.web(realm4, "pair-admin-"+t.Name(), "admin")
	site := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "Pos " + t.Name()}), 201, "site").str("id")
	return &pairEnv{env: e, kc: kc, admin: admin, site: site, clock: &now}
}

func (p *pairEnv) advance(d time.Duration) { *p.clock = p.clock.Add(d) }

func (p *pairEnv) issue() (id, code string) {
	p.t.Helper()
	r := p.expect(p.do("POST", "/api/v1/pair-tokens", p.admin, "", map[string]any{"scope": "site", "site_id": p.site}), 201, "issue").obj()
	return r["id"].(string), r["code"].(string)
}

func (p *pairEnv) redeem(code, install string) resp {
	p.t.Helper()
	return p.do("POST", "/api/v1/pair/redeem", "", "", map[string]any{
		"code": code, "install_id": install, "client": "tablet", "label": "Samsung SM-T220"})
}

func (p *pairEnv) wantCode(r resp, status int, code, what string) {
	p.t.Helper()
	if r.status != status || r.str("code") != code {
		p.t.Fatalf("%s: %d %s, want %d %s", what, r.status, r.raw, status, code)
	}
}

func (p *pairEnv) state(id string) string {
	p.t.Helper()
	return p.expect(p.do("GET", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 200, "status").str("state")
}

// The happy path, OneDeviceGetsTheCredential and NoCredentialWithoutApproval.
func TestPairTabletByQR(t *testing.T) {
	p := newPairEnv(t)
	r := p.expect(p.do("POST", "/api/v1/pair-tokens", p.admin, "", map[string]any{"scope": "site", "site_id": p.site}), 201, "issue").obj()
	id, code := r["id"].(string), r["code"].(string)
	if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$`).MatchString(code) {
		t.Fatalf("code = %q", code)
	}
	if r["url"] != "https://sp.test/pair/"+code {
		t.Fatalf("url = %v", r["url"])
	}
	if exp, _ := time.Parse(time.RFC3339, r["expires_at"].(string)); exp.Sub(*p.clock).Round(time.Second) != 10*time.Minute {
		t.Fatalf("expires_at = %v, now %v", r["expires_at"], *p.clock)
	}
	sum := sha256.Sum256([]byte(strings.ReplaceAll(code, "-", "")))
	if n := p.count(`SELECT count(*) FROM pair_tokens WHERE id = $1 AND code_hash = $2`, id, sum[:]); n != 1 {
		t.Fatal("the server does not store sha256(code)")
	}
	if p.state(id) != "open" {
		t.Fatal("a new token is not open")
	}

	// The first scan binds the token; the tablet waits for Setujui.
	if w := p.expect(p.redeem(strings.ToLower(code), installA), 202, "scan"); w.str("state") != "awaiting_approval" {
		t.Fatalf("scan = %s", w.raw)
	}
	if n := p.count(`SELECT count(*) FROM audit_log WHERE action = 'pair_redeem' AND resource_id = $1`, id); n != 1 {
		t.Fatalf("pair_redeem audit rows = %d", n)
	}
	st := p.expect(p.do("GET", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 200, "status").obj()
	if st["state"] != "scanned" || st["device_label"] != "Samsung SM-T220" {
		t.Fatalf("status = %v", st)
	}
	p.expect(p.redeem(code, installA), 202, "poll before Setujui")
	// NoCredentialWithoutApproval: no account, no device before Setujui.
	if n := p.count(`SELECT count(*) FROM devices WHERE site_id = $1`, p.site); n != 0 || p.kc.ByAttribute(realm4, "pair_token_id", id) != nil {
		t.Fatal("a credential exists before Setujui")
	}

	// OneDeviceGetsTheCredential: the WhatsApp copy loses, before and after Setujui.
	p.wantCode(p.redeem(code, installB), 409, "pair_code_used", "second device before Setujui")

	// Only the issuer decides, and another admin cannot even see the token.
	other := p.web(realm4, "pair-other-admin", "admin")
	p.expect(p.do("GET", "/api/v1/pair-tokens/"+id, other, "", nil), 404, "status by another admin")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", other, "", nil), 404, "approve by another admin")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/deny", other, "", nil), 404, "deny by another admin")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 200, "Setujui")
	p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 409, "pair_decided", "Setujui twice")
	p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/deny", p.admin, "", nil), 409, "pair_decided", "Tolak after Setujui")
	p.wantCode(p.redeem(code, installB), 409, "pair_code_used", "second device after Setujui")

	// The bound tablet collects its credential.
	en := p.expect(p.redeem(code, installA), 200, "collect").obj()
	refresh, _ := en["refresh_token"].(string)
	device, _ := en["device_id"].(string)
	if en["kind"] != "tablet" || en["realm"] != realm4 || en["client_id"] != "securepatrol-tablet" || refresh == "" || device == "" ||
		en["token_endpoint"] != "https://sp.test/auth/realms/"+realm4+"/protocol/openid-connect/token" ||
		en["site"].(map[string]any)["id"] != p.site {
		t.Fatalf("enrollment = %s", en)
	}
	u := p.kc.ByAttribute(realm4, "pair_token_id", id)
	if u == nil || !u.Enabled || !slices.Equal(u.Roles, []string{"device"}) || !strings.HasPrefix(u.Username, "device-") ||
		!strings.HasSuffix(u.Email, "@device.invalid") {
		t.Fatalf("keycloak user = %+v", u)
	}
	if n := p.count(`SELECT count(*) FROM devices WHERE id = $1 AND site_id = $2 AND status = 'active' AND keycloak_user_id = $3
		AND keycloak_realm = $4`, device, p.site, u.ID, realm4); n != 1 {
		t.Fatal("no active device row for the site")
	}
	if p.count(`SELECT count(*) FROM pair_tokens WHERE id = $1 AND device_id = $2`, id, device) != 1 {
		t.Fatal("pair_tokens.device_id not set")
	}
	if st := p.expect(p.do("GET", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 200, "status").obj(); st["state"] != "approved" ||
		st["device"].(map[string]any)["id"] != device {
		t.Fatalf("status after collection = %v", st)
	}
	// Neither the code nor the credential reaches the audit log.
	if n := p.count(`SELECT count(*) FROM audit_log WHERE position($1 in coalesce(after_state::text, '') || coalesce(summary::text, '')) > 0
		OR position($2 in coalesce(after_state::text, '') || coalesce(summary::text, '')) > 0`, code, refresh); n != 0 {
		t.Fatalf("%d audit rows hold the code or the refresh token", n)
	}

	// The paired tablet acts for its site only (device role, devices.site_id).
	tablet := p.token(realm4, u.ID, "securepatrol-tablet", "device")
	if me := p.expect(p.do("GET", "/api/v1/device/me", tablet, "", nil), 200, "device/me").obj(); me["site"].(map[string]any)["id"] != p.site {
		t.Fatalf("device/me = %v", me)
	}

	// A lost answer is collected again: same device, a new credential, the old sessions logged out.
	again := p.expect(p.redeem(code, installA), 200, "collect again").obj()
	if again["device_id"] != device || again["refresh_token"] == refresh || p.kc.Get(realm4, u.ID).LoggedOut == 0 {
		t.Fatalf("second collection = %v (logged out %d)", again, p.kc.Get(realm4, u.ID).LoggedOut)
	}
	if p.count(`SELECT count(*) FROM devices WHERE site_id = $1`, p.site) != 1 {
		t.Fatal("a second collection made a second device")
	}
	// Replay after the collection window: the code is spent.
	p.advance(10*time.Minute + time.Second)
	p.wantCode(p.redeem(code, installA), 409, "pair_code_used", "collect after the window")

	// RevokedStaysRevoked: Cabut disables the Keycloak user.
	p.expect(p.do("PUT", "/api/v1/devices/"+device, p.admin, "", map[string]any{"status": "revoked", "site_id": p.site}), 200, "Cabut")
	if p.kc.Get(realm4, u.ID).Enabled {
		t.Fatal("revoking the tablet left its Keycloak user enabled")
	}
	p.expect(p.do("GET", "/api/v1/device/roster", tablet, "", nil), 403, "revoked tablet")
}

// pair issues a site QR, scans it from install, approves it and collects the
// tablet's credential; it returns the token and the device.
func (p *pairEnv) pair(install string) (token, device string) {
	p.t.Helper()
	token, code := p.issue()
	p.expect(p.redeem(code, install), 202, "scan")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+token+"/approve", p.admin, "", nil), 200, "Setujui")
	return token, p.expect(p.redeem(code, install), 200, "collect").str("device_id")
}

// RevokedStaysRevoked (D-202): a revoked tablet is never re-activated; the
// same tablet pairs again by QR and comes back as a new device.
func TestRevokedTabletPairsAgainByQR(t *testing.T) {
	p := newPairEnv(t)
	_, old := p.pair(installA)
	p.expect(p.do("PUT", "/api/v1/devices/"+old, p.admin, "", map[string]any{"status": "revoked", "site_id": p.site}), 200, "Cabut")
	p.wantCode(p.do("PUT", "/api/v1/devices/"+old, p.admin, "", map[string]any{"status": "active", "site_id": p.site}), 409,
		"device_revoked", "re-activate")
	if p.count(`SELECT count(*) FROM devices WHERE id = $1 AND status = 'revoked'`, old) != 1 {
		t.Fatal("the revoked tablet came back")
	}

	token, device := p.pair(installA)
	u := p.kc.ByAttribute(realm4, "pair_token_id", token)
	if device == old || u == nil || !u.Enabled ||
		p.count(`SELECT count(*) FROM devices WHERE id = $1 AND site_id = $2 AND status = 'active'`, device, p.site) != 1 {
		t.Fatalf("re-pair: device %s (old %s), keycloak user %+v", device, old, u)
	}
	tablet := p.token(realm4, u.ID, "securepatrol-tablet", "device")
	p.expect(p.do("GET", "/api/v1/device/roster", tablet, "", nil), 200, "re-paired tablet")
}

// D-202: every pairing step has its own audit action.
func TestPairAuditActions(t *testing.T) {
	p := newPairEnv(t)
	action := func(name, resource string) {
		t.Helper()
		if n := p.count(`SELECT count(*) FROM audit_log WHERE action = $1 AND resource_id = $2`, name, resource); n != 1 {
			t.Errorf("%s audit rows for %s = %d", name, resource, n)
		}
	}
	token, device := p.pair(installA)
	action("pair_issue", token)
	action("pair_redeem", token)
	action("pair_approve", token)

	denied, code := p.issue()
	p.expect(p.redeem(code, installB), 202, "scan")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+denied+"/deny", p.admin, "", nil), 200, "Tolak")
	action("pair_reject", denied)

	p.expect(p.do("PUT", "/api/v1/devices/"+device, p.admin, "", map[string]any{"name": "Pos 1", "site_id": p.site, "status": "active"}), 200, "rename")
	if n := p.count(`SELECT count(*) FROM audit_log WHERE action = 'pair_revoke' AND resource_id = $1`, device); n != 0 {
		t.Fatalf("a rename is audited as pair_revoke (%d rows)", n)
	}
	p.expect(p.do("PUT", "/api/v1/devices/"+device, p.admin, "", map[string]any{"status": "revoked", "site_id": p.site}), 200, "Cabut")
	action("pair_revoke", device)
}

// NeverScannedLate, NeverApprovedLate, DeadStaysDead and TokenNeverReopens.
func TestPairTokenExpiresAndStaysDead(t *testing.T) {
	p := newPairEnv(t)

	{ // scan window
		id, code := p.issue()
		p.advance(10 * time.Minute)
		p.wantCode(p.redeem(code, installA), 410, "pair_code_expired", "scan at expiry")
		if p.state(id) != "expired" {
			t.Fatal("not expired")
		}
	}
	{ // approval window
		id, code := p.issue()
		p.expect(p.redeem(code, installA), 202, "scan")
		p.advance(5 * time.Minute)
		p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 410, "pair_approval_expired", "late Setujui")
		p.wantCode(p.redeem(code, installA), 410, "pair_approval_expired", "poll after the approval window")
		if p.state(id) != "approval_expired" {
			t.Fatal("approval did not expire")
		}
		p.wantCode(p.redeem(code, installB), 409, "pair_code_used", "a scanned code never reopens")
	}
	{ // Tolak
		id, code := p.issue()
		p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 409, "pair_not_scanned", "Setujui before a scan")
		p.expect(p.redeem(code, installA), 202, "scan")
		p.expect(p.do("POST", "/api/v1/pair-tokens/"+id+"/deny", p.admin, "", nil), 200, "Tolak")
		p.wantCode(p.redeem(code, installA), 403, "pair_denied", "poll after Tolak")
		p.wantCode(p.do("POST", "/api/v1/pair-tokens/"+id+"/approve", p.admin, "", nil), 409, "pair_decided", "Setujui after Tolak")
		p.wantCode(p.do("DELETE", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 409, "pair_code_used", "close after a scan")
		if p.state(id) != "denied" || p.kc.ByAttribute(realm4, "pair_token_id", id) != nil {
			t.Fatal("a denied token issued a credential")
		}
	}
	{ // closed by the issuer
		id, code := p.issue()
		p.expect(p.do("DELETE", "/api/v1/pair-tokens/"+id, p.admin, "", nil), 204, "close")
		p.wantCode(p.redeem(code, installA), 410, "pair_code_expired", "scan after close")
		if p.state(id) != "cancelled" {
			t.Fatal("not cancelled")
		}
	}
	if n := p.count(`SELECT count(*) FROM devices WHERE site_id = $1`, p.site); n != 0 {
		t.Fatalf("%d devices from dead tokens", n)
	}
}

// Wrong site, wrong role, bad input and guessing.
func TestPairTokenScopeAndInput(t *testing.T) {
	p := newPairEnv(t)
	issue := func(token, site string) resp {
		return p.do("POST", "/api/v1/pair-tokens", token, "", map[string]any{"scope": "site", "site_id": site})
	}
	p.expect(issue(p.web(realm1, "pair-r1", "admin"), p.site), 404, "admin of another realm")
	p.expect(issue(p.web(realm4, "pair-hr", "hr"), p.site), 403, "hr")
	p.expect(issue(p.web(realm4, "pair-client", "client-readonly"), p.site), 403, "client-readonly")
	p.expect(issue(p.token(realm4, "pair-tab", "securepatrol-tablet", "device"), p.site), 403, "a tablet")
	p.expect(issue(p.web(realm4, "pair-sup", "supervisor"), p.site), 201, "supervisor")
	p.wantCode(p.do("POST", "/api/v1/pair-tokens", p.admin, "", map[string]any{"scope": "user", "site_id": p.site}), 400, "invalid_scope", "unknown scope")
	p.wantCode(p.do("POST", "/api/v1/pair-tokens", p.admin, "", map[string]any{"scope": "guard", "site_id": p.site}), 400, "guard_id_required", "guard scope without a guard")

	_, code := p.issue()
	for name, body := range map[string]map[string]any{
		"short install id": {"code": code, "install_id": "abc", "client": "tablet", "label": "x"},
		"unknown client":   {"code": code, "install_id": installA, "client": "watch", "label": "x"},
		"long label":       {"code": code, "install_id": installA, "client": "tablet", "label": strings.Repeat("x", 61)},
		"control in label": {"code": code, "install_id": installA, "client": "tablet", "label": "a\nb"},
	} {
		p.wantCode(p.do("POST", "/api/v1/pair/redeem", "", "", body), 400, "invalid_body", name)
	}
	p.expect(p.redeem(code, installA), 202, "bad input did not use up the code")

	// 20 unknown codes from one address: 429, even for a good code.
	for i := 0; i < 20; i++ {
		p.wantCode(p.redeem("ZZZZZ-ZZZZ"+string("0123456789ABCDEFGHJK"[i]), installB), 404, "pair_code_invalid", "unknown code")
	}
	_, fresh := p.issue()
	p.expect(p.redeem(fresh, installB), 429, "after 20 unknown codes")
}

// tabletOn is a tablet as pairing leaves it (D-195): an active device at its
// site, or with no site once its site was deleted (site "").
func (e *env) tabletOn(realm, sub, name, site string) string {
	e.t.Helper()
	var siteID *string
	if site != "" {
		siteID = &site
	}
	var id string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO devices (keycloak_realm, keycloak_user_id, name, site_id, status, approved_at)
		VALUES ($1, $2, $3, $4, 'active', now()) RETURNING id::text`, realm, sub, name, siteID).Scan(&id); err != nil {
		e.t.Fatalf("tablet %s: %v", name, err)
	}
	return id
}

// D-195: pairing is the only way in. Registration, the pending status and
// tablet accounts with passwords are gone.
func TestPairingIsTheOnlyEnrollment(t *testing.T) {
	p := newPairEnv(t)
	tablet := p.token(realm4, "legacy-"+t.Name(), "securepatrol-tablet", "device")
	p.expect(p.do("POST", "/api/v1/device/register", tablet, "", map[string]any{"name": "Pos lama"}), 404, "POST /device/register")
	for _, r := range [][2]string{{"GET", "/device-accounts"}, {"POST", "/device-accounts"}, {"PUT", "/device-accounts/x"},
		{"POST", "/device-accounts/x/reset-password"}} {
		p.expect(p.do(r[0], "/api/v1"+r[1], p.admin, "", map[string]any{"name": "Pos", "enabled": false}), 404, r[0]+" "+r[1])
	}
	device := p.tabletOn(realm4, "paired-"+t.Name(), "Pos", p.site)
	p.expect(p.do("POST", "/api/v1/devices/"+device+"/reset", p.admin, "", nil), 404, "reset to pending")
	p.wantCode(p.do("PUT", "/api/v1/devices/"+device, p.admin, "", map[string]any{"status": "pending", "site_id": p.site}), 400,
		"invalid_status", "back to pending")
	if _, err := p.pool.Exec(context.Background(), `UPDATE devices SET status = 'pending' WHERE id = $1`, device); err == nil {
		t.Fatal("the schema still allows a pending device")
	}
	if p.count(`SELECT count(*) FROM devices WHERE id = $1 AND status = 'active'`, device) != 1 {
		t.Fatal("the tablet is no longer active")
	}
}

// D-195 (risks): the weekly job deletes device-* users that no devices row
// points at, once they are a day old; a paired tablet's user, one still being
// collected and people stay.
func TestOrphanTabletUsersAreDeleted(t *testing.T) {
	p := newPairEnv(t)
	old := p.clock.Add(-48 * time.Hour).UnixMilli()
	user := func(name string, created int64, roles ...string) *kcfake.User {
		return p.kc.AddUser(realm4, kcfake.User{Username: name, Enabled: true, Roles: roles, Created: created})
	}
	orphan := user("device-pos-orphan-ab12", old, "device")
	paired := user("device-pos-paired-cd34", old, "device")
	p.tabletOn(realm4, paired.ID, "Pos paired", p.site)
	fresh := user("device-pos-fresh-ef56", p.clock.UnixMilli(), "device")
	person := user("devi", old, "hr")
	if err := p.sched.DeleteOrphanDeviceUsers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.kc.Get(realm4, orphan.ID) != nil {
		t.Error("the orphan tablet user is still there")
	}
	for _, u := range []*kcfake.User{paired, fresh, person} {
		if p.kc.Get(realm4, u.ID) == nil {
			t.Errorf("%s was deleted", u.Username)
		}
	}
}
