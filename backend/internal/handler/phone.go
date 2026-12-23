package handler

import (
	"errors"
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
	if s.RevokedAt != nil {
		// The PWA shows "dilepas oleh supervisor" or "diganti oleh HP baru".
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "this phone was unpaired", "code": "phone_revoked", "reason": *s.RevokedReason,
		})
	}
	if !now.Before(s.ExpiresAt) {
		return unauthorized()
	}
	if s.LastSeenAt == nil || now.Sub(*s.LastSeenAt) >= phoneTouchEvery {
		if err := pairing.TouchPhone(ctx, h.DB, s.ID, now); err != nil {
			return renderError(c, h.Log, err)
		}
		setPhoneCookie(c, secret)
	}
	c.Locals("principal", &middleware.Principal{Subject: "phone:" + s.ID, Realm: s.Realm, Roles: []string{}})
	middleware.SetPhone(c, &middleware.Phone{ID: s.ID, Realm: s.Realm, GuardID: s.GuardID, SiteID: s.SiteID})
	return c.Next()
}
