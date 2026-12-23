//go:build integration

package integration

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/fieldauth"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/notification"
)

// QR sticker sheet per site (TAQ-160, TAQ-150, D-193).
func TestQRStickers(t *testing.T) {
	e := newEnv(t)
	admin := e.web(realm4, "qs-admin", "admin")
	site := e.expect(e.do("POST", "/api/v1/sites", admin, "", map[string]any{"name": "Gudang Stiker", "timezone": "Asia/Jakarta"}), 201, "site").str("id")
	route := func(name string, active bool, cps ...string) {
		t.Helper()
		var list []map[string]any
		for i, n := range cps {
			list = append(list, map[string]any{"name": n, "order_index": i})
		}
		e.expect(e.do("POST", "/api/v1/patrol/routes", admin, "", map[string]any{"site_id": site, "name": name, "active": active, "checkpoints": list}), 201, name)
	}
	route("Rute Barat", true, "Pos Gerbang", "Pintu Darurat")
	route("Rute Timur", true, "Parkir Motor")
	route("Rute Lama", false, "Gudang Bekas")
	url := "/api/v1/sites/" + site + "/qr-stickers"

	before := time.Now()
	code, hdr, body := e.raw("GET", url, admin, nil)
	if code != 200 || hdr.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatalf("stickers: %d %s %.120s", code, hdr.Get("Content-Type"), body)
	}
	if !strings.Contains(hdr.Get("Content-Disposition"), "attachment") || hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers: %v", hdr)
	}
	text := pdfText(t, body)
	// Grouped by route: each route's heading comes before its own checkpoints.
	order := []string{"RuteBarat", "PosGerbang", "PintuDarurat", "RuteTimur", "ParkirMotor"}
	at := -1
	for _, w := range order {
		i := strings.Index(text, w)
		if i <= at {
			t.Fatalf("%q missing or out of order (at %d after %d) in %s", w, i, at, text)
		}
		at = i
	}
	// Only active routes' checkpoints.
	if strings.Contains(text, "GudangBekas") || strings.Contains(text, "RuteLama") {
		t.Errorf("inactive route printed: %s", text)
	}
	// The expiry the backend signs (now + QR_WINDOW), in the site's zone, on every sticker.
	tz := &model.Site{Timezone: "Asia/Jakarta"}
	want := func(at time.Time) string {
		return strings.ReplaceAll("Berlaku sampai "+notification.FormatDate(at.Add(fieldauth.DefaultQRWindow), tz), " ", "")
	}
	n := strings.Count(text, want(before))
	if n == 0 {
		n = strings.Count(text, want(time.Now()))
	}
	if n != 3 {
		t.Errorf("expiry %q on %d stickers, want 3: %s", want(before), n, text)
	}

	for role, want := range map[string]int{"supervisor": 200, "hr": 403, "client-readonly": 403, "platform-admin": 403, "device": 403} {
		if r := e.do("GET", url, e.web(realm4, "qs-"+role, role), "", nil); r.status != want {
			t.Errorf("%s: status %d, want %d", role, r.status, want)
		}
	}
	if r := e.do("GET", url, "", "", nil); r.status != 401 {
		t.Errorf("no token: %d", r.status)
	}
	if r := e.do("GET", url, e.web(realm1, "qs-other-admin", "admin"), "", nil); r.status != 404 {
		t.Errorf("another realm's admin: %d, want 404", r.status)
	}
}
