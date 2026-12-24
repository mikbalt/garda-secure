package middleware

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/securepatrol/backend/internal/fieldauth"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
)

// GuardHeader carries the ID of the guard operating a shared tablet. The API
// checks that the guard is active and works at the device's site.
const GuardHeader = "X-Guard-ID"

// GuardTokenHeader optionally carries the guard token from
// POST /device/guard-sessions (server-verified PIN, D-035). Without it the
// guard is unverified and new records are flagged guard_unverified.
const GuardTokenHeader = "X-Guard-Token" // #nosec G101 -- a header name, not a credential

// Denial is an authorization failure to render as JSON.
type Denial struct {
	Status int
	Msg    string
	Code   string
}

// Send writes the denial response.
func (d *Denial) Send(c *fiber.Ctx) error {
	body := fiber.Map{"error": d.Msg}
	if d.Code != "" {
		body["code"] = d.Code
	}
	return c.Status(d.Status).JSON(body)
}

// FieldActor is the calling tablet or guard phone (D-196, D-203): exactly one
// of Device and Phone is set. LoadDevice sets it for a registered tablet in any
// status, the phone cookie check for a paired guard phone. Field routes and
// handlers ask it, not the kind of client, what the caller may do.
type FieldActor struct {
	Device *model.Device
	Phone  *Phone
}

// Phone is a paired guard phone (D-196). RevokedAt is set only on the routes
// that still take records made before the revocation (handler.phoneGrace).
type Phone struct {
	ID, Realm, GuardID, SiteID string
	RevokedAt                  *time.Time
	RevokedReason              string
}

// GetFieldActor returns the calling tablet or guard phone, or nil for anyone
// else (web users, an unregistered tablet).
func GetFieldActor(c *fiber.Ctx) *FieldActor {
	a, _ := c.Locals("field_actor").(*FieldActor)
	return a
}

// SetFieldActor marks the request as coming from a tablet or guard phone.
func SetFieldActor(c *fiber.Ctx, a *FieldActor) { c.Locals("field_actor", a) }

// GetDevice returns the calling tablet, or nil.
func GetDevice(c *fiber.Ctx) *model.Device {
	if a := GetFieldActor(c); a != nil {
		return a.Device
	}
	return nil
}

// Source is the tablet's or phone's ID and its site; "" for no actor or a
// tablet without a site.
func (a *FieldActor) Source() (id, siteID string) {
	switch {
	case a == nil:
	case a.Phone != nil:
		return a.Phone.ID, a.Phone.SiteID
	case a.Device.SiteID != nil:
		return a.Device.ID, *a.Device.SiteID
	}
	return "", ""
}

// IsPhone reports whether the caller is a guard phone.
func (a *FieldActor) IsPhone() bool { return a != nil && a.Phone != nil }

// OwnGuard is the only guard the caller may act for: a phone's own guard, ""
// for a tablet (any guard of its site) or no actor.
func (a *FieldActor) OwnGuard() string {
	if a.IsPhone() {
		return a.Phone.GuardID
	}
	return ""
}

// RevokedPhone is the calling phone when it was revoked and let through for
// a grace route; nil for a tablet, an active phone or no actor.
func (a *FieldActor) RevokedPhone() *Phone {
	if a.IsPhone() && a.Phone.RevokedAt != nil {
		return a.Phone
	}
	return nil
}

// GetGuard returns the acting guard set by RequireGuard, or nil.
func GetGuard(c *fiber.Ctx) *model.Guard {
	g, _ := c.Locals("guard").(*model.Guard)
	return g
}

// GetGuardAuth returns what the request proved about the acting guard (nil =
// no valid guard token: unverified).
func GetGuardAuth(c *fiber.Ctx) *fieldauth.GuardAuth {
	a, _ := c.Locals("guard_auth").(*fieldauth.GuardAuth)
	return a
}

// LoadDevice resolves the device record for principals with the device role.
// Unregistered devices pass through with no device set so they can register.
func LoadDevice(pool *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		p := GetPrincipal(c)
		if p == nil || !p.HasRole(RoleDevice) {
			return c.Next()
		}
		d, err := repository.GetDeviceByIdentity(c.Context(), pool, p.Realm, p.Subject)
		switch {
		case errors.Is(err, repository.ErrNotFound):
			return c.Next()
		case err != nil:
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "device lookup failed"})
		}
		SetFieldActor(c, &FieldActor{Device: d})
		if d.Status == "active" && touchDue(d.ID, time.Now()) {
			id := d.ID
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := repository.TouchDevice(ctx, pool, id); err != nil {
					log.Warn().Err(err).Str("device_id", id).Msg("touch device failed")
				}
			}()
		}
		return c.Next()
	}
}

// touchInterval throttles last-seen updates per device and process, so a
// busy tablet causes at most one background write a minute (audit BE-R6).
const touchInterval = time.Minute

var lastTouch sync.Map // device ID → time.Time of the last touch

// touchDue reports whether the device's last-seen time should be written now
// and, if so, records the attempt.
func touchDue(deviceID string, now time.Time) bool {
	if v, ok := lastTouch.Load(deviceID); ok && now.Sub(v.(time.Time)) < touchInterval {
		return false
	}
	lastTouch.Store(deviceID, now)
	return true
}

// CheckActiveDevice verifies the caller is an approved tablet with a site.
// A guard phone is refused: routes open to it say so explicitly (D-196).
func CheckActiveDevice(c *fiber.Ctx) *Denial { return checkActor(c, false) }

// checkActor admits an approved tablet with a site, and a paired guard phone
// when phone is set; anyone else gets the denial for what they are.
func checkActor(c *fiber.Ctx, phone bool) *Denial {
	a := GetFieldActor(c)
	switch {
	case a == nil:
		return &Denial{fiber.StatusForbidden, "device not registered", "device_unregistered"}
	case a.Phone != nil:
		if !phone {
			return &Denial{fiber.StatusForbidden, "not available on a guard phone", "phone_not_allowed"}
		}
	case a.Device.Status != "active" || a.Device.SiteID == nil:
		return &Denial{fiber.StatusForbidden, "device is not active", "device_" + a.Device.Status}
	}
	return nil
}

// ResolveGuard checks the caller is an active tablet, loads the guard in
// X-Guard-ID, checks they may act on this device and stores them in the request locals, then evaluates an
// X-Guard-Token: none → unverified; signed by us for this guard, device and
// site → GuardAuth (verified per record by event time); anything else →
// 403 guard_token_invalid, unless lenient (SOS), where it counts as
// unverified.
func ResolveGuard(c *fiber.Ctx, pool *pgxpool.Pool, tokens *fieldauth.GuardTokens, lenient bool) *Denial {
	return resolveGuard(c, pool, tokens, guardRule{lenient: lenient})
}

// guardRule is what a route lets through besides an active guard who works at
// the device's site.
type guardRule struct {
	lenient bool // a bad guard token counts as unverified instead of refusing
	former  bool // also a guard who used to work at the site
	// deactivated also admits a deactivated guard; the route's handler must
	// check they are on a shift at the site (handler.onDuty, TAQ-66).
	deactivated bool
	phone       bool // also a paired guard phone, acting for its own guard (D-196)
}

func resolveGuard(c *fiber.Ctx, pool *pgxpool.Pool, tokens *fieldauth.GuardTokens, rule guardRule) *Denial {
	if d := checkActor(c, rule.phone); d != nil {
		return d
	}
	a := GetFieldActor(c)
	src, site := a.Source()
	guardID := c.Get(GuardHeader)
	if own := a.OwnGuard(); own != "" {
		guardID = own // a phone acts for its own guard only, whatever the header says
	}
	if guardID == "" {
		return &Denial{fiber.StatusBadRequest, GuardHeader + " header is required", "guard_required"}
	}
	g, err := repository.GetGuard(c.Context(), pool, guardID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) || repository.IsInvalidInput(err) {
			return &Denial{fiber.StatusForbidden, "unknown guard", "guard_unknown"}
		}
		return &Denial{fiber.StatusInternalServerError, "guard lookup failed", ""}
	}
	allowed := site != "" && (g.Status == "active" || rule.deactivated)
	if allowed && !g.WorksAt(site) {
		allowed = false
		if rule.former {
			if allowed, err = repository.WorkedAt(c.Context(), pool, g.ID, site); err != nil {
				return &Denial{fiber.StatusInternalServerError, "guard lookup failed", ""}
			}
		}
	}
	if !allowed {
		return &Denial{fiber.StatusForbidden, "guard is not allowed on this device", "guard_not_allowed"}
	}
	c.Locals("guard", g)
	tok := c.Get(GuardTokenHeader)
	if tok == "" || tokens == nil {
		return nil
	}
	claims, err := tokens.Parse(tok)
	if err != nil || claims.GuardID != g.ID || claims.DeviceID != src || claims.SiteID != site {
		if rule.lenient {
			return nil
		}
		return &Denial{fiber.StatusForbidden, "guard token is not valid for this guard and device; resend without it", "guard_token_invalid"}
	}
	c.Locals("guard_auth", tokens.Auth(claims, time.Now()))
	return nil
}

// RequireActiveDevice allows only approved devices that are assigned a site.
func RequireActiveDevice() fiber.Handler { return requireActor(false) }

// RequireDeviceOrPhone is RequireActiveDevice that also admits a paired
// guard phone (D-196).
func RequireDeviceOrPhone() fiber.Handler { return requireActor(true) }

func requireActor(phone bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if d := checkActor(c, phone); d != nil {
			return d.Send(c)
		}
		return c.Next()
	}
}

// RequireGuard requires an active device acting for a valid guard; an
// invalid guard token is rejected (403 guard_token_invalid).
func RequireGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{})
}

// RequirePatrolGuard is RequireGuard that also admits a paired guard phone:
// the patrol routes (D-196).
func RequirePatrolGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{phone: true})
}

// RequireMediaGuard is RequireDutyGuard for photo uploads that also admits a
// paired guard phone; the handler limits a phone to checkpoint photos (D-196).
func RequireMediaGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{former: true, phone: true})
}

// RequireDutyGuard is RequireGuard for clock-in and its selfie: a guard
// removed from this site may still send what the tablet queued.
func RequireDutyGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{former: true})
}

// RequireClockOutGuard is RequireDutyGuard for clock-out: a deactivated guard
// can still end the shift they are on. It lets a deactivated guard through; the
// handler checks the shift at the clock-out time.
func RequireClockOutGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{former: true, deactivated: true})
}

// RequireSOSGuard is RequireDutyGuard for SOS: an SOS is never refused for a
// guard on a shift, also a deactivated one, and an invalid guard token never
// rejects the request, the guard just counts as unverified. It lets a
// deactivated guard through; the handler checks the shift at the alert time.
// A paired guard phone may send SOS too (D-196).
func RequireSOSGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens) fiber.Handler {
	return requireGuard(pool, tokens, guardRule{lenient: true, former: true, deactivated: true, phone: true})
}

func requireGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens, rule guardRule) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if d := resolveGuard(c, pool, tokens, rule); d != nil {
			return d.Send(c)
		}
		return c.Next()
	}
}

// RequireRolesOrGuard admits web principals holding one of roles, or an
// active tablet acting for a valid guard.
func RequireRolesOrGuard(pool *pgxpool.Pool, tokens *fieldauth.GuardTokens, roles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		p := GetPrincipal(c)
		if p != nil && p.HasRole(RoleDevice) {
			if d := ResolveGuard(c, pool, tokens, false); d != nil {
				return d.Send(c)
			}
			return c.Next()
		}
		if p == nil || !p.HasRole(roles...) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
		}
		return c.Next()
	}
}
