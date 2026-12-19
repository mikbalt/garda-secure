package jobs

import (
	"context"
	"fmt"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
	"github.com/securepatrol/backend/internal/signer"
	"github.com/securepatrol/backend/internal/verdict"
)

// verifyChain is the app's chain check (hash links + signed heads); tests swap it.
var verifyChain = repository.VerifyChain

// VerifyChains checks every active site's record chain and signed heads and
// sets the per-realm chain metrics (docs/observability.md §10.3). Metrics and
// logs name the realm only: never a site, seq, hash or break reason, which
// stay in the authenticated app.
func (s *Scheduler) VerifyChains(ctx context.Context) error {
	sites, err := repository.ListAllSites(ctx, s.pool)
	if err != nil {
		return err
	}
	return s.verifySites(ctx, sites)
}

func (s *Scheduler) verifySites(ctx context.Context, sites []model.Site) error {
	type tally struct{ broken, failed, unproven bool }
	realms := map[string]*tally{}
	var failed int
	var firstErr error
	// The signer's own record makes a deleted signed_heads row read as broken
	// (TAQ-118). Its error never names a site or seq.
	var opts signer.VerifyOptions
	var record verdict.Verdict
	if s.heads != nil {
		opts.Local, record = s.heads.LatestHeads(ctx)
	}
	for i := range sites {
		realm := "none"
		if r := sites[i].KeycloakRealm; r != nil {
			realm = *r
		}
		t := realms[realm]
		if t == nil {
			t = &tally{}
			realms[realm] = t
		}
		v := verifyChain(ctx, s.pool, sites[i].ID, nil, opts)
		if o := v.Outcome(); record.Outcome() == verdict.Error && (o == verdict.Valid || o == verdict.Unproven) {
			// Without the signer's record a deleted head cannot be ruled out; a
			// proven break does not need it.
			v = record
		}
		switch v.Outcome() {
		case verdict.Broken:
			t.broken = true
		case verdict.Unproven:
			// Entries and no signed head in the database or in the signer's record
			// (new site, signer not running): not proven, not broken.
			t.unproven = true
		case verdict.Error:
			t.failed = true
			if failed++; firstErr == nil {
				firstErr = v.Err
			}
		}
		metrics.ChainVerifyRuns.WithLabelValues(realm, "scheduled", string(v.Outcome())).Inc()
	}
	now := float64(service.Now().Unix())
	for realm, t := range realms {
		switch {
		case t.broken:
			metrics.ChainBreakDetected.WithLabelValues(realm).Set(1)
			s.log.Error().Str("realm", realm).Msg("chain verify: chain break detected in this realm; see GARDA -> Audit")
		case !t.failed: // a site that could not be checked may still be broken
			metrics.ChainBreakDetected.WithLabelValues(realm).Set(0)
		}
		if !t.broken && !t.failed && !t.unproven {
			metrics.ChainLastVerified.WithLabelValues(realm).Set(now)
		}
	}
	if failed > 0 {
		return fmt.Errorf("chain verify: %d/%d sites could not be checked: %w", failed, len(sites), firstErr)
	}
	return nil
}
