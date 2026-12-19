package middleware

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"
)

func TestLoggerClientIPOnlyOnSecurityStatuses(t *testing.T) {
	for status, wantIP := range map[int]bool{200: false, 400: false, 401: true, 403: true, 404: false, 429: true, 500: false} {
		var buf bytes.Buffer
		app := fiber.New()
		app.Use(Logger(zerolog.New(&buf)))
		app.Get("/x", func(c *fiber.Ctx) error { return c.SendStatus(status) })
		if _, err := app.Test(httptest.NewRequest("GET", "/x", nil)); err != nil {
			t.Fatal(err)
		}
		var line map[string]any
		if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
			t.Fatalf("%d: %v: %s", status, err, buf.String())
		}
		if line["status"] != float64(status) {
			t.Fatalf("logged status %v, want %d", line["status"], status)
		}
		if _, hasIP := line["ip"]; hasIP != wantIP {
			t.Errorf("status %d: ip present = %v, want %v: %s", status, hasIP, wantIP, buf.String())
		}
	}
}
