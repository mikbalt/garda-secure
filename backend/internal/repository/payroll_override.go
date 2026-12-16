package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// PayrollOverride is one admin correction of a recap run (D-135). BeforeLines
// and AfterLines are the JSON of the recap lines before and after it.
type PayrollOverride struct {
	ID          string
	RecapRunID  string
	Actor       string
	Reason      string
	BeforeLines json.RawMessage
	AfterLines  json.RawMessage
}

// GetRecapRun loads one recap_runs row by id.
func GetRecapRun(ctx context.Context, db DBTX, id string) (*RecapRun, error) {
	var r RecapRun
	err := db.QueryRow(ctx, `SELECT id, client_id, site_id, period_month, rule_set_hash,
		totals_hash, created_at, closed_at FROM recap_runs WHERE id = $1`, id).Scan(
		&r.ID, &r.ClientID, &r.SiteID, &r.PeriodMonth, &r.RuleSetHash,
		&r.TotalsHash, &r.CreatedAt, &r.ClosedAt)
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &r, nil
}

// LockRecapRun makes overrides of one run take turns until the transaction ends.
func LockRecapRun(ctx context.Context, tx DBTX, id string) error {
	var locked string
	return mapNoRows(tx.QueryRow(ctx, `SELECT id FROM recap_runs WHERE id = $1 FOR UPDATE`, id).Scan(&locked))
}

// LatestPayrollOverride returns the overridden run of a site's month with the
// lines of its newest override, or ErrNotFound when the month was never corrected.
func LatestPayrollOverride(ctx context.Context, db DBTX, siteID string, period time.Time) (*RecapRun, json.RawMessage, error) {
	var r RecapRun
	var lines json.RawMessage
	err := db.QueryRow(ctx, `SELECT r.id, r.client_id, r.site_id, r.period_month, r.rule_set_hash,
			r.totals_hash, r.created_at, r.closed_at, o.after_lines
		FROM payroll_overrides o JOIN recap_runs r ON r.id = o.recap_run_id
		WHERE r.site_id = $1 AND r.period_month = $2
		ORDER BY o.created_at DESC LIMIT 1`, siteID, period).Scan(
		&r.ID, &r.ClientID, &r.SiteID, &r.PeriodMonth, &r.RuleSetHash,
		&r.TotalsHash, &r.CreatedAt, &r.ClosedAt, &lines)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("LatestPayrollOverride: %w", err)
	}
	return &r, lines, nil
}

// ApplyPayrollOverride writes the override, re-seals the run with the new
// totals_hash and chains it with origin 'override'. Call it in the transaction
// that holds LockRecapRun. clock_timestamp(), not now(): a writer that waited
// for the lock must sort after the one it waited for.
func ApplyPayrollOverride(ctx context.Context, tx DBTX, o PayrollOverride, totalsHash string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO payroll_overrides
		(id, recap_run_id, actor, reason, before_lines, after_lines, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())`,
		o.ID, o.RecapRunID, o.Actor, o.Reason, o.BeforeLines, o.AfterLines); err != nil {
		return fmt.Errorf("insert payroll_override: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE recap_runs SET totals_hash = $2 WHERE id = $1`, o.RecapRunID, totalsHash); err != nil {
		return fmt.Errorf("re-seal recap_run: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT chain_append($1, $2::uuid, 'override')`, ChainPayrollClose, o.RecapRunID); err != nil {
		return fmt.Errorf("chain override of %s: %w", o.RecapRunID, err)
	}
	return nil
}
