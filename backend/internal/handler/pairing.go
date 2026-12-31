package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/kcadmin"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/pairing"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/secret"
	"github.com/securepatrol/backend/internal/service"
)

// Pair a tablet or a guard's phone by QR (D-194, D-195, D-196, D-199, D-200).
// The issuer's routes need admin or supervisor; POST /pair/redeem is public
// and mounted outside the JWT chain.

// Unknown codes from one address: 20 within 10 minutes give 429 (D-194).
const (
	pairStrikes      = 20
	pairStrikeWindow = 10 * time.Minute
)

// pairTokenAttribute tags the Keycloak user of a paired tablet with its token,
// so a collection after a crash reuses the user (D-195).
const pairTokenAttribute = "pair_token_id"

func (h *Handler) pairing() *pairing.Service {
	return &pairing.Service{DB: h.DB, Now: func() time.Time { return service.Now() }, Accounts: tabletAccounts{h}}
}

// issuer is the identity that may decide a token: realm and subject.
func issuer(c *fiber.Ctx) string {
	p := middleware.GetPrincipal(c)
	return p.Realm + "/" + p.Subject
}

// pairOrigin is the https://host the QR points at.
func (h *Handler) pairOrigin(c *fiber.Ctx) string {
	if h.Cfg.AppPublicURL != "" {
		return h.Cfg.AppPublicURL
	}
	return "https://" + c.Hostname()
}

// POST /pair-tokens {scope:"site", site_id} or {scope:"guard", site_id, guard_id}
func (h *Handler) issuePairToken(c *fiber.Ctx) error {
	middleware.SetAuditAction(c, "pair_issue")
	var b struct {
		Scope   string `json:"scope"`
		SiteID  string `json:"site_id"`
		GuardID string `json:"guard_id"`
	}
	if err := parse(c, &b); err != nil {
		return err
	}
	if b.Scope != "site" && b.Scope != "guard" {
		return service.BadRequest("invalid_scope", "scope must be site or guard").WithField("scope")
	}
	site, err := h.siteFor(c, b.SiteID)
	if err != nil {
		return err
	}
	realm := realmOf(site)
	if realm == "" {
		realm = middleware.GetPrincipal(c).Realm
	}
	var scope pairing.Scope = pairing.SiteScope{Realm: realm, SiteID: site.ID}
	if b.Scope == "guard" {
		if b.GuardID == "" {
			return service.BadRequest("guard_id_required", "guard_id is required").WithField("guard_id")
		}
		// The guard must be active and work at the site; anyone else looks like 404.
		g, err := repository.GetGuard(c.Context(), h.DB, b.GuardID)
		if err != nil {
			return err
		}
		if g.Status != "active" || !g.WorksAt(site.ID) {
			return repository.ErrNotFound
		}
		scope = pairing.GuardScope{Realm: realm, SiteID: site.ID, GuardID: g.ID}
	}
	t, code, err := h.pairing().Issue(c.Context(), issuer(c), scope)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id": t.ID, "code": code.Display(), "url": code.URL(h.pairOrigin(c)), "expires_at": t.ExpiresAt,
	})
}

// pairTokenView is GET /pair-tokens/:id, polled by the issuer's modal.
func pairTokenView(t pairing.Token, now time.Time) fiber.Map {
	st := t.StateAt(now)
	out := fiber.Map{"id": t.ID, "state": pairing.StateName(st), "expires_at": t.ExpiresAt}
	if t.ScannedAt != nil {
		out["device_label"] = t.Label
		out["approval_expires_at"] = t.ScannedAt.Add(pairing.ApprovalWindow)
	}
	if a, ok := st.(pairing.Approved); ok && a.DeviceID != "" {
		out["device"] = fiber.Map{"kind": "tablet", "id": a.DeviceID}
	} else if ok && a.PhoneID != "" {
		out["device"] = fiber.Map{"kind": "phone", "id": a.PhoneID}
	}
	return out
}

func (h *Handler) getPairToken(c *fiber.Ctx) error {
	t, err := h.pairing().Get(c.Context(), issuer(c), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(pairTokenView(t, service.Now()))
}

func (h *Handler) approvePairToken(c *fiber.Ctx) error {
	middleware.SetAuditAction(c, "pair_approve")
	if err := h.pairing().Approve(c.Context(), issuer(c), c.Params("id")); err != nil {
		return err
	}
	return h.getPairToken(c)
}

func (h *Handler) denyPairToken(c *fiber.Ctx) error {
	middleware.SetAuditAction(c, "pair_reject")
	if err := h.pairing().Deny(c.Context(), issuer(c), c.Params("id")); err != nil {
		return err
	}
	return h.getPairToken(c)
}

func (h *Handler) cancelPairToken(c *fiber.Ctx) error {
	if err := h.pairing().Cancel(c.Context(), issuer(c), c.Params("id")); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// POST /pair/redeem {code, install_id, client:"tablet"|"phone", label} — no token.
// Everything in the body is untrusted; malformed input gets one answer.
func (h *Handler) redeemPair(c *fiber.Ctx) error {
	var b struct {
		Code      string `json:"code"`
		InstallID string `json:"install_id"`
		Client    string `json:"client"`
		Label     string `json:"label"`
	}
	bad := service.BadRequest("invalid_body", "invalid pairing request")
	if err := c.BodyParser(&b); err != nil {
		return bad
	}
	client, err := pairing.ParseClient(b.Client)
	if err != nil {
		return bad
	}
	id, err := pairing.ParseInstallID(b.InstallID)
	if err != nil {
		return bad
	}
	label, err := pairing.ParseLabel(b.Label)
	if err != nil {
		return bad
	}
	ctx, strikeKey := c.Context(), "pairfail:"+middleware.ClientIP(c)
	if struck, retry := h.limiter.Struck(ctx, strikeKey, pairStrikes); struck {
		return middleware.TooManyRequests(c, retry)
	}
	code, err := pairing.ParseCode(b.Code)
	var res pairing.RedeemResult
	if err == nil {
		res, err = h.pairing().Redeem(ctx, code, id, client, label)
	} else {
		err = pairing.ErrCodeInvalid
	}
	if errors.Is(err, pairing.ErrCodeInvalid) {
		h.limiter.Strike(ctx, strikeKey, pairStrikeWindow)
	}
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	switch r := res.(type) {
	case pairing.AwaitingApproval:
		if r.FirstScan {
			h.auditScan(c, r.Token)
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"state": "awaiting_approval"})
	case pairing.TabletEnrollment:
		site, err := repository.GetSite(ctx, h.DB, r.SiteID)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{
			"kind": "tablet", "device_id": r.DeviceID, "realm": r.Realm, "client_id": h.Cfg.KeycloakTabletClient,
			"token_endpoint": h.Cfg.KeycloakPublicURL + "/realms/" + r.Realm + "/protocol/openid-connect/token",
			"refresh_token":  r.OfflineToken.Reveal(),
			"site":           fiber.Map{"id": site.ID, "name": site.Name},
		})
	case pairing.PhoneEnrollment:
		site, err := repository.GetSite(ctx, h.DB, r.SiteID)
		if err != nil {
			return err
		}
		g, err := repository.GetGuard(ctx, h.DB, r.GuardID)
		if err != nil {
			return err
		}
		setPhoneCookie(c, r.Cookie.Reveal())
		return c.JSON(fiber.Map{
			"kind":  "phone",
			"guard": fiber.Map{"id": g.ID, "name": g.Name},
			"site":  fiber.Map{"id": site.ID, "name": site.Name, "time_zone": site.Timezone},
		})
	}
	return errors.New("redeem: unknown result")
}

// auditScan records pair_redeem (the redeem route has no audit middleware).
func (h *Handler) auditScan(c *fiber.Ctx, t pairing.Token) {
	scope := fiber.Map{"scope": "site", "site_id": t.SiteID, "device_label": t.Label}
	if t.GuardID != nil {
		scope["scope"], scope["guard_id"] = "guard", *t.GuardID
	}
	after, _ := json.Marshal(scope)
	str := func(s string) *string { return &s }
	a := model.AuditLog{
		UserID: t.Realm + "/pair-redeem", Realm: str(t.Realm), Actor: str("pair-redeem"), Roles: []string{},
		Action: "pair_redeem", Method: str(fiber.MethodPost), Route: str("/api/v1/pair/redeem"),
		ResourceType: str("pair_tokens"), ResourceID: str(t.ID), After: after,
		IP: middleware.ClientIP(c), UserAgent: c.Get(fiber.HeaderUserAgent), StatusCode: fiber.StatusAccepted,
	}
	if len(a.UserAgent) > 300 {
		a.UserAgent = a.UserAgent[:300]
	}
	if rid := requestID(c); rid != "" {
		a.RequestID = &rid
	}
	if err := repository.InsertAudit(c.Context(), h.DB, a); err != nil {
		h.Log.Error().Err(err).Str("pair_token_id", t.ID).Msg("pair_redeem audit write failed")
	}
}

// tabletAccounts issues a paired tablet's Keycloak credential (D-195).
type tabletAccounts struct{ h *Handler }

// Credential creates the token's device user (or reuses userID, or the user
// tagged with the token), sets a random password nobody ever sees, and runs
// the password grant with offline_access. Reusing a user logs out its
// sessions first, so the previous offline token stops working.
func (a tabletAccounts) Credential(ctx context.Context, t pairing.Token, userID string) (string, secret.Value, error) {
	kc := a.h.kc()
	fail := func(err error) (string, secret.Value, error) {
		a.h.Log.Error().Err(err).Str("pair_token_id", t.ID).Msg("tablet credential failed")
		return "", secret.Value{}, service.Unavailable("kc_unavailable", "Keycloak is not reachable, try again")
	}
	if userID == "" {
		u, err := kc.UserByAttribute(ctx, t.Realm, pairTokenAttribute, t.ID)
		switch {
		case err == nil:
			userID = u.ID
		case !errors.Is(err, kcadmin.ErrNotFound):
			return fail(err)
		}
	}
	var username string
	if userID == "" {
		site, err := repository.GetSite(ctx, a.h.DB, t.SiteID)
		if err != nil {
			return "", secret.Value{}, err
		}
		slug := kcadmin.Slug(site.Name)
		if slug == "" {
			slug = "tablet"
		}
		username = "device-" + slug + "-" + randomSuffix()
		// Names and a non-deliverable e-mail: the password grant fails while
		// a profile is incomplete (VERIFY_PROFILE, Keycloak 24+).
		u := kcadmin.User{
			Username: username, FirstName: t.Label, LastName: "Tablet", Email: username + "@device.invalid",
			EmailVerified: true, Enabled: true, RequiredActions: []string{},
			Attributes: map[string][]string{pairTokenAttribute: {t.ID}},
		}
		if userID, err = kc.CreateUser(ctx, t.Realm, u); err != nil {
			return fail(err)
		}
		if err := kc.SetRealmRoles(ctx, t.Realm, userID, []string{kcadmin.RoleDevice}, []string{kcadmin.RoleDevice}); err != nil {
			return fail(err)
		}
	} else {
		u, err := kc.GetUser(ctx, t.Realm, userID)
		if err != nil {
			return fail(err)
		}
		username = u.Username
		if err := kc.Logout(ctx, t.Realm, userID); err != nil {
			return fail(err)
		}
	}
	pw := kcadmin.GeneratePassword(32)
	if err := kc.ResetPassword(ctx, t.Realm, userID, pw, false); err != nil {
		return fail(err)
	}
	tok, err := kc.OfflineToken(ctx, t.Realm, a.h.Cfg.KeycloakTabletClient, username, pw)
	if err != nil {
		return fail(err)
	}
	return userID, tok, nil
}

// randomSuffix is 4 random lower-case letters or digits for a username.
func randomSuffix() string {
	const set = "abcdefghijkmnpqrstuvwxyz23456789" // 32 symbols: uniform from a byte
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = set[b[i]&31]
	}
	return string(b[:])
}

// disableDeviceUser ends a revoked tablet's Keycloak user (D-195): disabled
// and logged out, so its refresh fails too. The API already refuses the
// device by its status, so a Keycloak failure is logged, not returned.
func (h *Handler) disableDeviceUser(ctx context.Context, d *model.Device) {
	kc := h.kc()
	if !kc.Configured(d.KeycloakRealm) {
		return
	}
	u, err := kc.GetUser(ctx, d.KeycloakRealm, d.KeycloakUserID)
	if err == nil {
		u.Enabled = false
		err = kc.UpdateUser(ctx, d.KeycloakRealm, u)
	}
	if err == nil {
		err = kc.Logout(ctx, d.KeycloakRealm, d.KeycloakUserID)
	}
	if err != nil {
		h.Log.Warn().Err(err).Str("device_id", d.ID).Msg("could not disable the revoked tablet's Keycloak user")
	}
}
