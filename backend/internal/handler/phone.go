package handler

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/pairing"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// A guard's own phone (D-196, D-200): after pairing it holds an opaque
// session secret in an HttpOnly cookie, and the API stores sha256(secret).

const (
	phoneCookie       = "__Host-garda_phone"
	phoneClientHeader = "X-Garda-Client" // required with the cookie: a cross-site form cannot set it (CSRF)
	phoneTouchEvery   = 24 * time.Hour   // the idle expiry moves forward at most once a day
)

// setPhoneCookie sends the session cookie (30 days, re-sent on use).
func setPhoneCookie(c *fiber.Ctx, secret string) {
	c.Cookie(&fiber.Cookie{
		Name: phoneCookie, Value: secret, Path: "/", MaxAge: int(pairing.PhoneIdle / time.Second),
		Secure: true, HTTPOnly: true, SameSite: fiber.CookieSameSiteStrictMode,
	})
}

// authenticate is the JWT check; a request without an Authorization header
// that carries the phone cookie is checked as a guard phone instead.
func (h *Handler) authenticate(v *middleware.Validator) fiber.Handler {
	jwt := middleware.JWT(v)
	return func(c *fiber.Ctx) error {
		if c.Get(fiber.HeaderAuthorization) != "" || c.Cookies(phoneCookie) == "" {
			return jwt(c)
		}
		return h.phoneAuth(c)
	}
}

// phoneAuth resolves the phone session and sets a principal with no roles,
// so every route behind RequireRoles refuses it; field routes admit it only
// where they say so. The guard is checked per route (resolveGuard).
func (h *Handler) phoneAuth(c *fiber.Ctx) error {
	unauthorized := func() error {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized", "code": "unauthorized"})
	}
	secret := c.Cookies(phoneCookie)
	if c.Get(phoneClientHeader) != "phone" || len(secret) != pairing.PhoneSecretLen ||
		strings.Trim(secret, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
		return unauthorized()
	}
	ctx := c.Context()
	s, err := pairing.PhoneBySecret(ctx, h.DB, secret)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return unauthorized()
	case err != nil:
		return renderError(c, h.Log, err)
	}
	now := service.Now()
	ph := &middleware.Phone{ID: s.ID, Realm: s.Realm, GuardID: s.GuardID, SiteID: s.SiteID}
	if s.RevokedAt != nil {
		// Records queued before the revocation still go through (phoneGrace).
		if c.Method() != fiber.MethodPost || !graceRoute.MatchString(c.Path()) {
			return sendPhoneRevoked(c, *s.RevokedReason)
		}
		ph.RevokedAt, ph.RevokedReason = s.RevokedAt, *s.RevokedReason
	} else if !now.Before(s.ExpiresAt) {
		return unauthorized()
	} else if s.LastSeenAt == nil || now.Sub(*s.LastSeenAt) >= phoneTouchEvery {
		if err := pairing.TouchPhone(ctx, h.DB, s.ID, now); err != nil {
			return renderError(c, h.Log, err)
		}
		setPhoneCookie(c, secret)
	}
	c.Locals("principal", &middleware.Principal{Subject: "phone:" + s.ID, Realm: s.Realm, Roles: []string{}})
	middleware.SetFieldActor(c, &middleware.FieldActor{Phone: ph})
	return c.Next()
}

// graceRoute: the record routes a revoked phone may still send queued
// records to (D-196, "Revoked mid-shift"). Every other request is refused.
// A photo upload is checked by the handler (phoneGracePhoto).
var graceRoute = regexp.MustCompile(`^/api/v1/(sos|media|patrol/sessions(/[^/]+/(scans|end))?)/?$`)

// phoneRevokedError is 401 phone_revoked with the reason the PWA shows
// ("dilepas oleh supervisor", "diganti oleh HP baru", ...).
type phoneRevokedError struct{ reason string }

func (e *phoneRevokedError) Error() string { return "phone revoked: " + e.reason }

func sendPhoneRevoked(c *fiber.Ctx, reason string) error {
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"error": "this phone was unpaired", "code": "phone_revoked", "reason": reason,
	})
}

// phoneGrace admits a record from a revoked phone only when its event time
// is before the revocation (the 7-day window is ClientTime's), flagged
// device_revoked_later; an SOS always passes (always). It returns nil for a
// tablet or an active phone.
func phoneGrace(c *fiber.Ctx, at *time.Time, always bool) ([]string, error) {
	p := middleware.GetFieldActor(c).RevokedPhone()
	if p == nil {
		return nil, nil
	}
	if always || at != nil && at.Before(*p.RevokedAt) {
		return []string{service.FlagDeviceRevokedLater}, nil
	}
	return nil, &phoneRevokedError{reason: p.RevokedReason}
}

// phoneGracePhoto admits a photo from a revoked phone only when a scan the
// grace rule accepted names it: the damaged-QR photo goes after its scan
// (D-196). It returns nil for a tablet or an active phone.
func (h *Handler) phoneGracePhoto(c *fiber.Ctx, key string) error {
	p := middleware.GetFieldActor(c).RevokedPhone()
	if p == nil {
		return nil
	}
	named, err := repository.ScanNamesPhoto(c.Context(), h.DB, p.GuardID, key)
	if err != nil {
		return err
	}
	if !named {
		return &phoneRevokedError{reason: p.RevokedReason}
	}
	return nil
}

// GET /guards/:id/phones — the guard's phones at the caller's sites.
func (h *Handler) listGuardPhones(c *fiber.Ctx) error {
	g, err := repository.GetGuard(c.Context(), h.DB, c.Params("id"))
	if err != nil {
		return err
	}
	view, err := h.siteView(c)
	if err != nil {
		return err
	}
	if (g.SiteID == nil || !view[*g.SiteID]) && !slices.ContainsFunc(g.SiteIDs, func(id string) bool { return view[id] }) {
		return repository.ErrNotFound
	}
	sites := make([]string, 0, len(view))
	for id := range view {
		sites = append(sites, id)
	}
	phones, err := pairing.ListPhones(c.Context(), h.DB, g.ID, sites)
	if err != nil {
		return err
	}
	return c.JSON(phones)
}

// DELETE /guard-phones/:id — "Lepas HP": the phone is refused from its next
// request (revoked_reason supervisor). Revoking again is a no-op.
func (h *Handler) revokeGuardPhone(c *fiber.Ctx) error {
	p, err := pairing.PhoneByID(c.Context(), h.DB, c.Params("id"))
	if err != nil {
		return err
	}
	if _, err := h.siteFor(c, p.SiteID); err != nil {
		return err
	}
	middleware.SetAuditBefore(c, p)
	middleware.SetAuditAction(c, "pair_revoke")
	if err := pairing.RevokePhone(c.Context(), h.DB, p.ID, "supervisor", service.Now()); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
