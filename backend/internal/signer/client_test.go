package signer

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/verdict"
)

const site = "11111111-2222-4333-8444-555555555555"

func TestClientOutcomes(t *testing.T) {
	var status atomic.Int32
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Query().Get("site_id") != site {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		switch status.Load() {
		case 200:
			_, _ = w.Write([]byte(`{"seq": 7}`))
		default:
			http.Error(w, "signer: head is lower than an already signed head", int(status.Load()))
		}
	}))
	defer srv.Close()
	now := time.Now()
	c := NewClient(srv.URL, time.Second)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	status.Store(409)
	if o := c.SignNow(ctx, site); o.Status != OutcomeRefused || o.Signed() || o.Reason != ReasonRefused || !strings.Contains(o.Detail, "lower") || strings.Contains(o.Reason, "lower") {
		t.Fatalf("refused: %+v (fixed reason, raw text only in Detail)", o)
	}
	// a refusal is remembered for FailWindow: no new request
	n0 := calls.Load()
	if o := c.SignNow(ctx, site); o.Status != OutcomeRefused || calls.Load() != n0 {
		t.Fatalf("remembered refusal: %+v, %d new calls", o, calls.Load()-n0)
	}
	now = now.Add(FailWindow + time.Second)
	status.Store(500)
	if o := c.SignNow(ctx, site); o.Status != OutcomeUnreachable || o.Reason != ReasonError || o.Signed() {
		t.Fatalf("server error: %+v", o)
	}
	// a failing signer is remembered for every site: the next export does not wait for it again
	n1 := calls.Load()
	if o := c.SignNow(ctx, "99999999-2222-4333-8444-555555555555"); o.Status != OutcomeUnreachable || calls.Load() != n1 {
		t.Fatalf("remembered outage: %+v, %d new calls", o, calls.Load()-n1)
	}
	now = now.Add(FailWindow + time.Second)
	status.Store(200)
	if o := c.SignNow(ctx, site); o.Status != OutcomeSigned || o.Seq != 7 || !o.Signed() {
		t.Fatalf("signed: %+v", o)
	}
	// within the window the head is reused: no second request
	n := calls.Load()
	now = now.Add(ReuseWindow / 2)
	if o := c.SignNow(ctx, site); o.Status != OutcomeReused || o.Seq != 7 || calls.Load() != n {
		t.Fatalf("reused: %+v, %d new calls", o, calls.Load()-n)
	}
	now = now.Add(ReuseWindow)
	if c.SignNow(ctx, site); calls.Load() != n+1 {
		t.Fatalf("after the window the signer is asked again")
	}
	if o := c.SignNow(ctx, "not-a-uuid"); o.Status != OutcomeRefused || o.Reason != ReasonError {
		t.Fatalf("bad site: %+v", o)
	}

	srv.Close()
	now = now.Add(time.Hour)
	if o := c.SignNow(ctx, site); o.Status != OutcomeUnreachable || o.Reason != ReasonUnreachable {
		t.Fatalf("down: %+v", o)
	}
}

func TestHighWaterLatest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	hw := &HighWater{loaded: true, heads: []SignedHead{
		{SiteID: "a", Seq: 1, SignedAt: t0},
		{SiteID: "b", Seq: 5, SignedAt: t0.Add(time.Minute)},
		{SiteID: "a", Seq: 2, SignedAt: t0.Add(2 * time.Minute)},
		{SiteID: "a", Seq: 3, SignedAt: t0.Add(4 * time.Minute)}, // after the cutoff: a falls back to seq 2
		{SiteID: "c", Seq: 9, SignedAt: t0.Add(5 * time.Minute)}, // c has nothing before the cutoff
	}}
	got := map[string]int64{}
	for _, h := range hw.Latest(t0.Add(2 * time.Minute)) {
		got[h.SiteID] = h.Seq
	}
	if len(got) != 2 || got["a"] != 2 || got["b"] != 5 {
		t.Errorf("Latest = %v, want a:2 b:5", got)
	}
}

func TestLatestHeadsRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	h := SignedHead{SiteID: site, Seq: 4, EntryHash: []byte{1, 2, 3}, SignedAt: now.Add(-time.Hour), Reason: ReasonHourly, KeyID: "k1", Signature: []byte{9, 8}}
	s := &Signer{Now: func() time.Time { return now }, State: &HighWater{loaded: true, heads: []SignedHead{
		h, {SiteID: site, Seq: 5, SignedAt: now.Add(-time.Second)}, // inside the grace window: left out
	}}}
	var ready atomic.Bool
	srv := httptest.NewServer(LatestHeadsHandler(s, time.Minute, ready.Load))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)

	if _, v := c.LatestHeads(context.Background()); v.Reason != verdict.HeadSource || !strings.Contains(v.Err.Error(), "503") {
		t.Fatalf("before ready: %+v, want a head_source error with HTTP 503", v)
	}
	ready.Store(true)
	got, v := c.LatestHeads(context.Background())
	if v.Outcome() != verdict.Valid {
		t.Fatal(v.Err)
	}
	if len(got) != 1 || got[0].Seq != 4 || got[0].KeyID != "k1" || string(got[0].EntryHash) != string(h.EntryHash) ||
		string(got[0].Signature) != string(h.Signature) || !got[0].SignedAt.Equal(h.SignedAt) || got[0].SiteID != site {
		t.Errorf("LatestHeads = %+v, want %+v", got, h)
	}
}

func TestLatestHeadsRejectsBadAnswers(t *testing.T) {
	good := `{"site_id":"` + site + `","seq":4,"entry_hash":"0102","signed_at":"2026-12-01T10:00:00Z","reason":"hourly","key_id":"k1","signature":"0908"}`
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"wrong format":   {200, `{"format":"garda-latest-heads/v2","heads":[]}`},
		"no format":      {200, `{"heads":[` + good + `]}`},
		"malformed head": {200, `{"format":"garda-latest-heads/v1","heads":[` + good + `,{"site_id":"` + site + `","seq":5,"entry_hash":"zz","signed_at":"2026-12-01T10:00:00Z"}]}`},
		"not json":       {200, `heads`},
		"non-200":        {500, `{"format":"garda-latest-heads/v1","heads":[]}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			got, v := NewClient(srv.URL, time.Second).LatestHeads(context.Background())
			if v.Reason != verdict.HeadSource || v.Err == nil {
				t.Fatalf("LatestHeads = %v, %+v; want a head_source error", got, v)
			}
			if strings.Contains(v.Err.Error(), "seq") || strings.Contains(v.Err.Error(), site) {
				t.Errorf("error names a seq or site: %v", v.Err)
			}
		})
	}
}

// A body past the 16 MiB read limit is refused, even when it is valid JSON.
func TestLatestHeadsRejectsOversizedAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"format":"garda-latest-heads/v1","heads":[`))
		_, _ = w.Write(bytes.Repeat([]byte(" "), 16<<20))
		_, _ = w.Write([]byte(`]}`))
	}))
	defer srv.Close()
	got, v := NewClient(srv.URL, 10*time.Second).LatestHeads(context.Background())
	if v.Reason != verdict.HeadSource || v.Err == nil || got != nil {
		t.Fatalf("LatestHeads = %v, %+v; want nil heads and a head_source error", got, v)
	}
}

// The grace cutoff is inclusive: a head signed exactly grace ago is served, one
// a second younger is not, and a site with only young heads is left out.
func TestLatestHeadsGraceWindow(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	grace := 3*time.Minute + 30*time.Second // 3*SIGNER_INTERVAL + 30s at a 1m interval
	cutoff := now.Add(-grace)
	const young = "22222222-2222-4333-8444-555555555555"
	s := &Signer{Now: func() time.Time { return now }, State: &HighWater{loaded: true, heads: []SignedHead{
		{SiteID: site, Seq: 1, SignedAt: cutoff.Add(-time.Hour)},
		{SiteID: site, Seq: 2, SignedAt: cutoff},
		{SiteID: site, Seq: 3, SignedAt: cutoff.Add(time.Second)},
		{SiteID: young, Seq: 1, SignedAt: cutoff.Add(time.Second)},
	}}}
	srv := httptest.NewServer(LatestHeadsHandler(s, grace, func() bool { return true }))
	defer srv.Close()
	got, v := NewClient(srv.URL, time.Second).LatestHeads(context.Background())
	if v.Outcome() != verdict.Valid {
		t.Fatal(v.Err)
	}
	if len(got) != 1 || got[0].SiteID != site || got[0].Seq != 2 || !got[0].SignedAt.Equal(cutoff) {
		t.Errorf("LatestHeads = %+v, want only %s seq 2 signed at %s", got, site, cutoff)
	}
}
