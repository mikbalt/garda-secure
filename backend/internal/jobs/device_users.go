package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/securepatrol/backend/internal/kcadmin"
	"github.com/securepatrol/backend/internal/service"
)

// orphanGrace keeps a device user whose pairing may still be inserting its
// devices row (D-194: collect retries for 10 minutes after Setujui).
const orphanGrace = 24 * time.Hour

// DeleteOrphanDeviceUsers deletes the Keycloak users named device-* that no
// devices row points at (D-195): left behind when the API died between
// creating a tablet's user and inserting its device. Weekly.
func (s *Scheduler) DeleteOrphanDeviceUsers(ctx context.Context) error {
	k := s.cfg.KeycloakAdmin
	if k.InternalURL == "" {
		return nil
	}
	kc := kcadmin.New(kcadmin.Options{BaseURL: k.InternalURL, ClientID: k.ClientID, Secrets: k.Secrets,
		SecretsFile: k.SecretsFile, Timeout: k.Timeout})
	rows, err := s.pool.Query(ctx, `SELECT keycloak_realm FROM devices UNION SELECT keycloak_realm FROM pair_tokens
		UNION SELECT keycloak_realm FROM sites WHERE keycloak_realm IS NOT NULL`)
	if err != nil {
		return err
	}
	var realms []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return err
		}
		realms = append(realms, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	cutoff := service.Now().Add(-orphanGrace).UnixMilli()
	var errs []error
	for _, realm := range realms {
		if !kc.Configured(realm) {
			continue
		}
		if err := s.deleteOrphansIn(ctx, kc, realm, cutoff); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", realm, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Scheduler) deleteOrphansIn(ctx context.Context, kc *kcadmin.Client, realm string, cutoff int64) error {
	const pageSize = 100
	var orphans []kcadmin.User
	for first := 0; ; first += pageSize {
		page, err := kc.ListUsers(ctx, realm, "device-", first, pageSize)
		if err != nil {
			return err
		}
		for _, u := range page {
			if !strings.HasPrefix(u.Username, "device-") || u.CreatedTimestamp == 0 || u.CreatedTimestamp > cutoff {
				continue
			}
			var known bool
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM devices WHERE keycloak_realm = $1 AND keycloak_user_id = $2)`,
				realm, u.ID).Scan(&known); err != nil {
				return err
			}
			if !known {
				orphans = append(orphans, u)
			}
		}
		if len(page) < pageSize {
			break
		}
	}
	for _, u := range orphans { // after paging: deleting while paging would skip users
		if err := kc.DeleteUser(ctx, realm, u.ID); err != nil {
			return err
		}
		s.log.Info().Str("realm", realm).Str("user_id", u.ID).Msg("deleted a tablet user without a device (D-195)")
	}
	return nil
}
