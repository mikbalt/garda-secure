//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/config"
)

// The brand of a client company (TAQ-26, D-140).

func (e *env) putBrand(token, client string, fields map[string]string, logo []byte) resp {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if logo != nil {
		fw, _ := mw.CreateFormFile("logo", "logo.png")
		_, _ = fw.Write(logo)
	}
	_ = mw.Close()
	req := httptest.NewRequest("PUT", "/api/v1/clients/"+client+"/brand", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := e.app.Test(req, 30_000)
	if err != nil {
		e.t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	r := resp{status: res.StatusCode, raw: raw}
	_ = json.Unmarshal(raw, &r.body)
	return r
}

// transparentPNG is a logo as most are: a mark on a transparent ground.
func transparentPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 60, 20))
	img.Set(30, 10, color.NRGBA{200, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// hasLogo reports whether a PDF embeds an image; none of these reports has another.
func hasLogo(pdf []byte) bool { return bytes.Contains(pdf, []byte("/Subtype /Image")) }

func brandEnv(t *testing.T, opts ...func(*config.Config)) (*env, *fakeS3) {
	s3 := &fakeS3{objs: map[string]fakeObj{}}
	srv := httptest.NewServer(s3)
	t.Cleanup(srv.Close)
	opts = append(opts, func(c *config.Config) { c.MinioEndpoint = strings.TrimPrefix(srv.URL, "http://") })
	return clientsEnv(t, opts...), s3
}

func reportPaths(tn *tenant) map[string]string {
	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	return map[string]string{
		"table":      "/api/v1/reports/incidents?format=pdf&site_id=" + tn.site,
		"incident":   "/api/v1/incidents/" + tn.incident + "/pdf",
		"proof pack": "/api/v1/sites/" + tn.site + "/proof-pack?month=" + today[:7],
	}
}

func TestClientBrand(t *testing.T) {
	e, s3 := brandEnv(t)
	run := uuid.NewString()[:8]
	adminV, adminD := e.web(realmV, "br-v", "admin"), e.web(realmD, "br-d", "admin")
	shared, dedicated := e.newClient(adminV, "Shared "+run, ""), e.newClient(adminV, "Dedicated "+run, realmD)
	inVendor, inOwn := e.newTenant(realmV, adminV, "br-v-"+run), e.newTenant(realmD, adminD, "br-d-"+run)
	e.expect(e.setClient(adminV, inVendor.site, shared), 200, "group")
	// A client user of the vendor realm, and a reader in the client's own realm.
	bySharedClaim := e.claims(realmV, "br-bound", bound([]string{shared}, []string{"by-client"}), "client-readonly")
	byOwnRealm := e.web(realmD, "br-reader", "client-readonly")
	me := func(tok string) map[string]any {
		return e.expect(e.do("GET", "/api/v1/me", tok, "", nil), 200, "me").obj()
	}

	if m := me(bySharedClaim); m["branding_enabled"] != true || m["brand"] != nil {
		t.Fatalf("me before a brand is set = %v", m)
	}
	for name, path := range reportPaths(inVendor) {
		if r := e.expect(e.do("GET", path, adminV, "", nil), 200, name); hasLogo(r.raw) {
			t.Errorf("%s has a logo before a brand is set", name)
		}
	}

	e.t = t
	for what, c := range map[string]struct {
		fields map[string]string
		logo   []byte
		code   string
	}{
		"colour name":   {map[string]string{"brand_primary_hex": "red"}, nil, "invalid_brand_color"},
		"short colour":  {map[string]string{"brand_primary_hex": "#abc"}, nil, "invalid_brand_color"},
		"two lines":     {map[string]string{"brand_primary_hex": "#112233\n#445566"}, nil, "invalid_brand_color"},
		"long name":     {map[string]string{"brand_name": strings.Repeat("x", 81)}, nil, "field_too_long"},
		"svg":           {nil, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`), "invalid_file_type"},
		"corrupt image": {nil, transparentPNG(t)[:40], "invalid_image"},
		"over 1 MB":     {nil, append(transparentPNG(t), make([]byte, 1<<20)...), "file_too_large"},
	} {
		e.wantCode(e.putBrand(adminV, shared, c.fields, c.logo), 400, c.code, what)
	}
	e.wantCode(e.do("PUT", "/api/v1/clients/"+shared+"/brand", adminV, "", map[string]any{"brand_name": "x"}), 400, "invalid_body", "JSON body")
	e.wantCode(e.putBrand(e.webSites(realmV, "br-lim", []string{inVendor.site}, "admin"), shared, nil, nil), 403, "vendor_admin_required", "site-limited admin")
	e.wantCode(e.putBrand(adminD, dedicated, nil, nil), 403, "vendor_admin_required", "admin of the client's realm")
	e.expect(e.putBrand(bySharedClaim, shared, nil, nil), 403, "client user")
	e.expect(e.putBrand(adminV, uuid.NewString(), nil, nil), 404, "unknown client")
	logos := func() map[string]fakeObj { // the tenants' photos are in the same store
		s3.mu.Lock()
		defer s3.mu.Unlock()
		out := map[string]fakeObj{}
		for path, o := range s3.objs {
			if strings.HasPrefix(path, "/photos/clients/") {
				out[path] = o
			}
		}
		return out
	}
	if n := len(logos()); n != 0 {
		t.Fatalf("a refused call stored %d logos", n)
	}

	set := e.expect(e.putBrand(adminV, shared, map[string]string{"brand_name": " Acme ", "brand_primary_hex": "#1a2B3c"}, transparentPNG(t)), 200, "set").obj()
	if set["brand_name"] != "Acme" || set["brand_primary_hex"] != "#1a2B3c" || set["brand_logo_url"] == nil {
		t.Fatalf("set = %v", set)
	}
	stored := logos()
	if len(stored) != 1 {
		t.Fatalf("%d logos stored", len(stored))
	}
	for path, o := range stored {
		if !strings.HasPrefix(path, "/photos/clients/"+shared+"/logo/") {
			t.Errorf("logo stored as %s", path)
		}
		img, err := jpeg.Decode(bytes.NewReader(o.body))
		if err != nil {
			t.Fatal(err)
		}
		if r, g, b, _ := img.At(0, 0).RGBA(); r < 0xf000 || g < 0xf000 || b < 0xf000 {
			t.Errorf("transparent ground became %x %x %x, want white", r, g, b)
		}
	}
	e.expect(e.putBrand(adminV, dedicated, map[string]string{"brand_primary_hex": "#00ff00"}, nil), 200, "set dedicated")

	if b, _ := me(bySharedClaim)["brand"].(map[string]any); b["name"] != "Acme" || b["primary_hex"] != "#1a2B3c" || b["logo_url"] == "" {
		t.Errorf("bound client user's brand = %v", b)
	}
	// Without a brand name the client's own name is used.
	if b, _ := me(byOwnRealm)["brand"].(map[string]any); b["name"] != "Dedicated "+run || b["primary_hex"] != "#00ff00" {
		t.Errorf("own-realm reader's brand = %v", b)
	}
	for who, tok := range map[string]string{"vendor admin": adminV, "client's own admin": adminD} {
		if b := me(tok)["brand"]; b != nil {
			t.Errorf("%s sees the brand %v", who, b)
		}
	}
	for name, path := range reportPaths(inVendor) {
		if r := e.expect(e.do("GET", path, adminV, "", nil), 200, name); !hasLogo(r.raw) {
			t.Errorf("%s has no logo", name)
		}
	}
	// Another client's report never carries it.
	if r := e.expect(e.do("GET", reportPaths(inOwn)["table"], adminV, "", nil), 200, "other client"); hasLogo(r.raw) {
		t.Error("another client's report has the logo")
	}

	// Changing the texts keeps the logo; a logo that is gone does not stop a report.
	e.expect(e.putBrand(adminV, shared, map[string]string{"brand_name": "Acme 2"}, nil), 200, "rename")
	if r := e.expect(e.do("GET", reportPaths(inVendor)["table"], adminV, "", nil), 200, "renamed"); !hasLogo(r.raw) {
		t.Error("changing the name dropped the logo")
	}
	s3.mu.Lock()
	kept := s3.objs
	s3.objs = map[string]fakeObj{}
	s3.mu.Unlock()
	if r := e.expect(e.do("GET", reportPaths(inVendor)["incident"], adminV, "", nil), 200, "logo gone"); hasLogo(r.raw) {
		t.Error("a missing logo was drawn")
	}
	s3.mu.Lock()
	s3.objs = kept
	s3.mu.Unlock()
	e.expect(e.putBrand(adminV, shared, map[string]string{"remove_logo": "true"}, nil), 200, "remove")
	if b := me(bySharedClaim)["brand"]; b != nil || len(s3.deleted) != 1 {
		t.Errorf("after removal: brand %v, deleted %v", b, s3.deleted)
	}
}

// A single-tenant install has no branding, also with brands left in the
// database from when VENDOR_REALM was set.
func TestClientBrandIsOffWithoutAVendorRealm(t *testing.T) {
	on, s3 := brandEnv(t)
	adminV, adminD := on.web(realmV, "bo-v", "admin"), on.web(realmD, "bo-d", "admin")
	client := on.newClient(adminV, "Off "+uuid.NewString()[:8], realmD)
	tn := on.newTenant(realmD, adminD, "bo-"+uuid.NewString()[:8])
	on.expect(on.putBrand(adminV, client, map[string]string{"brand_name": "Acme"}, transparentPNG(t)), 200, "set")
	if r := on.expect(on.do("GET", reportPaths(tn)["table"], adminD, "", nil), 200, "branded"); !hasLogo(r.raw) {
		t.Fatal("no logo with VENDOR_REALM set")
	}

	srv := httptest.NewServer(s3)
	defer srv.Close()
	off := newEnv(t, func(c *config.Config) { c.MinioEndpoint = strings.TrimPrefix(srv.URL, "http://") })
	admin := off.web(realmD, "bo-d", "admin")
	off.expect(off.putBrand(off.web(realmV, "bo-v", "admin"), client, map[string]string{"brand_name": "x"}, nil), 404, "settings endpoint")
	for who, tok := range map[string]string{"admin": admin, "client user": off.web(realmD, "bo-r", "client-readonly")} {
		if m := off.expect(off.do("GET", "/api/v1/me", tok, "", nil), 200, "me").obj(); m["branding_enabled"] != false || m["brand"] != nil {
			t.Errorf("%s: me = %v", who, m)
		}
	}
	for name, path := range reportPaths(tn) {
		if r := off.expect(off.do("GET", path, admin, "", nil), 200, name); hasLogo(r.raw) {
			t.Errorf("%s is branded", name)
		}
	}
}
