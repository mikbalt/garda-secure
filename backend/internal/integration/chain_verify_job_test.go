//go:build integration

package integration

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/jobs"
	"github.com/securepatrol/backend/internal/metrics"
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
	got := map[string]float64{} // "metric realm" -> value
	for _, f := range families {
		for _, m := range f.GetMetric() {
			l := m.GetLabel()
			if len(l) != 1 || l[0].GetName() != "realm" {
				t.Fatalf("%s has labels %v, want realm only", f.GetName(), l)
			}
			got[f.GetName()+" "+l[0].GetValue()] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	for key, want := range map[string]float64{
		"sp_chain_verify_runs_total cv-good": 1, "sp_chain_verify_runs_total cv-bad": 1, "sp_chain_verify_runs_total cv-fresh": 1,
		"sp_chain_break_detected cv-good": 0, "sp_chain_break_detected cv-bad": 1, "sp_chain_break_detected cv-fresh": 0,
	} {
		if v, ok := got[key]; !ok || v != want {
			t.Errorf("%s = %v (present %v), want %v", key, v, ok, want)
		}
	}
	if got["sp_chain_last_verified_timestamp_seconds cv-good"] <= 0 {
		t.Error("last verified not set for the intact realm")
	}
	for _, realm := range []string{"cv-bad", "cv-fresh"} {
		if _, ok := got["sp_chain_last_verified_timestamp_seconds "+realm]; ok {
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
