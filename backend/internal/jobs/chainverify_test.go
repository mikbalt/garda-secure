package jobs

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/signer"
	"github.com/securepatrol/backend/internal/verdict"
)

func TestVerifyChainsSetsChainMetrics(t *testing.T) {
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
	verifyChain = func(_ context.Context, _ repository.DBTX, site string, _ []string, _ signer.VerifyOptions) verdict.Verdict {
		switch site {
		case tamperedID:
			return verdict.Verdict{Reason: verdict.Chain, Seq: 4242, Detail: "entry_hash mismatch deadbeef"}
		case unsignedID:
			return verdict.Verdict{Reason: verdict.Unsigned, Seq: 1, Detail: "chain has 3 entries and no signed head"}
		case downID:
			return verdict.Verdict{Reason: verdict.Check, Err: errors.New("db down")}
		}
		return verdict.Verdict{}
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
	// Every label is a closed enum: realm names and fixed words, so no hash,
	// seq, site or guard id can reach Prometheus.
	allowed := map[string]map[string]bool{
		"realm":  {"acme": true, "globex": true, "initech": true, "umbrella": true, "none": true},
		"source": {"scheduled": true},
		"result": {"valid": true, "unproven": true, "broken": true, "error": true},
	}
	wantLabels := map[string]string{
		"sp_chain_verify_runs_total":               "realm,result,source", // Gather sorts labels by name
		"sp_chain_break_detected":                  "realm",
		"sp_chain_last_verified_timestamp_seconds": "realm",
	}
	got := map[string]map[string]float64{} // metric -> label values joined by "," -> value
	for _, f := range families {
		got[f.GetName()] = map[string]float64{}
		for _, m := range f.GetMetric() {
			var names, values []string
			for _, l := range m.GetLabel() {
				names, values = append(names, l.GetName()), append(values, l.GetValue())
				if !allowed[l.GetName()][l.GetValue()] {
					t.Errorf("%s has label %s=%q outside its closed set", f.GetName(), l.GetName(), l.GetValue())
				}
			}
			if n := strings.Join(names, ","); n != wantLabels[f.GetName()] {
				t.Errorf("%s has labels %s, want %s", f.GetName(), n, wantLabels[f.GetName()])
			}
			got[f.GetName()][strings.Join(values, ",")] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	want := func(metric string, exp map[string]float64) {
		t.Helper()
		if len(got[metric]) != len(exp) {
			t.Errorf("%s = %v, want %v", metric, got[metric], exp)
		}
		for k, v := range exp {
			if g, ok := got[metric][k]; !ok || g != v {
				t.Errorf("%s{%s} = %v (present %v), want %v", metric, k, g, ok, v)
			}
		}
	}
	// Label values in name order: realm, result, source.
	want("sp_chain_verify_runs_total", map[string]float64{
		"acme,valid,scheduled": 2, "globex,broken,scheduled": 1, "globex,valid,scheduled": 1,
		"initech,unproven,scheduled": 1, "umbrella,error,scheduled": 1, "none,valid,scheduled": 1,
	})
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

type fakeHeads struct {
	heads []signer.SignedHead
	err   error
}

func (f fakeHeads) LatestHeads(context.Context) ([]signer.SignedHead, verdict.Verdict) {
	if f.err != nil {
		return nil, verdict.Verdict{Reason: verdict.HeadSource, Err: f.err}
	}
	return f.heads, verdict.Verdict{}
}

// TAQ-118: the signer's record reaches Verify as opts.Local.
func TestVerifyChainsPassesSignerRecord(t *testing.T) {
	orig := verifyChain
	t.Cleanup(func() { verifyChain = orig })
	record := []signer.SignedHead{{SiteID: "s1", Seq: 7}, {SiteID: "s2", Seq: 3}}
	var got []signer.SignedHead
	verifyChain = func(_ context.Context, _ repository.DBTX, _ string, _ []string, opts signer.VerifyOptions) verdict.Verdict {
		got = opts.Local
		return verdict.Verdict{}
	}
	s := &Scheduler{log: zerolog.Nop(), heads: fakeHeads{heads: record}}
	if err := s.verifySites(context.Background(), []model.Site{{ID: "s1"}}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Seq != 7 || got[1].Seq != 3 {
		t.Errorf("opts.Local = %v, want the signer's record", got)
	}
}

// TAQ-118: without the signer's record only a proven break can be reported;
// every other site is an error and its realm keeps its previous gauge value.
func TestVerifyChainsSignerRecordUnavailable(t *testing.T) {
	realm := func(r string) *string { return &r }
	sites := []model.Site{
		{ID: "hard", KeycloakRealm: realm("acme")},
		{ID: "clean", KeycloakRealm: realm("globex")},
		{ID: "unsigned", KeycloakRealm: realm("initech")},
	}
	orig := verifyChain
	t.Cleanup(func() { verifyChain = orig })
	verifyChain = func(_ context.Context, _ repository.DBTX, site string, _ []string, _ signer.VerifyOptions) verdict.Verdict {
		switch site {
		case "hard":
			return verdict.Verdict{Reason: verdict.Chain, Seq: 4, Detail: "entry_hash mismatch"}
		case "unsigned":
			return verdict.Verdict{Reason: verdict.Unsigned, Seq: 1, Detail: "no signed head"}
		}
		return verdict.Verdict{}
	}
	metrics.ChainVerifyRuns.Reset()
	metrics.ChainBreakDetected.Reset()
	metrics.ChainLastVerified.Reset()
	metrics.ChainBreakDetected.WithLabelValues("globex").Set(1) // a break seen in an earlier run
	metrics.ChainBreakDetected.WithLabelValues("initech").Set(0)

	srcErr := errors.New("signer answered HTTP 503")
	s := &Scheduler{log: zerolog.Nop(), heads: fakeHeads{err: srcErr}}
	runErr := s.verifySites(context.Background(), sites)
	if !errors.Is(runErr, srcErr) || !strings.Contains(runErr.Error(), "2/3") {
		t.Fatalf("err = %v, want 2/3 sites wrapping the source error", runErr)
	}
	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.ChainVerifyRuns, metrics.ChainBreakDetected, metrics.ChainLastVerified)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{} // "metric label,values" -> value
	for _, f := range families {
		for _, m := range f.GetMetric() {
			var values []string
			for _, l := range m.GetLabel() {
				values = append(values, l.GetValue())
			}
			got[f.GetName()+" "+strings.Join(values, ",")] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	want := map[string]float64{
		"sp_chain_verify_runs_total acme,broken,scheduled":   1,
		"sp_chain_verify_runs_total globex,error,scheduled":  1,
		"sp_chain_verify_runs_total initech,error,scheduled": 1,
		// acme: proven break; globex and initech could not be checked and keep their value.
		"sp_chain_break_detected acme": 1, "sp_chain_break_detected globex": 1, "sp_chain_break_detected initech": 0,
	}
	if len(got) != len(want) { // also: no last-verified time for any realm
		t.Errorf("metrics = %v, want %v", got, want)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
}

// TAQ-72: every verdict maps to fixed metric values. The reasons are read from
// the verdict package's source, so a new reason without a row here fails.
func TestChainVerdictMetricLabels(t *testing.T) {
	const absent = -1 // the job does not write the gauge: the realm keeps its previous value
	rows := map[verdict.Reason]struct {
		result       string  // sp_chain_verify_runs_total{result}
		breakGauge   float64 // sp_chain_break_detected
		lastVerified bool    // sp_chain_last_verified_timestamp_seconds is set
	}{
		"":                 {"valid", 0, true},
		verdict.Chain:      {"broken", 1, false},
		verdict.Head:       {"broken", 1, false},
		verdict.Stale:      {"broken", 1, false},
		verdict.Unsigned:   {"unproven", 0, false},
		verdict.Check:      {"error", absent, false},
		verdict.HeadSource: {"error", absent, false},
	}

	f, err := parser.ParseFile(token.NewFileSet(), "../verdict/verdict.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[verdict.Reason]bool{"": true}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "Reason" {
				continue
			}
			for _, v := range vs.Values {
				r, err := strconv.Unquote(v.(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				declared[verdict.Reason(r)] = true
			}
		}
	}
	for r := range declared {
		if _, ok := rows[r]; !ok {
			t.Errorf("reason %q has no metric mapping in this test", r)
		}
	}
	for r := range rows {
		if !declared[r] {
			t.Errorf("row %q is not a reason of the verdict package", r)
		}
	}

	realmOf := func(r verdict.Reason) string { return "r-" + cmp.Or(string(r), "valid") }
	var sites []model.Site
	for r := range rows {
		realm := realmOf(r)
		sites = append(sites, model.Site{ID: string(r), KeycloakRealm: &realm})
	}
	orig := verifyChain
	t.Cleanup(func() { verifyChain = orig })
	verifyChain = func(_ context.Context, _ repository.DBTX, site string, _ []string, _ signer.VerifyOptions) verdict.Verdict {
		v := verdict.Verdict{Reason: verdict.Reason(site), Detail: "secret detail"}
		if v.Outcome() == verdict.Error {
			v.Err = errors.New("cannot check")
		}
		return v
	}
	metrics.ChainVerifyRuns.Reset()
	metrics.ChainBreakDetected.Reset()
	metrics.ChainLastVerified.Reset()
	_ = (&Scheduler{log: zerolog.Nop()}).verifySites(context.Background(), sites)

	runs := series(t, metrics.ChainVerifyRuns)
	breaks := series(t, metrics.ChainBreakDetected)
	verified := series(t, metrics.ChainLastVerified)
	for r, want := range rows {
		realm := realmOf(r)
		for _, result := range []string{"valid", "broken", "unproven", "error"} {
			// Label values in name order: realm, result, source.
			n := runs[realm+","+result+",scheduled"]
			if exp := map[bool]float64{true: 1}[result == want.result]; n != exp {
				t.Errorf("reason %q: sp_chain_verify_runs_total{result=%q} = %v, want %v", r, result, n, exp)
			}
		}
		g, ok := breaks[realm]
		if want.breakGauge == absent && ok || want.breakGauge != absent && (!ok || g != want.breakGauge) {
			t.Errorf("reason %q: sp_chain_break_detected = %v (written %v), want %v", r, g, ok, want.breakGauge)
		}
		if _, ok := verified[realm]; ok != want.lastVerified {
			t.Errorf("reason %q: last verified written = %v, want %v", r, ok, want.lastVerified)
		}
	}
}

// series gathers c: label values joined by "," -> value.
func series(t *testing.T, c prometheus.Collector) map[string]float64 {
	t.Helper()
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			var values []string
			for _, l := range m.GetLabel() {
				values = append(values, l.GetValue())
			}
			got[strings.Join(values, ",")] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	return got
}
