package middleware

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	dto "github.com/prometheus/client_model/go"

	"github.com/securepatrol/backend/internal/metrics"
)

func TestRedactJSON(t *testing.T) {
	got := string(RedactJSON([]byte(`{"smtp":{"host":"h","password":"p1"},"whatsapp":{"token":"t1"},"pin":"4826","name":"Budi","list":[{"api_key":"k"}]}`), 4096))
	for _, secret := range []string{"p1", "t1", "4826", `"k"`} {
		if strings.Contains(got, secret) {
			t.Errorf("secret %s kept: %s", secret, got)
		}
	}
	if !strings.Contains(got, "Budi") || !strings.Contains(got, `"host":"h"`) {
		t.Errorf("non-secret values lost: %s", got)
	}
	big := string(RedactJSON([]byte(`{"description":"`+strings.Repeat("x", 5000)+`"}`), 4096))
	if !strings.Contains(big, "_truncated_bytes") || len(big) > 200 {
		t.Errorf("oversized body not reduced: %.200s", big)
	}
	if nj := string(RedactJSON([]byte("pin=1234"), 4096)); strings.Contains(nj, "1234") {
		t.Errorf("non-JSON body kept: %s", nj)
	}
	sub := string(RedactJSON([]byte(`{"kind":"webpush","endpoint":"https://fcm.googleapis.com/x","keys":{"p256dh":"P","auth":"A"},"label":"Chrome","author":"Sari"}`), 4096))
	for _, secret := range []string{"fcm.googleapis.com", `"P"`, `"A"`} {
		if strings.Contains(sub, secret) {
			t.Errorf("push secret %s kept: %s", secret, sub)
		}
	}
	if !strings.Contains(sub, "Chrome") || !strings.Contains(sub, "Sari") {
		t.Errorf("push label or unrelated auth* key lost: %s", sub)
	}
}

func TestResourceType(t *testing.T) {
	for route, want := range map[string]string{
		"/api/v1/patrol/sessions/:id/scans":           "patrol.sessions",
		"/api/v1/guards/:id/pin":                      "guards",
		"/api/v1/attendance/shifts/:shiftId/override": "attendance.shifts",
		"/api/v1/sites":                               "sites",
		"/api/v1/settings/channels/test":              "settings.channels",
	} {
		if got := resourceType(route); got != want {
			t.Errorf("resourceType(%s) = %q, want %q", route, got, want)
		}
	}
}

func TestAuditWriteFailureCounted(t *testing.T) {
	// Nothing listens on port 1, so every insert fails.
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/db?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	app := fiber.New()
	app.Use(Audit(pool))
	app.Post("/x", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusCreated) })

	failures := func() float64 {
		var m dto.Metric
		if err := metrics.AuditWriteFailures.Write(&m); err != nil {
			t.Fatal(err)
		}
		return m.GetCounter().GetValue()
	}
	before := failures()
	resp, err := app.Test(httptest.NewRequest("POST", "/x", nil), 10_000)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		t.Errorf("status %d: a failed audit write must not change the response", resp.StatusCode)
	}
	if got := failures() - before; got != 1 {
		t.Errorf("sp_audit_write_failures_total grew by %v, want 1", got)
	}
}
