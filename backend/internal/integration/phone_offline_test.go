//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/service"
)

// TAQ-163 (D-196, D-201): the guard phone works offline. It reads its own
// guard's PIN hash for the offline PIN check, replays its outbox with client
// ids (insert-or-get), and uploads the damaged-QR photo after its scan.

// phoneUpload posts a checkpoint photo as the paired phone (multipart).
func (p *phoneEnv) phoneUpload(cookie, guardToken, kind, id string, data []byte) resp {
	p.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", kind)
	_ = mw.WriteField("id", id)
	fw, _ := mw.CreateFormFile("file", "photo.jpg")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Cookie", "__Host-garda_phone="+cookie)
	req.Header.Set("X-Garda-Client", "phone")
	if guardToken != "" {
		req.Header.Set("X-Guard-Token", guardToken)
	}
	res, err := p.app.Test(req, 30_000)
	if err != nil {
		p.t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	r := resp{status: res.StatusCode, raw: raw}
	_ = json.Unmarshal(raw, &r.body)
	return r
}

func hasFlag(r resp, flag string) bool {
	fl, _ := r.obj()["flags"].([]any)
	for _, f := range fl {
		if f == flag {
			return true
		}
	}
	return false
}

func newOfflinePhone(t *testing.T) (*phoneEnv, *fakeS3) {
	s3 := &fakeS3{objs: map[string]fakeObj{}}
	srv := httptest.NewServer(s3)
	t.Cleanup(srv.Close)
	return newPhoneEnv(t, func(c *config.Config) { c.MinioEndpoint = strings.TrimPrefix(srv.URL, "http://") }), s3
}

// The offline PIN check: the roster gives a phone only its own guard, with
// the bcrypt hash of the PIN the admin set.
func TestPhoneRosterOwnGuardOnly(t *testing.T) {
	p, _ := newOfflinePhone(t)
	other := p.expect(p.do("POST", "/api/v1/guards", p.admin, "", map[string]any{"name": "Other", "site_id": p.site}), 201, "guard").str("id")
	p.expect(p.do("PUT", "/api/v1/guards/"+other+"/pin", p.admin, "", map[string]any{"pin": "5937"}), 200, "set pin")
	cookie := p.pair(installA)

	r := p.expect(p.phone("GET", "/api/v1/device/roster", cookie, "", nil), 200, "roster")
	guards, _ := r.obj()["guards"].([]any)
	if len(guards) != 1 {
		t.Fatalf("roster of a phone = %s", r.raw)
	}
	g := guards[0].(map[string]any)
	hash, _ := g["pin_hash"].(string)
	if g["id"] != p.guard || hash == "" {
		t.Fatalf("roster entry = %v", g)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("4826")) != nil {
		t.Fatal("the roster hash does not accept the guard's PIN")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("0000")) == nil {
		t.Fatal("the roster hash accepts a wrong PIN")
	}
}

// Offline-unlocked records carry no guard token and are flagged
// guard_unverified; a replay with the same client id is answered 200 with the
// stored record and stores nothing twice; the damaged-QR photo goes after
// its scan, and a phone uploads checkpoint photos only.
func TestPhoneOutboxReplay(t *testing.T) {
	p, s3 := newOfflinePhone(t)
	cookie := p.pair(installA)
	tok := p.unlock(cookie)
	route := p.expect(p.do("POST", "/api/v1/patrol/routes", p.admin, "", map[string]any{
		"site_id": p.site, "name": "Keliling", "checkpoints": []map[string]any{
			{"name": "Gerbang", "qr_code": "OFF-GATE", "order_index": 0}, {"name": "Gudang", "qr_code": "OFF-WH", "order_index": 1}},
	}), 201, "route").obj()
	cps := route["checkpoints"].([]any)
	warehouse := cps[1].(map[string]any)["id"].(string)
	now := *p.clock

	sid := uuid.NewString()
	start := map[string]any{"id": sid, "route_id": route["id"], "started_at": rfc(now.Add(-30 * time.Minute))}
	s := p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, "", start), 201, "offline start")
	if s.str("id") != sid || !hasFlag(s, service.FlagGuardUnverified) {
		t.Fatalf("offline-unlocked start = %s", s.raw)
	}
	p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, "", start), 200, "replayed start")

	scanID := uuid.NewString()
	scan := map[string]any{"id": scanID, "qr_code": "OFF-GATE", "method": "qr", "scanned_at": rfc(now.Add(-20 * time.Minute))}
	if r := p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sid+"/scans", cookie, "", scan), 201, "offline scan"); !hasFlag(r, service.FlagGuardUnverified) {
		t.Fatalf("offline-unlocked scan not flagged: %s", r.raw)
	}
	if r := p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sid+"/scans", cookie, "", scan), 200, "replayed scan"); r.str("id") != scanID {
		t.Fatalf("replay answered another record: %s", r.raw)
	}

	// The damaged-QR photo: the manual scan names the photo key, the photo follows.
	photo := uuid.NewString()
	key := service.ObjectKey(p.site, "checkpoint", photo, "jpg")
	manual := map[string]any{"id": uuid.NewString(), "checkpoint_id": warehouse, "method": "manual", "photo_object_key": key, "scanned_at": rfc(now.Add(-10 * time.Minute))}
	if r := p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sid+"/scans", cookie, tok, manual), 201, "manual scan"); hasFlag(r, service.FlagGuardUnverified) {
		t.Fatalf("a scan with the guard token is flagged: %s", r.raw)
	}
	img := jpegWithGPS(t, 20)
	p.expect(p.phoneUpload(cookie, tok, "checkpoint", photo, img), 201, "photo after its scan")
	p.expect(p.phoneUpload(cookie, tok, "checkpoint", photo, img), 200, "replayed photo")
	if _, ok := s3.objs["/photos/"+key]; !ok {
		t.Fatal("the checkpoint photo is not stored under the scan's key")
	}
	p.wantCode(p.phoneUpload(cookie, tok, "selfie", uuid.NewString(), img), 403, "phone_not_allowed", "a selfie from a phone")

	if n := p.count(`SELECT count(*) FROM checkpoint_scans WHERE session_id = $1`, sid); n != 2 {
		t.Fatalf("%d scans stored, want 2 (replays stored nothing)", n)
	}
	if n := p.count(`SELECT count(*) FROM patrol_sessions WHERE id = $1`, sid); n != 1 {
		t.Fatalf("%d sessions stored", n)
	}
}

// Revoked mid-shift with a queued damaged-QR photo: the photo of a scan the
// grace rule accepted still goes through; any other photo, and a record
// older than D-006's 7-day window, gets 401 phone_revoked or is refused.
func TestRevokedPhoneOutboxGrace(t *testing.T) {
	p, s3 := newOfflinePhone(t)
	cookie := p.pair(installA)
	route := p.expect(p.do("POST", "/api/v1/patrol/routes", p.admin, "", map[string]any{
		"site_id": p.site, "name": "Keliling", "checkpoints": []map[string]any{{"name": "Gerbang", "qr_code": "REV-GATE", "order_index": 0}},
	}), 201, "route").obj()
	gate := route["checkpoints"].([]any)[0].(map[string]any)["id"].(string)
	now := *p.clock
	sid := uuid.NewString()
	p.expect(p.phone("POST", "/api/v1/patrol/sessions", cookie, "", map[string]any{"id": sid, "route_id": route["id"], "started_at": rfc(now.Add(-time.Hour))}), 201, "start")
	id := p.expect(p.do("GET", "/api/v1/guards/"+p.guard+"/phones", p.admin, "", nil), 200, "phones").list()[0].(map[string]any)["id"].(string)
	p.expect(p.do("DELETE", "/api/v1/guard-phones/"+id, p.admin, "", nil), 204, "revoke")

	img := jpegWithGPS(t, 30)
	stray := uuid.NewString()
	p.wantCode(p.phoneUpload(cookie, "", "checkpoint", stray, img), 401, "phone_revoked", "a photo no accepted scan names")

	photo := uuid.NewString()
	key := service.ObjectKey(p.site, "checkpoint", photo, "jpg")
	manual := map[string]any{"id": uuid.NewString(), "checkpoint_id": gate, "method": "manual", "photo_object_key": key, "scanned_at": rfc(now.Add(-30 * time.Minute))}
	if r := p.expect(p.phone("POST", "/api/v1/patrol/sessions/"+sid+"/scans", cookie, "", manual), 201, "queued manual scan"); !hasFlag(r, service.FlagDeviceRevokedLater) {
		t.Fatalf("queued manual scan not flagged: %s", r.raw)
	}
	p.expect(p.phoneUpload(cookie, "", "checkpoint", photo, img), 201, "its photo after the revoke")
	if _, ok := s3.objs["/photos/"+key]; !ok {
		t.Fatal("the queued photo was not stored")
	}
	if _, ok := s3.objs["/photos/"+service.ObjectKey(p.site, "checkpoint", stray, "jpg")]; ok {
		t.Fatal("a stray photo from a revoked phone was stored")
	}

	// Before the revocation but outside D-006's 7-day window: refused.
	old := map[string]any{"id": uuid.NewString(), "route_id": route["id"], "started_at": rfc(now.Add(-8 * 24 * time.Hour))}
	if r := p.phone("POST", "/api/v1/patrol/sessions", cookie, "", old); r.status < 400 {
		t.Fatalf("a record older than 7 days from a revoked phone: %d %s", r.status, r.raw)
	}
}
