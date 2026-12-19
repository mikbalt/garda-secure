package jobs

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/signer"
)

func TestVerifyChainsSetsRealmOnlyMetrics(t *testing.T) {
	const tamperedID, unsignedID, downID = "11111111-0000-0000-0000-00000000dead", "22222222-0000-0000-0000-000000000000", "33333333-0000-0000-0000-000000000000"
	realm := func(r string) *string { return &r }
	sites := []model.Site{
		{ID: "a1", KeycloakRealm: realm("acme")}, {ID: "a2", KeycloakRealm: realm("acme")},
		{ID: tamperedID, KeycloakRealm: realm("globex")}, {ID: "g2", KeycloakRealm: realm("globex")},
		{ID: unsignedID, KeycloakRealm: realm("initech")},
		{ID: downID, KeycloakRealm: realm("umbrella")},
		{ID: "n1"}, // vendor site without a realm
	}
	orig := verifyChain
	t.Cleanup(func() { verifyChain = orig })
	verifyChain = func(_ context.Context, _ repository.DBTX, site string, _ []string, _ signer.VerifyOptions) (*repository.ChainBreak, error) {
		switch site {
		case tamperedID:
			return &repository.ChainBreak{Seq: 4242, Reason: "entry_hash mismatch deadbeef"}, nil
		case unsignedID:
			return &repository.ChainBreak{Seq: 1, Reason: "signed head " + signer.StatusUnsigned + ": no signed head"}, nil
		case downID:
			return nil, errors.New("db down")
		}
		return nil, nil
	}
	metrics.ChainVerifyRuns.Reset()
	metrics.ChainBreakDetected.Reset()
	metrics.ChainLastVerified.Reset()

	var logs bytes.Buffer
	s := &Scheduler{log: zerolog.New(&logs)}
	runErr := s.verifySites(context.Background(), sites)
	if runErr == nil || !strings.Contains(runErr.Error(), "1/7") {
		t.Fatalf("err = %v, want 1/7 sites could not be checked", runErr)
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.ChainVerifyRuns, metrics.ChainBreakDetected, metrics.ChainLastVerified)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]float64{} // metric -> realm -> value
	for _, f := range families {
		got[f.GetName()] = map[string]float64{}
		for _, m := range f.GetMetric() {
			l := m.GetLabel()
			if len(l) != 1 || l[0].GetName() != "realm" {
				t.Errorf("%s has labels %v, want realm only", f.GetName(), l)
				continue
			}
			v := m.GetGauge().GetValue() + m.GetCounter().GetValue()
			got[f.GetName()][l[0].GetValue()] = v
		}
	}
	want := func(metric string, exp map[string]float64) {
		t.Helper()
		if len(got[metric]) != len(exp) {
			t.Errorf("%s = %v, want realms %v", metric, got[metric], exp)
		}
		for r, v := range exp {
			if g, ok := got[metric][r]; !ok || g != v {
				t.Errorf("%s{realm=%s} = %v (present %v), want %v", metric, r, g, ok, v)
			}
		}
	}
	want("sp_chain_verify_runs_total", map[string]float64{"acme": 2, "globex": 2, "initech": 1, "umbrella": 1, "none": 1})
	// umbrella could not be checked: no break value is claimed for it.
	want("sp_chain_break_detected", map[string]float64{"acme": 0, "globex": 1, "initech": 0, "none": 0})
	// Only realms whose every site held get a last-verified time.
	if lv := got["sp_chain_last_verified_timestamp_seconds"]; len(lv) != 2 || lv["acme"] <= 0 || lv["none"] <= 0 {
		t.Errorf("last_verified = %v, want only acme and none, set", lv)
	}

	out := logs.String()
	if !strings.Contains(out, `"realm":"globex"`) {
		t.Errorf("no break log for realm globex: %s", out)
	}
	for _, leak := range []string{tamperedID, "4242", "deadbeef", "mismatch"} {
		if strings.Contains(out, leak) || strings.Contains(runErr.Error(), leak) {
			t.Errorf("chain content %q leaked into the log or error: %s / %v", leak, out, runErr)
		}
	}
}
