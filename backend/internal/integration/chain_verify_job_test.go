//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/jobs"
	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/signer"
)

// The hourly chain_verify job on real chains: a signed intact site, a signed
// site whose past was rewritten and re-chained, and a site the signer has not
// signed yet, each in its own realm.
func TestChainVerifyJobReportsBreaksByRealmOnly(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	sg, _ := newSigner(t)
	inRealm := func(site, realm string) {
		if _, err := pool.Exec(ctx, `UPDATE sites SET keycloak_realm = $2 WHERE id = $1`, site, realm); err != nil {
			t.Fatal(err)
		}
	}
	good, _ := seedChain(t, pool, "cv good")
	bad, inc := seedChain(t, pool, "cv bad")
	fresh, _ := seedChain(t, pool, "cv fresh")
	for _, s := range []chainSite{good, bad} {
		if _, err := sg.SignSite(ctx, s.site, "hourly"); err != nil {
			t.Fatal(err)
		}
	}
	rewriteAndRechain(t, pool, bad.site, inc)
	inRealm(good.site, "cv-good")
	inRealm(bad.site, "cv-bad")
	inRealm(fresh.site, "cv-fresh")

	var logs bytes.Buffer
	// Other tests leave broken sites in other realms; only these three realms are asserted.
	_ = jobs.NewScheduler(pool, nil, nil, nil, &config.Config{}, zerolog.New(&logs)).VerifyChains(ctx)

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.ChainVerifyRuns, metrics.ChainBreakDetected, metrics.ChainLastVerified)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	// Label names per metric (Gather sorts them); source and result are closed enums.
	wantLabels := map[string]string{
		"sp_chain_verify_runs_total":               "realm,result,source",
		"sp_chain_break_detected":                  "realm",
		"sp_chain_last_verified_timestamp_seconds": "realm",
	}
	results := map[string]bool{"valid": true, "unproven": true, "broken": true, "error": true}
	// No label value may look like chain content: a uuid (site, guard, record), a hex hash or a bare seq.
	content := regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-|^[0-9a-f]{16,}$|^[0-9]+$`)
	got := map[string]float64{} // "metric label=value ..." -> value
	for _, f := range families {
		for _, m := range f.GetMetric() {
			var names []string
			key := f.GetName()
			for _, l := range m.GetLabel() {
				names = append(names, l.GetName())
				key += " " + l.GetName() + "=" + l.GetValue()
				if content.MatchString(l.GetValue()) ||
					(l.GetName() == "source" && l.GetValue() != "scheduled") ||
					(l.GetName() == "result" && !results[l.GetValue()]) {
					t.Errorf("%s: label %s=%q is not allowed", f.GetName(), l.GetName(), l.GetValue())
				}
			}
			if n := strings.Join(names, ","); n != wantLabels[f.GetName()] {
				t.Fatalf("%s has labels %s, want %s", f.GetName(), n, wantLabels[f.GetName()])
			}
			got[key] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	for key, want := range map[string]float64{
		"sp_chain_verify_runs_total realm=cv-good result=valid source=scheduled":     1,
		"sp_chain_verify_runs_total realm=cv-bad result=broken source=scheduled":     1,
		"sp_chain_verify_runs_total realm=cv-fresh result=unproven source=scheduled": 1,
		"sp_chain_break_detected realm=cv-good":                                      0, "sp_chain_break_detected realm=cv-bad": 1, "sp_chain_break_detected realm=cv-fresh": 0,
	} {
		if v, ok := got[key]; !ok || v != want {
			t.Errorf("%s = %v (present %v), want %v", key, v, ok, want)
		}
	}
	if got["sp_chain_last_verified_timestamp_seconds realm=cv-good"] <= 0 {
		t.Error("last verified not set for the intact realm")
	}
	for _, realm := range []string{"cv-bad", "cv-fresh"} {
		if _, ok := got["sp_chain_last_verified_timestamp_seconds realm="+realm]; ok {
			t.Errorf("last verified set for %s, which did not verify", realm)
		}
	}
	out := logs.String()
	if !strings.Contains(out, `"realm":"cv-bad"`) {
		t.Errorf("no break log for realm cv-bad: %s", out)
	}
	for _, id := range []string{good.site, bad.site, fresh.site} {
		if strings.Contains(out, id) {
			t.Errorf("site id %s in the job log: %s", id, out)
		}
	}
}

// TAQ-71: a site the signer has not signed yet whose chain is also broken
// (a record edited in place) is broken, not unproven: the missing signed head
// must not hide the hash break.
func TestChainVerifyJobBreakOnUnsignedSiteIsBroken(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, inc := seedChain(t, pool, "cv unsigned tampered")
	if _, err := pool.Exec(ctx, `UPDATE incidents SET description = 'nothing happened' WHERE id = $1`, inc); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sites SET keycloak_realm = 'cv-unsigned-tampered' WHERE id = $1`, s.site); err != nil {
		t.Fatal(err)
	}
	_ = jobs.NewScheduler(pool, nil, nil, nil, &config.Config{}, zerolog.Nop()).VerifyChains(ctx)

	got := chainMetrics(t, "cv-unsigned-tampered")
	if got["runs broken"] != 1 || got["runs unproven"] != 0 || got["break"] != 1 {
		t.Errorf("tampered unsigned site: %v, want runs broken=1, unproven=0, break=1", got)
	}
}

// TAQ-71: an untampered site with no signed head yet is unproven and raises no break.
func TestChainVerifyJobUnsignedIntactSiteIsUnproven(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _ := seedChain(t, pool, "cv unsigned intact")
	if _, err := pool.Exec(ctx, `UPDATE sites SET keycloak_realm = 'cv-unsigned-intact' WHERE id = $1`, s.site); err != nil {
		t.Fatal(err)
	}
	_ = jobs.NewScheduler(pool, nil, nil, nil, &config.Config{}, zerolog.Nop()).VerifyChains(ctx)

	got := chainMetrics(t, "cv-unsigned-intact")
	if got["runs unproven"] != 1 || got["runs broken"] != 0 || got["break"] != 0 {
		t.Errorf("intact unsigned site: %v, want runs unproven=1, broken=0, break=0", got)
	}
}

// TAQ-118: the owner deletes every signed_heads row of an intact, signed site.
// Without the signer's record the job can only call it unproven; with the record
// (GET /heads/latest) it is a break.
func TestChainVerifyJobTreatsDeletedSignedHeadsAsBreak(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _, _ := newStateSigner(t)
	wiped, _ := seedChain(t, pool, "cv wiped")
	kept, _ := seedChain(t, pool, "cv kept")
	for site, realm := range map[string]string{wiped.site: "cv-wiped", kept.site: "cv-kept"} {
		if _, err := pool.Exec(ctx, `UPDATE sites SET keycloak_realm = $2 WHERE id = $1`, site, realm); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SignSite(ctx, site, "hourly"); err != nil {
			t.Fatal(err)
		}
	}
	wipeSignedHeads(t, pool, wiped.site)
	srv := httptest.NewServer(signer.LatestHeadsHandler(s, 0, func() bool { return true }))
	t.Cleanup(srv.Close)

	// Other tests share the global metrics: assert deltas.
	sch := jobs.NewScheduler(pool, nil, nil, nil, &config.Config{}, zerolog.Nop())
	before := chainMetrics(t, "cv-wiped")
	_ = sch.VerifyChains(ctx)
	gap := chainMetrics(t, "cv-wiped")
	if gap["runs unproven"]-before["runs unproven"] != 1 || gap["runs broken"] != before["runs broken"] {
		t.Fatalf("without a head source: %v -> %v, want unproven +1 (the old gap)", before, gap)
	}

	sch.UseHeadSource(signer.NewClient(srv.URL, 5*time.Second))
	keptBefore := chainMetrics(t, "cv-kept")
	_ = sch.VerifyChains(ctx)
	got := chainMetrics(t, "cv-wiped")
	if got["runs broken"]-gap["runs broken"] != 1 || got["runs unproven"] != gap["runs unproven"] || got["break"] != 1 {
		t.Errorf("with the signer's record: %v -> %v, want broken +1, unproven +0, break=1", gap, got)
	}
	keptGot := chainMetrics(t, "cv-kept")
	if keptGot["runs valid"]-keptBefore["runs valid"] != 1 || keptGot["break"] != 0 {
		t.Errorf("intact site: %v -> %v, want valid +1, break=0", keptBefore, keptGot)
	}
}

// TAQ-118: the signer is configured but unreachable. A proven break is still
// broken; an intact site is an error, keeps its break gauge and is not marked verified.
func TestChainVerifyJobSignerUnreachable(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	sg, _ := newSigner(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // nothing listens there now
	good, _ := seedChain(t, pool, "cv nosigner")
	bad, inc := seedChain(t, pool, "cv nosigner bad")
	for site, realm := range map[string]string{good.site: "cv-nosigner", bad.site: "cv-nosigner-bad"} {
		if _, err := pool.Exec(ctx, `UPDATE sites SET keycloak_realm = $2 WHERE id = $1`, site, realm); err != nil {
			t.Fatal(err)
		}
		if _, err := sg.SignSite(ctx, site, "hourly"); err != nil {
			t.Fatal(err)
		}
	}
	rewriteAndRechain(t, pool, bad.site, inc)
	metrics.ChainBreakDetected.WithLabelValues("cv-nosigner").Set(1) // a break seen in an earlier run
	metrics.ChainLastVerified.WithLabelValues("cv-nosigner").Set(12345)

	// Other tests share the global metrics: assert deltas.
	goodBefore, badBefore := chainMetrics(t, "cv-nosigner"), chainMetrics(t, "cv-nosigner-bad")
	sch := jobs.NewScheduler(pool, nil, nil, nil, &config.Config{}, zerolog.Nop())
	sch.UseHeadSource(signer.NewClient("http://"+addr, time.Second))
	runErr := sch.VerifyChains(ctx)
	var urlErr *url.Error
	if runErr == nil || !strings.Contains(runErr.Error(), "signer record: ") || !errors.As(runErr, &urlErr) {
		t.Fatalf("VerifyChains err = %v, want it to wrap the signer record's connection error", runErr)
	}
	goodGot, badGot := chainMetrics(t, "cv-nosigner"), chainMetrics(t, "cv-nosigner-bad")
	if goodGot["runs error"]-goodBefore["runs error"] != 1 || goodGot["runs valid"] != goodBefore["runs valid"] ||
		goodGot["break"] != 1 || goodGot["verified"] != 12345 {
		t.Errorf("intact site: %v -> %v, want error +1, valid +0, break kept at 1, verified kept at 12345", goodBefore, goodGot)
	}
	if badGot["runs broken"]-badBefore["runs broken"] != 1 || badGot["runs error"] != badBefore["runs error"] || badGot["break"] != 1 {
		t.Errorf("rewritten site: %v -> %v, want broken +1, error +0, break=1", badBefore, badGot)
	}
}

// chainMetrics returns one realm's chain_verify counters ("runs <result>"), break gauge ("break")
// and last-verified time ("verified").
func chainMetrics(t *testing.T, realm string) map[string]float64 {
	t.Helper()
	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.ChainVerifyRuns, metrics.ChainBreakDetected, metrics.ChainLastVerified)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["realm"] != realm {
				continue
			}
			switch f.GetName() {
			case "sp_chain_verify_runs_total":
				got["runs "+labels["result"]] += m.GetCounter().GetValue()
			case "sp_chain_break_detected":
				got["break"] = m.GetGauge().GetValue()
			case "sp_chain_last_verified_timestamp_seconds":
				got["verified"] = m.GetGauge().GetValue()
			}
		}
	}
	return got
}
