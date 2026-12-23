package pairing

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/repository"
)

// SQL of pair_tokens (migrations 030, 032) and guard_phones (032). Times come from the caller's clock so
// the windows are tested with service.Now; the API is one replica (D-194).

const pairColumns = `id, keycloak_realm, site_id, created_by, created_at, expires_at, cancelled_at,
	scanned_at, install_id_hash, coalesce(device_label, ''), approved_at, denied_at, device_id, guard_id, guard_phone_id`

func scanToken(row pgx.Row) (Token, error) {
	var t Token
	err := row.Scan(&t.ID, &t.Realm, &t.SiteID, &t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.CancelledAt,
		&t.ScannedAt, &t.installHash, &t.Label, &t.ApprovedAt, &t.DeniedAt, &t.DeviceID, &t.GuardID, &t.PhoneID)
	if err == pgx.ErrNoRows {
		return t, repository.ErrNotFound
	}
	return t, err
}

func insertToken(ctx context.Context, db repository.DBTX, scope Scope, by string, hash []byte, now time.Time) (Token, error) {
	var realm, site string
	var guard *string
	switch s := scope.(type) {
	case SiteScope:
		realm, site = s.Realm, s.SiteID
	case GuardScope:
		realm, site, guard = s.Realm, s.SiteID, &s.GuardID
	}
	t, err := scanToken(db.QueryRow(ctx, `
		INSERT INTO pair_tokens (code_hash, keycloak_realm, scope, site_id, guard_id, created_by, created_at, expires_at)
		VALUES ($1, $2, CASE WHEN $4::uuid IS NULL THEN 'site' ELSE 'guard' END, $3, $4, $5, $6, $7)
		RETURNING `+pairColumns, hash, realm, site, guard, by, now, now.Add(TTL)))
	if err != nil {
		return t, fmt.Errorf("insert pair token: %w", err)
	}
	return t, nil
}

// scan is the one serialization point of D-194: exactly one caller binds an
// open token of the client's scope. ok is false when there is none.
func scan(ctx context.Context, db repository.DBTX, code Code, id InstallID, client ClientKind, label string, now time.Time) (Token, bool, error) {
	t, err := scanToken(db.QueryRow(ctx, `
		UPDATE pair_tokens SET scanned_at = $4, install_id_hash = $2, device_label = $3
		 WHERE code_hash = $1 AND scope = $5
		   AND scanned_at IS NULL AND cancelled_at IS NULL AND expires_at > $4
		RETURNING `+pairColumns, code.Hash(), id.Hash(), label, now, client.scope()))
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

// DeleteOlderThan removes tokens created before cut (daily job, D-194: 7
// days). A token a guard phone was paired by stays: guard_phones.paired_via
// references it (D-196).
func DeleteOlderThan(ctx context.Context, db repository.DBTX, cut time.Time) (int64, error) {
	tag, err := db.Exec(ctx, `DELETE FROM pair_tokens t WHERE created_at < $1
		AND NOT EXISTS (SELECT 1 FROM guard_phones g WHERE g.paired_via = t.id)`, cut)
	return tag.RowsAffected(), err
}

// ── guard_phones (D-196) ─────────────────────────────────────────────────────

// insertPhone revokes the guard's active phone (replaced) and adds the new
// one, in the caller's transaction: at most one active phone per guard.
func insertPhone(ctx context.Context, tx repository.DBTX, t Token, hash []byte, now time.Time) (string, error) {
	if _, err := tx.Exec(ctx, `UPDATE guard_phones SET revoked_at = $2, revoked_reason = 'replaced'
		WHERE guard_id = $1 AND revoked_at IS NULL`, *t.GuardID, now); err != nil {
		return "", err
	}
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO guard_phones (keycloak_realm, guard_id, site_id, secret_hash, label, paired_via, created_at, last_seen_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8) RETURNING id`,
		t.Realm, *t.GuardID, t.SiteID, hash, t.Label, t.ID, now, now.Add(PhoneIdle)).Scan(&id)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `UPDATE pair_tokens SET guard_phone_id = $2 WHERE id = $1`, t.ID, id)
	return id, err
}

// rekeyPhone gives an active phone a new secret (a lost answer collected
// again); ok is false once the phone was revoked.
func rekeyPhone(ctx context.Context, tx repository.DBTX, id string, hash []byte, now time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE guard_phones SET secret_hash = $2, last_seen_at = $3, expires_at = $4
		WHERE id = $1 AND revoked_at IS NULL`, id, hash, now, now.Add(PhoneIdle))
	return err == nil && tag.RowsAffected() == 1, err
}

// PhoneSession is a guard_phones row, found by its secret.
type PhoneSession struct {
	ID, Realm, GuardID, SiteID string
	LastSeenAt                 *time.Time
	ExpiresAt                  time.Time
	RevokedAt                  *time.Time
	RevokedReason              *string
}

// PhoneBySecret finds the phone whose cookie holds secret, revoked or not.
func PhoneBySecret(ctx context.Context, db repository.DBTX, secret string) (PhoneSession, error) {
	var p PhoneSession
	h := sha256.Sum256([]byte(secret))
	err := db.QueryRow(ctx, `SELECT id, keycloak_realm, guard_id, site_id, last_seen_at, expires_at, revoked_at, revoked_reason
		FROM guard_phones WHERE secret_hash = $1`, h[:]).
		Scan(&p.ID, &p.Realm, &p.GuardID, &p.SiteID, &p.LastSeenAt, &p.ExpiresAt, &p.RevokedAt, &p.RevokedReason)
	if err == pgx.ErrNoRows {
		return p, repository.ErrNotFound
	}
	return p, err
}

// TouchPhone moves an active phone's idle expiry forward from now.
func TouchPhone(ctx context.Context, db repository.DBTX, id string, now time.Time) error {
	_, err := db.Exec(ctx, `UPDATE guard_phones SET last_seen_at = $2, expires_at = $3
		WHERE id = $1 AND revoked_at IS NULL`, id, now, now.Add(PhoneIdle))
	return err
}
