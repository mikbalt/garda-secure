package metrics

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/valyala/fasthttp"
)

func TestFiberRecordsRoutePatternAndFinalStatus(t *testing.T) {
	app := fiber.New()
	app.Use(Fiber())
	app.Get("/api/v1/sites/:id", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/boom", func(c *fiber.Ctx) error { return errors.New("db down") })

	for _, path := range []string{"/api/v1/sites/abc", "/api/v1/sites/def", "/boom"} {
		res, err := app.Test(httptest.NewRequest("GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		if path == "/boom" && res.StatusCode != 500 {
			t.Errorf("/boom status = %d", res.StatusCode)
		}
	}
	if n := counterValue(HTTPRequests.WithLabelValues("GET", "/api/v1/sites/:id", "200")); n != 2 {
		t.Errorf("route-pattern counter = %v, want 2", n)
	}
	if n := counterValue(HTTPRequests.WithLabelValues("GET", "/boom", "500")); n != 1 {
		t.Errorf("error counter = %v, want 1 (final status)", n)
	}
}

// Probes would dilute the API SLO; a failing /health must still answer 503.
func TestFiberSkipsProbeRoutes(t *testing.T) {
	app := fiber.New()
	app.Use(Fiber())
	app.Get("/health", func(c *fiber.Ctx) error { return fiber.NewError(503, "db down") })
	app.Get("/ready", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/metrics", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/api/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	for _, r := range [][2]string{{"GET", "/health"}, {"HEAD", "/health"}, {"GET", "/ready"}, {"GET", "/metrics"}, {"GET", "/api/x"}} {
		res, err := app.Test(httptest.NewRequest(r[0], r[1], nil))
		if err != nil {
			t.Fatal(err)
		}
		if r[1] == "/health" && res.StatusCode != 503 {
			t.Errorf("%s /health status = %d, want 503", r[0], res.StatusCode)
		}
	}
	// DeleteLabelValues is false when the series was never created.
	for _, p := range [][3]string{{"GET", "/health", "503"}, {"HEAD", "/health", "503"}, {"GET", "/ready", "200"}, {"GET", "/metrics", "200"}} {
		if HTTPRequests.DeleteLabelValues(p[0], p[1], p[2]) {
			t.Errorf("%s %s counted", p[0], p[1])
		}
		if HTTPDuration.DeleteLabelValues(p[0], p[1]) {
			t.Errorf("%s %s latency observed", p[0], p[1])
		}
	}
	if n := counterValue(HTTPRequests.WithLabelValues("GET", "/api/x", "200")); n != 1 {
		t.Errorf("/api/x counter = %v, want 1", n)
	}
}

func TestRegisterSeparatesAPIAndWorkerMetrics(t *testing.T) {
	api := prometheus.NewRegistry()
	RegisterAPI(api)
	worker := prometheus.NewRegistry()
	RegisterWorker(worker)
	WorkerHeartbeat.SetToCurrentTime()

	apiNames := names(t, api)
	if strings.Contains(apiNames, "sp_worker_heartbeat_timestamp_seconds") {
		t.Error("API exports the worker heartbeat")
	}
	if !strings.Contains(apiNames, "go_goroutines") || !strings.Contains(apiNames, "process_") {
		t.Errorf("API lacks Go/process collectors: %s", apiNames)
	}
	if w := names(t, worker); !strings.Contains(w, "sp_worker_heartbeat_timestamp_seconds") {
		t.Errorf("worker lacks heartbeat: %s", w)
	}
}

func names(t *testing.T, g prometheus.Gatherer) string {
	t.Helper()
	mfs, err := g.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, mf := range mfs {
		b.WriteString(mf.GetName() + " ")
	}
	return b.String()
}

func TestHeartbeat(t *testing.T) {
	var h Heartbeat
	if h.Fresh(time.Now(), time.Minute) {
		t.Error("never-beaten heartbeat is fresh")
	}
	h.Beat()
	if !h.Fresh(time.Now(), time.Minute) {
		t.Error("just-beaten heartbeat is stale")
	}
	if h.Fresh(time.Now().Add(2*time.Minute), time.Minute) {
		t.Error("old heartbeat is fresh")
	}
}

func counterValue(c prometheus.Counter) float64 {
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		return -1
	}
	return m.GetCounter().GetValue()
}

// The method label must not alias fasthttp's reusable request buffer: after
// the connection serves a second request the stored series would show the
// new method and a scrape fails with a duplicate-series error (found in the
// TAQ-13 load test: GET /metrics answered 500 once tablets posted records).
func TestFiberMethodLabelIsACopy(t *testing.T) {
	app := fiber.New()
	app.Use(Fiber())
	app.Post("/api/v1/aliasing/", func(c *fiber.Ctx) error { return c.SendStatus(201) })
	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.SetRequestURI("/api/v1/aliasing/")
	app.Handler()(ctx)
	ctx.Request.Header.SetMethod("GET") // reuses the same bytes, like the next request on the connection

	ch := make(chan prometheus.Metric, 100)
	HTTPRequests.Collect(ch)
	close(ch)
	found := false
	for m := range ch {
		var d dto.Metric
		if err := m.Write(&d); err != nil {
			t.Fatal(err)
		}
		labels := map[string]string{}
		for _, l := range d.GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}
		if labels["route"] == "/api/v1/aliasing/" {
			found = true
			if labels["method"] != "POST" {
				t.Errorf("method label = %q, want POST (aliases the request buffer)", labels["method"])
			}
		}
	}
	if !found {
		t.Fatal("series not recorded")
	}
}
