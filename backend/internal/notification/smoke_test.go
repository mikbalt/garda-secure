//go:build smoke

package notification

// TAQ-7 live smoke: drives the registered email and whatsapp channels against
// *real* providers using credentials from the environment. Each half is gated
// on its own secrets: when they are absent the half is skipped (not failed),
// so a CI run without secrets prints a skip and exits 0. Build tag keeps the
// smoke off the default unit-test run (ci-backend.yml -> test job).
//
// Live checklist for operators: docs/ops/notifications.md section "Live delivery test
// checklist (TAQ-7)".

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/netguard"
	"github.com/securepatrol/backend/internal/settings"
)

const smokeDeadline = 45 * time.Second

func smokeEnv(t *testing.T, keys ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, k := range keys {
		out[k] = os.Getenv(k)
	}
	return out
}

func TestSmokeEmail(t *testing.T) {
	env := smokeEnv(t, "SMTP_SMOKE_HOST", "SMTP_SMOKE_PORT", "SMTP_SMOKE_USER",
		"SMTP_SMOKE_PASSWORD", "SMTP_SMOKE_FROM", "SMTP_SMOKE_TO")
	if env["SMTP_SMOKE_HOST"] == "" {
		t.Skip("SMTP_SMOKE_HOST unset; skipping live SMTP smoke")
	}
	for _, k := range []string{"SMTP_SMOKE_FROM", "SMTP_SMOKE_TO"} {
		if env[k] == "" {
			t.Fatalf("%s is required when SMTP_SMOKE_HOST is set", k)
		}
	}
	cfg := settings.Channels{SMTP: settings.SMTP{
		Host: env["SMTP_SMOKE_HOST"], Port: env["SMTP_SMOKE_PORT"], User: env["SMTP_SMOKE_USER"],
		Password: env["SMTP_SMOKE_PASSWORD"], From: env["SMTP_SMOKE_FROM"], Guard: netguard.AllowAll,
	}}
	ctx, cancel := context.WithTimeout(context.Background(), smokeDeadline)
	defer cancel()
	subject := "GARDA smoke (TAQ-7) " + time.Now().UTC().Format(time.RFC3339)
	body := "Live SMTP smoke from GARDA CI. If you see this, the real relay accepted a message."
	if err := (Channels["email"].New()).Send(ctx, cfg, env["SMTP_SMOKE_TO"], subject, body); err != nil {
		t.Fatalf("SMTP smoke to %s via %s: %v", env["SMTP_SMOKE_TO"], env["SMTP_SMOKE_HOST"], err)
	}
}

func TestSmokeWhatsApp(t *testing.T) {
	env := smokeEnv(t, "WA_SMOKE_TOKEN", "WA_SMOKE_PHONE_ID", "WA_SMOKE_TO",
		"WA_SMOKE_TEMPLATE", "WA_SMOKE_TEMPLATE_LANG", "WA_SMOKE_API_URL")
	if env["WA_SMOKE_TOKEN"] == "" {
		t.Skip("WA_SMOKE_TOKEN unset; skipping live WhatsApp smoke")
	}
	for _, k := range []string{"WA_SMOKE_PHONE_ID", "WA_SMOKE_TO"} {
		if env[k] == "" {
			t.Fatalf("%s is required when WA_SMOKE_TOKEN is set", k)
		}
	}
	apiURL := env["WA_SMOKE_API_URL"]
	if apiURL == "" {
		apiURL = "https://graph.facebook.com/v18.0"
	}
	cfg := settings.Channels{WhatsApp: settings.WhatsApp{
		APIURL: apiURL, Token: env["WA_SMOKE_TOKEN"], PhoneNumberID: env["WA_SMOKE_PHONE_ID"],
		TemplateName: env["WA_SMOKE_TEMPLATE"], TemplateLang: env["WA_SMOKE_TEMPLATE_LANG"],
	}}
	to, err := NormalizeRecipient("whatsapp", env["WA_SMOKE_TO"])
	if err != nil {
		t.Fatalf("WA_SMOKE_TO %q: %v", env["WA_SMOKE_TO"], err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), smokeDeadline)
	defer cancel()
	subject := "GARDA smoke (TAQ-7) " + time.Now().UTC().Format("15:04:05Z")
	body := "Live WhatsApp smoke."
	if err := (Channels["whatsapp"].New()).Send(ctx, cfg, to, subject, body); err != nil {
		t.Fatalf("WhatsApp smoke to %s via %s: %v", to, apiURL, err)
	}
}
