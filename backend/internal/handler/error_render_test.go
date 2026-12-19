package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// TestRenderErrorGolden pins the body of each status class as a route that
// just returns its error gets it, and that the /api/v1 middleware outside
// the renderer (audit, auth-failure limit) sees the rendered status.
func TestRenderErrorGolden(t *testing.T) {
	var logs bytes.Buffer
	log := zerolog.New(&logs)
	app := fiber.New(AppConfig(&config.Config{}, log))
	app.Use(func(c *fiber.Ctx) error { c.Locals("requestid", "req-1"); return c.Next() })
	seen := 0
	outer := func(c *fiber.Ctx) error {
		err := c.Next()
		if err == nil {
			seen = c.Response().StatusCode()
		}
		return err
	}
	api := app.Group("/api/v1", outer, (&Handler{Log: log}).renderErrors)
	errs := map[int]error{
		400: service.TooLong("name", service.MaxName),
		401: fiber.ErrUnauthorized,
		403: service.Forbidden("vendor_admin_required", "only an admin of the vendor who is not limited to some locations may do this"),
		404: repository.ErrNotFound,
		429: &service.Error{Status: fiber.StatusTooManyRequests, Code: "verify_busy", Msg: "another verification is running, try again in a minute"},
		500: errors.New("pq: password authentication failed for user secret"),
	}
	for status, err := range errs {
		api.Get("/"+strconv.Itoa(status), func(*fiber.Ctx) error { return err })
	}

	for status := range errs {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			logs.Reset()
			seen = 0
			body := fetchError(t, app, "/api/v1/"+strconv.Itoa(status), status)
			if want := goldenError(t, status); body != want {
				t.Errorf("body %s, want %s", body, want)
			}
			if seen != status {
				t.Errorf("outer middleware saw %d, want %d", seen, status)
			}
			logged := logs.String()
			if status < 500 && logged != "" {
				t.Errorf("4xx logged by the renderer: %s", logged)
			}
			if status >= 500 && (!strings.Contains(logged, `"level":"error"`) || !strings.Contains(logged, `"request_id":"req-1"`)) {
				t.Errorf("5xx not logged at error level with its request id: %s", logged)
			}
		})
	}
}

// TestRenderErrorOutsideAPI: a route outside /api/v1 (here an unknown one)
// is rendered by the app ErrorHandler with the same body as before.
func TestRenderErrorOutsideAPI(t *testing.T) {
	app := fiber.New(AppConfig(&config.Config{}, zerolog.Nop()))
	if body, want := fetchError(t, app, "/missing", 404), goldenError(t, 404); body != want {
		t.Errorf("body %s, want %s", body, want)
	}
}

func fetchError(t *testing.T, app *fiber.App, path string, wantStatus int) string {
	t.Helper()
	res, err := app.Test(httptest.NewRequest("GET", path, nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != wantStatus {
		t.Errorf("%s: status %d, want %d", path, res.StatusCode, wantStatus)
	}
	return string(body)
}

func goldenError(t *testing.T, status int) string {
	t.Helper()
	b, err := os.ReadFile("testdata/errors/" + strconv.Itoa(status) + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}
