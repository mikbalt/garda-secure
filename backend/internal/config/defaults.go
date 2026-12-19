package config

import "maps"

// Defaults returns the default of every tunable, keyed by its environment
// variable: the value Load uses when the variable is unset or empty. This is
// the only copy. The compose files and infra/.env.example must not repeat
// these values; defaults_test.go fails when they do (TAQ-106).
func Defaults() map[string]string { return maps.Clone(defaults) }

var defaults = map[string]string{
	// Object storage and Keycloak clients.
	"MINIO_USE_SSL":            "false",
	"MINIO_PUBLIC_USE_SSL":     "false",
	"MINIO_BUCKET_PHOTOS":      "photos",
	"MINIO_BUCKET_BACKUPS":     "backups",
	"KEYCLOAK_ALLOWED_CLIENTS": "securepatrol-web,securepatrol-tablet",
	"KEYCLOAK_WEB_CLIENT":      "securepatrol-web",
	"KEYCLOAK_TABLET_CLIENT":   "securepatrol-tablet",
	"KEYCLOAK_ADMIN_CLIENT_ID": "securepatrol-admin-api",
	"KEYCLOAK_ADMIN_TIMEOUT":   "10s",

	// System status and the web-triggered update (TAQ-37).
	"UPDATE_CHECK_URL":        DefaultUpdateCheckURL,
	"OFFSITE_STATUS_FILE":     "/status/offsite/securepatrol_offsite.prom",
	"UPDATE_REQUESTS_DIR":     "/srv/garda-agent/requests",
	"UPDATE_RESULTS_DIR":      "/srv/garda-agent/results",
	"UPDATE_FRESH_OTP_WINDOW": "10m",

	// Network trust and outbound channels.
	"TRUSTED_PROXIES":            DefaultTrustedProxies,
	"WHATSAPP_API_URL_ALLOWLIST": "https://graph.facebook.com/",
	"SMTP_PORT":                  "587",
	"WHATSAPP_API_URL":           "https://graph.facebook.com/v18.0",
	"WHATSAPP_TEMPLATE_LANG":     "id",

	// Rate limits per minute (0 = off).
	"RATE_LIMIT_USER_WRITES_PER_MIN":    "120",
	"RATE_LIMIT_DEVICE_WRITES_PER_MIN":  "600",
	"RATE_LIMIT_SOS_PER_MIN":            "5",
	"RATE_LIMIT_AUTH_FAILURES_PER_MIN":  "30",
	"RATE_LIMIT_GUARD_SESSIONS_PER_MIN": "20",

	// Field identity (D-035, TAQ-19).
	"GUARD_SESSION_TTL": "12h",
	"GUARD_TOKEN_GRACE": "168h",
	"QR_WINDOW":         "720h",

	// Backups, database pool, worker.
	"BACKUP_HOUR":             "2",
	"BACKUP_TZ":               "Asia/Jakarta",
	"BACKUP_TIMEOUT":          "1h",
	"DB_MAX_CONNS":            "20",
	"DB_STATEMENT_TIMEOUT":    "30s",
	"NOTIFY_WORKERS":          "4",
	"WORKER_HTTP_ADDR":        ":9091",
	"WORKER_SHUTDOWN_TIMEOUT": "40s",

	// Data retention in days (BE-S9; 0 = keep).
	"RETENTION_VISITOR_DAYS":        "365",
	"RETENTION_SELFIE_DAYS":         "365",
	"RETENTION_GPS_DAYS":            "365",
	"RETENTION_NOTIFICATION_DAYS":   "180",
	"RETENTION_EVIDENCE_PHOTO_DAYS": "0",

	// Push notifications.
	"SOS_ESCALATE_AFTER":    "3m",
	"SOS_ESCALATE_EVERY":    "5m",
	"PUSH_AUDIENCE_MAX_AGE": "720h",

	// Chain-head signer (cmd/signer reads it from here too).
	"SIGNER_INTERVAL": "1m",

	"MIGRATIONS_PATH": "/migrations",
	"LOG_LEVEL":       "info",
	"PORT":            "8080",
}
