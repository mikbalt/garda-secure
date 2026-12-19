package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// deviceHealth is the tablet health beacon (MOB-7: sync health). Stored as
// sent (validated), plus the server receipt time.
// shortcut: duplicates wire.TelemetryBody while the D-144 legacy shapes are accepted; decode into wire.TelemetryBody and delete the four custom types once sp_device_beacon_legacy_fields_total stays at zero.
type deviceHealth struct {
	AppVersion     string      `json:"app_version"`
	AppBuild       string      `json:"app_build"`
	Platform       string      `json:"platform"`
	OSVersion      string      `json:"os_version"`
	OutboxPending  int         `json:"outbox_pending"`
	OutboxFailed   int         `json:"outbox_failed"`
	OutboxPaused   *pausedFlag `json:"outbox_paused,omitempty"`
	SOSPending     sosCount    `json:"sos_pending"`
	LastSync       *time.Time  `json:"last_sync,omitempty"`
	RosterSyncedAt *time.Time  `json:"roster_synced_at,omitempty"`
	ClockOffsetMs  int64       `json:"clock_offset_ms"`
	PrivateCA      bool        `json:"private_ca"`
	PinFailures    *pinCount   `json:"pin_failures,omitempty"`
	DBKeyReset     *bool       `json:"db_key_reset,omitempty"`
	Errors         errorList   `json:"errors"`
	SentAt         *time.Time  `json:"sent_at,omitempty"`
	ReceivedAt     time.Time   `json:"received_at"`
}

// Fields the current tablet app sends in another shape than the documented
// one (D-144). Each decodes both shapes into the documented value; the
// legacy shape bumps sp_device_beacon_legacy_fields_total{field} and logs a
// WARN once per field per process. Drop the legacy branches once that
// counter stays at zero.
type (
	sosCount   int      // sos_pending: count, or bool (true = 1)
	pausedFlag bool     // outbox_paused: bool, or the device-denial code the outbox paused on
	pinCount   int      // pin_failures: count, or {guard_id: failures} (summed)
	errorList  []string // errors: strings, or ErrorLog entries {at, src, error, stack?}
)

// pauseCodes are the codes the app pauses its outbox on (Outbox.deviceDenials).
var pauseCodes = map[string]bool{"device_pending": true, "device_revoked": true, "device_inactive": true, "device_unregistered": true}

var legacySeen sync.Map

func legacyBeaconField(field string) {
	metrics.DeviceBeaconLegacyFields.WithLabelValues(field).Inc()
	if _, seen := legacySeen.LoadOrStore(field, true); !seen {
		log.Warn().Str("field", field).Msg("tablet beacon field in the legacy shape; accepted for one release (D-144)")
	}
}

func isJSONString(b []byte) bool { return len(b) > 0 && b[0] == '"' }

func (n *sosCount) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case "true", "false":
		legacyBeaconField("sos_pending")
		*n = 0
		if string(b) == "true" {
			*n = 1
		}
		return nil
	}
	return json.Unmarshal(b, (*int)(n))
}

func (p *pausedFlag) UnmarshalJSON(b []byte) error {
	if !isJSONString(b) {
		return json.Unmarshal(b, (*bool)(p))
	}
	var code string
	if err := json.Unmarshal(b, &code); err != nil {
		return err
	}
	if !pauseCodes[code] {
		return fmt.Errorf("outbox_paused: unknown pause code %q", code)
	}
	legacyBeaconField("outbox_paused")
	*p = true
	return nil
}

// The legacy map holds failures per guard since their last success; the
// dashboard shows the total ("Wrong PINs (recent)"), so the values are summed.
func (n *pinCount) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '{' {
		return json.Unmarshal(b, (*int)(n))
	}
	var perGuard map[string]int
	if err := json.Unmarshal(b, &perGuard); err != nil {
		return err
	}
	legacyBeaconField("pin_failures")
	sum := 0
	for _, v := range perGuard {
		if v < 0 || v > telemetryMaxCount {
			return fmt.Errorf("pin_failures: count out of range")
		}
		sum += v
	}
	*n = pinCount(sum)
	return nil
}

func (l *errorList) UnmarshalJSON(b []byte) error {
	var items []json.RawMessage
	if err := json.Unmarshal(b, &items); err != nil || items == nil {
		*l = nil
		return err
	}
	out := make(errorList, len(items))
	legacy := false
	for i, it := range items {
		if isJSONString(it) {
			if err := json.Unmarshal(it, &out[i]); err != nil {
				return err
			}
			continue
		}
		var entry struct {
			Error *string `json:"error"`
		}
		if err := json.Unmarshal(it, &entry); err != nil {
			return fmt.Errorf("errors: want strings or objects")
		}
		legacy = true
		if entry.Error != nil {
			out[i] = *entry.Error
		} else {
			var compact bytes.Buffer
			_ = json.Compact(&compact, it) // it is valid JSON: it just decoded
			out[i] = compact.String()
		}
	}
	if legacy {
		legacyBeaconField("errors")
	}
	*l = out
	return nil
}

// Telemetry limits.
const (
	telemetryMaxErrors   = 10
	telemetryMaxErrorLen = 500
	telemetryMaxCount    = 1_000_000
)

// POST /device/telemetry (active device, no guard) — latest health beacon
// of the tablet; 204. At most one per minute per device (429 otherwise).
func (h *Handler) deviceTelemetry(c *fiber.Ctx) error {
	d := middleware.GetDevice(c)
	if ok, retry := h.limiter.Allow(c.Context(), "telemetry:"+d.ID, 1); !ok {
		return middleware.TooManyRequests(c, retry)
	}
	var b deviceHealth
	if err := parse(c, &b); err != nil {
		return err
	}
	if err := service.CheckLengths(service.S("app_version", b.AppVersion, 64), service.S("app_build", b.AppBuild, 64),
		service.S("platform", b.Platform, 32), service.S("os_version", b.OSVersion, 100)); err != nil {
		return err
	}
	if len(b.Errors) > telemetryMaxErrors {
		return service.BadRequest("too_many_errors", "at most %d errors per report", telemetryMaxErrors).WithField("errors")
	}
	for _, e := range b.Errors {
		if err := service.CheckLengths(service.S("errors", e, telemetryMaxErrorLen)); err != nil {
			return err
		}
	}
	for _, n := range []int{b.OutboxPending, b.OutboxFailed, int(b.SOSPending)} {
		if n < 0 || n > telemetryMaxCount {
			return service.BadRequest("invalid_count", "counts must be between 0 and %d", telemetryMaxCount)
		}
	}
	if b.PinFailures != nil && (*b.PinFailures < 0 || *b.PinFailures > telemetryMaxCount) {
		return service.BadRequest("invalid_count", "pin_failures out of range").WithField("pin_failures")
	}
	if b.Errors == nil {
		b.Errors = errorList{}
	}
	b.ReceivedAt = service.Now()
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := repository.SetDeviceHealth(c.Context(), h.DB, d.ID, raw, b.ReceivedAt); err != nil {
		return err
	}
	if d.SiteID != nil { // always set for an active device
		if realm, pending, err := repository.OutboxPendingByRealm(c.Context(), h.DB, *d.SiteID); err != nil {
			h.Log.Warn().Err(err).Str("device_id", d.ID).Msg("beacon metrics")
		} else {
			metrics.DeviceBeacons.WithLabelValues(realm).Inc()
			metrics.DeviceOutboxPendingSum.WithLabelValues(realm).Set(float64(pending))
		}
	}
	ev := h.Log.Info().Str("device_id", d.ID).Str("app_version", b.AppVersion).Str("app_build", b.AppBuild).
		Int("outbox_pending", b.OutboxPending).Int("outbox_failed", b.OutboxFailed).Int("sos_pending", int(b.SOSPending)).
		Int("errors", len(b.Errors))
	if b.OutboxPaused != nil {
		ev = ev.Bool("outbox_paused", bool(*b.OutboxPaused))
	}
	if b.PinFailures != nil {
		ev = ev.Int("pin_failures", int(*b.PinFailures))
	}
	ev.Msg("device beacon") // counts only: no error text, guard IDs or PINs
	return c.SendStatus(fiber.StatusNoContent)
}

// withHealth fills in the latest health beacon of each device (GET /devices).
func (h *Handler) withHealth(c *fiber.Ctx, devices []model.Device) error {
	ids := make([]string, len(devices))
	for i, d := range devices {
		ids[i] = d.ID
	}
	health, err := repository.ListDeviceHealth(c.Context(), h.DB, ids)
	if err != nil {
		return err
	}
	for i := range devices {
		if hh, ok := health[devices[i].ID]; ok {
			at := hh.At
			devices[i].Health, devices[i].HealthAt = hh.Health, &at
		}
	}
	return nil
}
