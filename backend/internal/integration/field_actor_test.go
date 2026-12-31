//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/service"
)

// D-203: a tablet and a guard phone reach the same patrol route through one
// FieldActor. Each kind of caller in each state: active tablet, revoked
// tablet, active phone, revoked phone with a record inside and outside the
// grace (before revoked_at and within D-006's 7 days), and the audit action
// of every pairing step.
func TestFieldActorMatrix(t *testing.T) {
	p := newPhoneEnv(t)
	route := p.expect(p.do("POST", "/api/v1/patrol/routes", p.admin, "", map[string]any{
		"site_id": p.site, "name": "Keliling", "checkpoints": []map[string]any{{"name": "Gerbang", "qr_code": "FA-GATE", "order_index": 0}},
	}), 201, "route").str("id")
	start := func(r resp, what string) resp {
		t.Helper()
		s := p.expect(r, 201, what)
		if hasFlag(s, service.FlagDeviceRevokedLater) {
			t.Fatalf("%s flagged device_revoked_later: %s", what, s.raw)
		}
		return s
	}
	action := func(name, resource string) {
		t.Helper()
		if n := p.count(`SELECT count(*) FROM audit_log WHERE action = $1 AND resource_id = $2`, name, resource); n != 1 {
			t.Errorf("%s audit rows for %s = %d", name, resource, n)
		}
	}

	// Tablet, active then revoked.
	paired, device := p.pairEnv.pair(installB)
	tablet := p.token(realm4, p.kc.ByAttribute(realm4, "pair_token_id", paired).ID, "securepatrol-tablet", "device")
	s := start(p.do("POST", "/api/v1/patrol/sessions", tablet, p.guard, map[string]any{"route_id": route}), "active tablet")
	p.expect(p.do("POST", "/api/v1/patrol/sessions/"+s.str("id")+"/end", tablet, p.guard, nil), 200, "active tablet ends")
	p.expect(p.do("PUT", "/api/v1/devices/"+device, p.admin, "", map[string]any{"status": "revoked", "site_id": p.site}), 200, "Cabut")
	p.wantCode(p.do("POST", "/api/v1/patrol/sessions", tablet, p.guard, map[string]any{"route_id": route}), 403, "device_revoked", "revoked tablet")
	action("pair_revoke", device)

	// Phone, active: acts for its own guard, every pairing step audited.
	token, code := p.issueGuard()
	p.expect(p.redeemPhone(code, installA), 202, "phone scans")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+token+"/approve", p.admin, "", nil), 200, "Setujui")
	cookie, _ := p.collect(code, installA)
	action("pair_issue", token)
	action("pair_redeem", token)
	action("pair_approve", token)
	tok := p.unlock(cookie)
	s = start(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route}), "active phone")
	p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+s.str("id")+"/end", cookie, tok, nil), 200, "active phone ends")
	p.wantCode(p.phone("GET", "/api/v1/device/shifts", cookie, tok, nil), 403, "phone_not_allowed", "a tablet-only route")

	denied, code := p.issueGuard()
	p.expect(p.redeemPhone(code, "00112233445566778899aabbccddeeff"), 202, "second phone scans")
	p.expect(p.do("POST", "/api/v1/pair-tokens/"+denied+"/deny", p.admin, "", nil), 200, "Tolak")
	action("pair_reject", denied)

	// Phone, revoked: a record made before revoked_at passes flagged; one made
	// after it, or before it but outside the 7-day window, is refused.
	phone := p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", p.admin, "", nil), 200, "phones").list()[0].(map[string]any)["id"].(string)
	now := *p.clock
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+phone, p.admin, "", nil), 204, "Lepas HP")
	action("pair_revoke", phone)
	inside := p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route, "started_at": rfc(now.Add(-time.Hour))}), 201, "revoked phone, inside the grace")
	if !hasFlag(inside, service.FlagDeviceRevokedLater) {
		t.Fatalf("record inside the grace not flagged: %s", inside.raw)
	}
	p.wantCode(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route, "started_at": rfc(now.Add(time.Minute))}), 401, "phone_revoked", "revoked phone, after revoked_at")
	p.wantCode(p.phone("POST", "/api/v1/patrol/sessions", cookie, tok, map[string]any{"route_id": route, "started_at": rfc(now.Add(-8 * 24 * time.Hour))}), 400, "timestamp_out_of_range", "revoked phone, outside 7 days")
	p.wantCode(p.phone("GET", "/api/v1/device/routes", cookie, tok, nil), 401, "phone_revoked", "revoked phone, not a grace route")
}
