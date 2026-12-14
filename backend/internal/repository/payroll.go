package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/model"
)

// Payroll rules (TAQ-33 PR 1, D-133). System defaults live in Go; rows here are
// the client/site/guard-group overrides.

const payrollRuleColumns = `id, client_id, site_id, guard_group_id, rule_kind,
	params, valid_from, valid_to, created_by, created_at`

func scanPayrollRule(row pgx.Row) (model.PayrollRule, error) {
	var r model.PayrollRule
	var raw []byte
	err := row.Scan(&r.ID, &r.ClientID, &r.SiteID, &r.GuardGroupID, &r.RuleKind,
		&raw, &r.ValidFrom, &r.ValidTo, &r.CreatedBy, &r.CreatedAt)
	if err == nil {
		r.Params = json.RawMessage(raw)
	}
	return r, err
}

// ListPayrollRulesForClient returns every rule of a client, in creation order.
func ListPayrollRulesForClient(ctx context.Context, db DBTX, clientID string) ([]model.PayrollRule, error) {
	rows, err := db.Query(ctx, `SELECT `+payrollRuleColumns+` FROM payroll_rules
		WHERE client_id = $1 ORDER BY created_at`, clientID)
	if err != nil {
		return nil, fmt.Errorf("ListPayrollRulesForClient: %w", err)
	}
	return collect(rows, func(r pgx.Rows) (model.PayrollRule, error) { return scanPayrollRule(r) })
}

// GetPayrollRule reads one rule.
func GetPayrollRule(ctx context.Context, db DBTX, id string) (*model.PayrollRule, error) {
	r, err := scanPayrollRule(db.QueryRow(ctx,
		`SELECT `+payrollRuleColumns+` FROM payroll_rules WHERE id = $1`, id))
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &r, nil
}

// InsertPayrollRule inserts a rule. Returning the stored row so the handler
// does not need a second read.
func InsertPayrollRule(ctx context.Context, db DBTX, r model.PayrollRule) (*model.PayrollRule, error) {
	out, err := scanPayrollRule(db.QueryRow(ctx,
		`INSERT INTO payroll_rules (id, client_id, site_id, guard_group_id, rule_kind,
			params, valid_from, valid_to, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING `+payrollRuleColumns,
		r.ID, r.ClientID, r.SiteID, r.GuardGroupID, r.RuleKind,
		[]byte(r.Params), r.ValidFrom, r.ValidTo, r.CreatedBy))
	if err != nil {
		return nil, fmt.Errorf("InsertPayrollRule: %w", err)
	}
	return &out, nil
}

// UpdatePayrollRule changes the params and validity window; scope and kind are
// immutable (a different scope = a different row).
func UpdatePayrollRule(ctx context.Context, db DBTX, id string, params json.RawMessage, validFrom time.Time, validTo *time.Time) (*model.PayrollRule, error) {
	r, err := scanPayrollRule(db.QueryRow(ctx,
		`UPDATE payroll_rules SET params = $2, valid_from = $3, valid_to = $4
		 WHERE id = $1 RETURNING `+payrollRuleColumns,
		id, []byte(params), validFrom, validTo))
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &r, nil
}

// DeletePayrollRule removes a rule. Past recap runs keep their rule-set snapshot
// (PR 2), so deletion does not rewrite history.
func DeletePayrollRule(ctx context.Context, db DBTX, id string) error {
	ct, err := db.Exec(ctx, `DELETE FROM payroll_rules WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("DeletePayrollRule: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
