package wire

import "time"

// TelemetryBody is POST /device/telemetry (handler/telemetry.go
// deviceTelemetry), the documented shape (docs/api.md, D-144).
type TelemetryBody struct {
	AppVersion     string     `json:"app_version"`
	AppBuild       string     `json:"app_build"`
	Platform       string     `json:"platform"`
	OSVersion      string     `json:"os_version"`
	OutboxPending  int        `json:"outbox_pending"`
	OutboxFailed   int        `json:"outbox_failed"`
	OutboxPaused   *bool      `json:"outbox_paused,omitempty"`
	SOSPending     int        `json:"sos_pending"`
	LastSync       *time.Time `json:"last_sync,omitempty"`
	RosterSyncedAt *time.Time `json:"roster_synced_at,omitempty"`
	ClockOffsetMs  int64      `json:"clock_offset_ms"`
	PrivateCA      bool       `json:"private_ca"`
	PinFailures    *int       `json:"pin_failures,omitempty"`
	DBKeyReset     *bool      `json:"db_key_reset,omitempty"`
	Errors         []string   `json:"errors"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
}
