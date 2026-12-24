package middleware

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/model"
)

// D-203: tablet and phone requests are admitted by one check on the
// FieldActor; the phone is let through only where the route says so.
func TestCheckActor(t *testing.T) {
	site := "s1"
	revokedAt := time.Unix(1_800_000_000, 0)
	tablet := func(status string, site *string) *FieldActor {
		return &FieldActor{Device: &model.Device{ID: "d1", Status: status, SiteID: site}}
	}
	phone := &FieldActor{Phone: &Phone{ID: "p1", GuardID: "g1", SiteID: site}}
	revoked := &FieldActor{Phone: &Phone{ID: "p1", GuardID: "g1", SiteID: site, RevokedAt: &revokedAt, RevokedReason: "supervisor"}}
	for _, tc := range []struct {
		name       string
		actor      *FieldActor
		phoneRoute bool
		status     int
		code       string
	}{
		{"no actor", nil, false, 403, "device_unregistered"},
		{"no actor, phone route", nil, true, 403, "device_unregistered"},
		{"active tablet", tablet("active", &site), false, 200, ""},
		{"active tablet, phone route", tablet("active", &site), true, 200, ""},
		{"revoked tablet", tablet("revoked", &site), false, 403, "device_revoked"},
		{"revoked tablet, phone route", tablet("revoked", &site), true, 403, "device_revoked"},
		{"tablet without a site", tablet("active", nil), true, 403, "device_active"},
		{"phone on a tablet route", phone, false, 403, "phone_not_allowed"},
		{"phone on a phone route", phone, true, 200, ""},
		// The revoked phone reaches only the grace routes (phoneAuth); there
		// the handler judges each record by its event time (phoneGrace).
		{"revoked phone on a phone route", revoked, true, 200, ""},
		{"revoked phone on a tablet route", revoked, false, 403, "phone_not_allowed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				if tc.actor != nil {
					SetFieldActor(c, tc.actor)
				}
				return c.Next()
			})
			app.Get("/", requireActor(tc.phoneRoute), func(c *fiber.Ctx) error { return c.SendStatus(200) })
			res, err := app.Test(httptest.NewRequest("GET", "/", nil))
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tc.status)
			}
			if tc.code != "" {
				var body struct{ Code string }
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body.Code != tc.code {
					t.Fatalf("code = %q (%v), want %q", body.Code, err, tc.code)
				}
			}
		})
	}
}

// What a handler asks the actor, for each kind of caller.
func TestFieldActorAnswers(t *testing.T) {
	site := "s1"
	revokedAt := time.Unix(1_800_000_000, 0)
	var none *FieldActor
	tablet := &FieldActor{Device: &model.Device{ID: "d1", Status: "active", SiteID: &site}}
	siteless := &FieldActor{Device: &model.Device{ID: "d2", Status: "active"}}
	phone := &FieldActor{Phone: &Phone{ID: "p1", GuardID: "g1", SiteID: site}}
	revoked := &FieldActor{Phone: &Phone{ID: "p1", GuardID: "g1", SiteID: site, RevokedAt: &revokedAt}}
	for _, tc := range []struct {
		name               string
		a                  *FieldActor
		id, site, guard    string
		isPhone, isRevoked bool
	}{
		{"no actor", none, "", "", "", false, false},
		{"tablet", tablet, "d1", "s1", "", false, false},
		{"tablet without a site", siteless, "", "", "", false, false},
		{"phone", phone, "p1", "s1", "g1", true, false},
		{"revoked phone", revoked, "p1", "s1", "g1", true, true},
	} {
		id, s := tc.a.Source()
		if id != tc.id || s != tc.site || tc.a.OwnGuard() != tc.guard || tc.a.IsPhone() != tc.isPhone || (tc.a.RevokedPhone() != nil) != tc.isRevoked {
			t.Errorf("%s: source (%q, %q) guard %q phone %v revoked %v", tc.name, id, s, tc.a.OwnGuard(), tc.a.IsPhone(), tc.a.RevokedPhone() != nil)
		}
	}
}
