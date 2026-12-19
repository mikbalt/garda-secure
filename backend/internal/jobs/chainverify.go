package jobs

import (
	"context"
	"fmt"
	"strings"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
	"github.com/securepatrol/backend/internal/signer"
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
		b, err := verifyChain(ctx, s.pool, sites[i].ID, nil, signer.VerifyOptions{})
		result := "valid"
		switch {
		case err != nil:
			t.failed, result = true, "error"
			if failed++; firstErr == nil {
				firstErr = err
			}
		case b == nil:
		case strings.HasPrefix(b.Reason, "signed head "+signer.StatusUnsigned):
			// Entries but no signed head yet (new site, signer not running): not proven, not broken.
			t.unproven, result = true, "unproven"
		default:
			t.broken, result = true, "broken"
		}
		metrics.ChainVerifyRuns.WithLabelValues(realm, "scheduled", result).Inc()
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
