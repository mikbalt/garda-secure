// Package export renders a payroll recap as the file a payroll vendor imports
// (D-136). Render writes it from a template; CompareTotals reads it back and
// is the gate every export passes before it leaves.
package export

import (
	"fmt"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
)

// Template is a row of payroll_export_templates.
type Template = model.PayrollExportTemplate

// PayrollLine is a recap line with what the vendor knows the guard by.
type PayrollLine struct {
	payroll.PayrollLine
	GuardName  string
	EmployeeID string
}

// value returns a line's figure for a template's our_field: a string, hours as
// float64 or rupiah as int64.
func value(l PayrollLine, ourField string) (any, error) {
	switch ourField {
	case "guard_name":
		return l.GuardName, nil
	case "employee_id":
		return l.EmployeeID, nil
	case "base_hours":
		return l.BaseHours, nil
	case "overtime_hours":
		return l.OvertimeHours, nil
	case "night_hours":
		return l.NightHours, nil
	case "holiday_hours":
		return l.HolidayHours, nil
	case "allowance_rupiah":
		return l.AllowanceRupiah, nil
	case "gross_rupiah":
		return l.GrossRupiah, nil
	}
	return nil, fmt.Errorf("unknown our_field %q", ourField)
}

// totalsLine is the recap's totals in the shape of a line (the sum row).
func totalsLine(t payroll.Totals) PayrollLine {
	return PayrollLine{GuardName: "Total", PayrollLine: payroll.PayrollLine{
		BaseHours: t.BaseHours, OvertimeHours: t.OvertimeHours, NightHours: t.NightHours, HolidayHours: t.HolidayHours,
		AllowanceRupiah: t.AllowanceRupiah, GrossRupiah: t.GrossRupiah,
	}}
}
