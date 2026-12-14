package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ChainPayrollClose is the record_chain kind that seals a payroll close to the
// site's hash chain (D-134, migration 023).
const ChainPayrollClose = "payroll_close"

// RecapRun is one payroll close of a site for a period, binding the rule-set
// snapshot and totals to the chain entry.
type RecapRun struct {
	ID          string
	ClientID    string
	SiteID      string
	PeriodMonth time.Time
	RuleSetHash string
	TotalsHash  *string
	CreatedAt   time.Time
	ClosedAt    *time.Time
}

// LatestRecapRun returns the most recent recap_runs row for (site, period)
// whose rule_set_hash matches. ErrNotFound means no previous close for that
// rule-set snapshot; the caller should seal a new one.
func LatestRecapRun(ctx context.Context, db DBTX, siteID string, period time.Time, ruleSetHash string) (*RecapRun, error) {
	var r RecapRun
	err := db.QueryRow(ctx, `SELECT id, client_id, site_id, period_month, rule_set_hash,
		totals_hash, created_at, closed_at FROM recap_runs
		WHERE site_id = $1 AND period_month = $2 AND rule_set_hash = $3
		ORDER BY created_at DESC LIMIT 1`, siteID, period, ruleSetHash).Scan(
		&r.ID, &r.ClientID, &r.SiteID, &r.PeriodMonth, &r.RuleSetHash,
		&r.TotalsHash, &r.CreatedAt, &r.ClosedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("LatestRecapRun: %w", err)
	}
	return &r, nil
}

// CloseRecapRun inserts the open row, stamps closed_at + totals_hash, and
// chain_appends the payroll_close entry in one transaction so the seal and
// its row commit together.
func CloseRecapRun(ctx context.Context, db DBTX, runID, clientID, siteID string, period time.Time, ruleSetHash, totalsHash string) error {
	return inTx(ctx, db, func(tx DBTX) error {
		if _, err := tx.Exec(ctx, `INSERT INTO recap_runs
			(id, client_id, site_id, period_month, rule_set_hash) VALUES ($1, $2, $3, $4, $5)`,
			runID, clientID, siteID, period, ruleSetHash); err != nil {
			return fmt.Errorf("insert recap_run: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE recap_runs
			SET totals_hash = $2, closed_at = now() WHERE id = $1`, runID, totalsHash); err != nil {
			return fmt.Errorf("close recap_run: %w", err)
		}
		return chainAppend(ctx, tx, ChainPayrollClose, runID)
	})
}
