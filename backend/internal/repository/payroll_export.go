package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/securepatrol/backend/internal/model"
)

// Payroll export templates and the holiday calendar (migration 025, D-136).

const payrollTemplateColumns = `id, client_id, name, format, column_mapping, is_bundled, created_at`

func scanPayrollTemplate(row pgx.Row) (model.PayrollExportTemplate, error) {
	var t model.PayrollExportTemplate
	err := row.Scan(&t.ID, &t.ClientID, &t.Name, &t.Format, &t.ColumnMapping, &t.IsBundled, &t.CreatedAt)
	return t, err
}

// ListPayrollExportTemplates returns the bundled templates, then those of the
// client (nil = bundled only).
func ListPayrollExportTemplates(ctx context.Context, db DBTX, clientID *string) ([]model.PayrollExportTemplate, error) {
	rows, err := db.Query(ctx, `SELECT `+payrollTemplateColumns+` FROM payroll_export_templates
		WHERE client_id IS NULL OR client_id = $1 ORDER BY is_bundled DESC, name`, clientID)
	if err != nil {
		return nil, fmt.Errorf("ListPayrollExportTemplates: %w", err)
	}
	return collect(rows, func(r pgx.Rows) (model.PayrollExportTemplate, error) { return scanPayrollTemplate(r) })
}

// GetPayrollExportTemplate reads a template one of the clients may use; another
// client's is ErrNotFound.
func GetPayrollExportTemplate(ctx context.Context, db DBTX, id string, clientIDs ...string) (*model.PayrollExportTemplate, error) {
	t, err := scanPayrollTemplate(db.QueryRow(ctx, `SELECT `+payrollTemplateColumns+` FROM payroll_export_templates
		WHERE id = $1 AND (client_id IS NULL OR client_id = ANY($2::uuid[]))`, id, clientIDs))
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &t, nil
}

// InsertPayrollExportTemplate stores a client's own template (never a bundled one).
func InsertPayrollExportTemplate(ctx context.Context, db DBTX, t model.PayrollExportTemplate) (*model.PayrollExportTemplate, error) {
	out, err := scanPayrollTemplate(db.QueryRow(ctx, `INSERT INTO payroll_export_templates (id, client_id, name, format, column_mapping)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+payrollTemplateColumns, t.ID, t.ClientID, t.Name, t.Format, t.ColumnMapping))
	if err != nil {
		return nil, fmt.Errorf("InsertPayrollExportTemplate: %w", err)
	}
	return &out, nil
}

// UpdatePayrollExportTemplate changes the name and columns of a client's template.
func UpdatePayrollExportTemplate(ctx context.Context, db DBTX, id, name string, mapping []model.PayrollExportColumn) (*model.PayrollExportTemplate, error) {
	t, err := scanPayrollTemplate(db.QueryRow(ctx, `UPDATE payroll_export_templates SET name = $2, column_mapping = $3
		WHERE id = $1 AND NOT is_bundled RETURNING `+payrollTemplateColumns, id, name, mapping))
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &t, nil
}

// DeletePayrollExportTemplate removes a client's template. One that was exported
// with fails the foreign key of export_audit, which must keep naming it.
func DeletePayrollExportTemplate(ctx context.Context, db DBTX, id string) error {
	ct, err := db.Exec(ctx, `DELETE FROM payroll_export_templates WHERE id = $1 AND NOT is_bundled`, id)
	if err != nil {
		return fmt.Errorf("DeletePayrollExportTemplate: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PayrollGuard is how a payroll vendor identifies a guard.
type PayrollGuard struct {
	Name       string
	EmployeeID string // empty when the guard has none
}

// PayrollGuards reads guards by id, also those who no longer work at the site.
func PayrollGuards(ctx context.Context, db DBTX, ids []string) (map[string]PayrollGuard, error) {
	rows, err := db.Query(ctx, `SELECT id, name, coalesce(employee_id, '') FROM guards WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("PayrollGuards: %w", err)
	}
	out := make(map[string]PayrollGuard, len(ids))
	var id string
	var g PayrollGuard
	if _, err := pgx.ForEachRow(rows, []any{&id, &g.Name, &g.EmployeeID}, func() error {
		out[id] = g
		return nil
	}); err != nil {
		return nil, fmt.Errorf("PayrollGuards: %w", err)
	}
	return out, nil
}

// ClientHolidays returns the holidays ("YYYY-MM-DD") of a client: the national
// ones and its own, without the days it opted out of (an empty name).
func ClientHolidays(ctx context.Context, db DBTX, clientID string) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT to_char(date, 'YYYY-MM-DD')
		FROM public_holidays p FULL JOIN (SELECT date, name FROM client_holidays WHERE client_id = $1) c USING (date)
		WHERE coalesce(c.name, p.name) <> ''`, clientID)
	if err != nil {
		return nil, fmt.Errorf("ClientHolidays: %w", err)
	}
	return collect(rows, func(r pgx.Rows) (string, error) {
		var d string
		err := r.Scan(&d)
		return d, err
	})
}
