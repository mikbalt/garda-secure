package pairing

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/repository"
)

// SQL of pair_tokens (migration 030). Times come from the caller's clock so
// the windows are tested with service.Now; the API is one replica (D-194).

const pairColumns = `id, keycloak_realm, site_id, created_by, created_at, expires_at, cancelled_at,
	scanned_at, install_id_hash, coalesce(device_label, ''), approved_at, denied_at, device_id`

func scanToken(row pgx.Row) (Token, error) {
	var t Token
	err := row.Scan(&t.ID, &t.Realm, &t.SiteID, &t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.CancelledAt,
		&t.ScannedAt, &t.installHash, &t.Label, &t.ApprovedAt, &t.DeniedAt, &t.DeviceID)
	if err == pgx.ErrNoRows {
		return t, repository.ErrNotFound
	}
	return t, err
}

func insertToken(ctx context.Context, db repository.DBTX, s SiteScope, by string, hash []byte, now time.Time) (Token, error) {
	t, err := scanToken(db.QueryRow(ctx, `
		INSERT INTO pair_tokens (code_hash, keycloak_realm, scope, site_id, created_by, created_at, expires_at)
		VALUES ($1, $2, 'site', $3, $4, $5, $6)
		RETURNING `+pairColumns, hash, s.Realm, s.SiteID, by, now, now.Add(TTL)))
	if err != nil {
		return t, fmt.Errorf("insert pair token: %w", err)
	}
	return t, nil
}

// scan is the one serialization point of D-194: exactly one caller binds an
// open token. ok is false when no open token has this code.
func scan(ctx context.Context, db repository.DBTX, code Code, id InstallID, label string, now time.Time) (Token, bool, error) {
	t, err := scanToken(db.QueryRow(ctx, `
		UPDATE pair_tokens SET scanned_at = $4, install_id_hash = $2, device_label = $3
		 WHERE code_hash = $1 AND scope = 'site'
		   AND scanned_at IS NULL AND cancelled_at IS NULL AND expires_at > $4
		RETURNING `+pairColumns, code.Hash(), id.Hash(), label, now))
	if err == repository.ErrNotFound {
		return t, false, nil
	}
	return t, err == nil, err
}

func tokenByCodeForUpdate(ctx context.Context, db repository.DBTX, code Code) (Token, error) {
	return scanToken(db.QueryRow(ctx, `SELECT `+pairColumns+` FROM pair_tokens WHERE code_hash = $1 FOR UPDATE`, code.Hash()))
}

func tokenByID(ctx context.Context, db repository.DBTX, id string) (Token, error) {
	t, err := scanToken(db.QueryRow(ctx, `SELECT `+pairColumns+` FROM pair_tokens WHERE id = $1`, id))
	if repository.IsInvalidInput(err) {
		return t, repository.ErrNotFound
	}
	return t, err
}

// decide records Setujui (approve) or Tolak within the approval window; ok
// is false when the token is not the issuer's, not scanned, decided or late.
func decide(ctx context.Context, db repository.DBTX, id, by string, approve bool, now time.Time) (bool, error) {
	col := "denied_at"
	if approve {
		col = "approved_at"
	}
	tag, err := db.Exec(ctx, `
		UPDATE pair_tokens SET `+col+` = $3
		 WHERE id = $1 AND created_by = $2 AND scanned_at IS NOT NULL
		   AND approved_at IS NULL AND denied_at IS NULL AND scanned_at > $4`,
		id, by, now, now.Add(-ApprovalWindow))
	if repository.IsInvalidInput(err) {
		return false, nil
	}
	return err == nil && tag.RowsAffected() == 1, err
}

// cancel closes an open token; ok is false when it is not the issuer's or
// was scanned or cancelled already.
func cancel(ctx context.Context, db repository.DBTX, id, by string, now time.Time) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE pair_tokens SET cancelled_at = $3
		 WHERE id = $1 AND created_by = $2 AND scanned_at IS NULL AND cancelled_at IS NULL`, id, by, now)
	if repository.IsInvalidInput(err) {
		return false, nil
	}
	return err == nil && tag.RowsAffected() == 1, err
}

func setDevice(ctx context.Context, db repository.DBTX, id, deviceID string) error {
	_, err := db.Exec(ctx, `UPDATE pair_tokens SET device_id = $2 WHERE id = $1`, id, deviceID)
	return err
}

// DeleteOlderThan removes tokens created before cut (daily job, D-194: 7 days).
func DeleteOlderThan(ctx context.Context, db repository.DBTX, cut time.Time) (int64, error) {
	tag, err := db.Exec(ctx, `DELETE FROM pair_tokens WHERE created_at < $1`, cut)
	return tag.RowsAffected(), err
}
