package handler

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/fieldauth"
	"github.com/securepatrol/backend/internal/livehub"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/sysstatus"
)

// MaxJSONBodyBytes caps every request body except photo uploads (BE-S5).
const MaxJSONBodyBytes = 64 << 10

// AppConfig is the Fiber configuration of the API server: body limit sized
// for photo uploads (JSON routes are capped lower by Mount), client IP from
// X-Real-IP only when the request comes through a trusted proxy, and an
// error handler that never leaks internal error text.
func AppConfig(cfg *config.Config, log zerolog.Logger) fiber.Config {
	return fiber.Config{
		AppName:      "GARDA API v1",
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
		BodyLimit:    MaxPhotoBytes + 1<<20, // photo + multipart overhead
		// nginx sets X-Real-IP to the socket address it saw; X-Forwarded-For
		// is client-controlled and never trusted.
		ProxyHeader:             "X-Real-IP",
		EnableTrustedProxyCheck: true,
		TrustedProxies:          cfg.TrustedProxies,
		EnableIPValidation:      true,
		ErrorHandler:            ErrorHandler(log),
	}
}

// ErrorHandler renders errors that escape the /api/v1 chain (unknown routes,
// body too large, panics, routes outside /api/v1) with the same renderer as
// the API, so server errors never expose err.Error().
func ErrorHandler(log zerolog.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error { return renderError(c, log, err) }
}

// fiberErrorText is the fixed message and code of a Fiber 4xx error.
func fiberErrorText(status int) (msg, code string) {
	switch status {
	case fiber.StatusNotFound:
		return "not found", "not_found"
	case fiber.StatusMethodNotAllowed:
		return "method not allowed", "method_not_allowed"
	case fiber.StatusRequestEntityTooLarge:
		return "request body too large", "body_too_large"
	case fiber.StatusRequestTimeout:
		return "request timeout", "timeout"
	case fiber.StatusUnauthorized:
		return "unauthorized", "unauthorized"
	case fiber.StatusForbidden:
		return "forbidden", "forbidden"
	case fiber.StatusTooManyRequests:
		return "too many requests", "rate_limited"
	case fiber.StatusUnsupportedMediaType:
		return "unsupported media type", "unsupported_media_type"
	}
	return "request failed", "bad_request"
}

// Mount registers /api/v1 with its middleware chain: failed-auth throttling,
// JWT, device lookup, JSON body limit, per-principal write limits and the
// audit log, error rendering, then every route.
func (h *Handler) Mount(app *fiber.App, v *middleware.Validator) {
	h.limiter = middleware.NewLimiter(h.Redis, h.Log)
	h.guardTokens, h.qr = FieldAuth(h.Cfg)
	h.updates = &sysstatus.Checker{URL: h.Cfg.UpdateCheckURL}
	if h.Live == nil {
		h.Live = livehub.New()
	}
	// The socket authenticates with a single-use ticket (browsers cannot send
	// an Authorization header), so it is registered before the JWT chain below.
	app.Get("/api/v1/ws/patrol", h.wsPatrol()...)
	// A tablet or guard phone redeems its pair code before it has any token
	// (D-194); the handler validates every field and counts unknown codes per address.
	app.Post("/api/v1/pair/redeem", middleware.LimitJSONBody(4<<10), h.redeemPair)
	// An SOS is a safety path: the generic limiters never refuse it; its own
	// per-tablet limit lives in createSos (TAQ-126).
	const sos = "/api/v1/sos"
	api := app.Group("/api/v1",
		middleware.LimitAuthFailures(h.limiter, h.Cfg.RateLimitAuthFailures, sos),
		h.authenticate(v), // JWT, or the guard phone's cookie (D-196)
		middleware.LoadDevice(h.DB),
		h.resolveAccess(),
		middleware.LimitJSONBody(MaxJSONBodyBytes, "/api/v1/media", "/api/v1/sites/*/floorplans", "/api/v1/clients/*/brand"),
		middleware.LimitWrites(h.limiter, h.Cfg.RateLimitUserWrites, h.Cfg.RateLimitDeviceWrites, sos),
		h.RefreshPushAudience(),
		middleware.Audit(h.DB),
		h.SyncTablets(),
		h.renderErrors,
	)
	h.Register(api)
}

// FieldAuth builds the guard-token issuer and the QR signer from the
// configuration (D-035): explicit secrets, else keys derived from
// SETTINGS_ENCRYPTION_KEY.
func FieldAuth(cfg *config.Config) (*fieldauth.GuardTokens, *fieldauth.QRSigner) {
	tokens := fieldauth.NewGuardTokens(
		fieldauth.DeriveKey(cfg.GuardTokenSecret, cfg.SettingsEncryptionKey, fieldauth.GuardTokenInfo),
		cfg.GuardSessionTTL, cfg.GuardTokenGrace)
	qr := fieldauth.NewQRSigner(fieldauth.DeriveKey(cfg.QRSigningSecret, cfg.SettingsEncryptionKey, fieldauth.QRInfo)).WithWindow(cfg.QRWindow)
	return tokens, qr
}
