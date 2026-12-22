package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/signer"
	"github.com/securepatrol/backend/internal/verdict"
)

// Kinds of records in the per-site hash chain (migration 011 TAQ-17). Old
// chains may also hold payroll_close entries (migration 023); nothing appends
// them since D-190, and the SQL chain functions still verify them.
const (
	ChainAttendance        = "attendance"
	ChainScan              = "scan"
	ChainIncident          = "incident"
	ChainIncidentAmendment = "incident_amendment"
)

// ScanSite is a checkpoint scan's canonical id and the site of its route.
func ScanSite(ctx context.Context, db DBTX, id string) (scanID, siteID string, err error) {
	err = db.QueryRow(ctx, `SELECT s.id::text, r.site_id::text FROM checkpoint_scans s JOIN routes r ON r.id = s.route_id WHERE s.id = $1`, id).Scan(&scanID, &siteID)
	if err != nil {
		return "", "", mapNoRows(err)
	}
	return scanID, siteID, nil
}

// FirstChainBreak checks a site's chain and returns its first broken link
// (Chain), a Check error, or Valid.
func FirstChainBreak(ctx context.Context, db DBTX, siteID string) verdict.Verdict {
	v := verdict.Verdict{Reason: verdict.Chain}
	err := db.QueryRow(ctx, `SELECT seq, reason FROM chain_first_break($1::uuid)`, siteID).Scan(&v.Seq, &v.Detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return verdict.Verdict{}
	}
	if err != nil {
		return verdict.Verdict{Reason: verdict.Check, Err: fmt.Errorf("FirstChainBreak: %w", err)}
	}
	return v
}

// chainAppend chains the record's current state. Call it in the transaction
// that wrote the record (see inTx).
func chainAppend(ctx context.Context, db DBTX, kind, id string) error {
	if _, err := db.Exec(ctx, `SELECT chain_append($1, $2::uuid)`, kind, id); err != nil {
		return fmt.Errorf("chain %s %s: %w", kind, id, err)
	}
	return nil
}

type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// inTx runs fn in a transaction, so a record and its chain entry commit
// together. On a pool it opens one; on a transaction it uses a savepoint, so
// an error rolls back only fn's writes.
func inTx(ctx context.Context, db DBTX, fn func(DBTX) error) error {
	b, ok := db.(beginner)
	if !ok {
		return fn(db)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// VerifyChain is FirstChainBreak plus the signature check (TAQ-56): the chain
// must also match every head the signer has signed. pins are the signer key
// fingerprints the caller holds out of band (none = trust the genesis key on
// first use); opts adds the staleness limit and the signer's own record. A past
// that was rewritten and re-chained passes FirstChainBreak but fails here. The
// first break by seq is returned; a hash break wins over a chain that merely
// has no signed head yet (TAQ-71), which is Unproven.
func VerifyChain(ctx context.Context, db DBTX, siteID string, pins []string, opts signer.VerifyOptions) verdict.Verdict {
	c := FirstChainBreak(ctx, db, siteID)
	if c.Outcome() == verdict.Error {
		return c
	}
	h := signer.Verify(ctx, db, siteID, pins, opts)
	if h.Outcome() == verdict.Error {
		h.Err = fmt.Errorf("VerifyChain: %w", h.Err)
		return h
	}
	if c.Outcome() == verdict.Broken && (h.Outcome() != verdict.Broken || c.Seq <= h.Seq) {
		return c
	}
	return h
}
