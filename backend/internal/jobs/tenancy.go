package jobs

import (
	"context"
	"strconv"
	"time"

	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/notification"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// tenancyEvery re-reads the client-company data, so the metric follows a
// correction made in the database without a restart.
const tenancyEvery = 5 * time.Minute

// CheckTenancy logs every stored value that breaks the client-company rules
// (TAQ-25), sets sp_tenancy_errors, raises ops_tenancy_inconsistent (once per
// UTC day, count only: the details name clients and sites) and returns how
// many there are. It never stops the process: that would stop SOS for every
// client, and access fails closed for the affected users.
func CheckTenancy(ctx context.Context, db repository.DBTX, cfg *config.Config, n *notification.Notifier, log zerolog.Logger) int {
	problems, err := repository.TenancyProblems(ctx, db, cfg.VendorRealm, cfg.KeycloakRealms)
	if err != nil {
		log.Warn().Err(err).Msg("could not check the client company data")
		return 0
	}
	for _, p := range problems {
		log.Error().Str("problem", p).Msg("client company data is inconsistent; check VENDOR_REALM and KEYCLOAK_REALMS (docs/ops/client-companies.md)")
	}
	metrics.TenancyErrors.Set(float64(len(problems)))
	if len(problems) > 0 && n != nil {
		_, err := n.Publish(ctx, notification.Event{
			Type:      notification.EventOpsTenancyInconsistent,
			DedupeKey: "ops:tenancy_inconsistent:" + service.Now().UTC().Format("2006-01-02"),
			Params:    map[string]string{"count": strconv.Itoa(len(problems))},
		})
		if err != nil {
			log.Error().Err(err).Msg("could not raise ops alert for inconsistent client company data")
		}
	}
	return len(problems)
}

// WatchTenancy runs CheckTenancy now and then until ctx ends.
func WatchTenancy(ctx context.Context, db repository.DBTX, cfg *config.Config, n *notification.Notifier, log zerolog.Logger) {
	t := time.NewTicker(tenancyEvery)
	defer t.Stop()
	for {
		CheckTenancy(ctx, db, cfg, n, log)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
