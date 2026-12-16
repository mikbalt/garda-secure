// Package export renders a payroll recap as the file a payroll vendor imports
// (D-136). Render writes it from a template; CompareTotals reads it back and
// is the gate every export passes before it leaves.
package export

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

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

// CheckMapping trims the column names and refuses a mapping that cannot be
// rendered, or whose columns a vendor could not tell apart.
func CheckMapping(cols []model.PayrollExportColumn) error {
	if len(cols) == 0 {
		return errors.New("the template has no columns")
	}
	fields, labels := map[string]bool{}, map[string]bool{}
	for i := range cols {
		c := &cols[i]
		c.TheirColumn = strings.TrimSpace(c.TheirColumn)
		if _, err := value(PayrollLine{}, c.OurField); err != nil {
			return err
		}
		switch {
		case c.TheirColumn == "":
			return fmt.Errorf("the column of %s has no name", c.OurField)
		case strings.ContainsFunc(c.TheirColumn, unicode.IsControl):
			return fmt.Errorf("the column name of %s has a control character", c.OurField)
		case fields[c.OurField]:
			return fmt.Errorf("%s is listed twice", c.OurField)
		case labels[c.TheirColumn]:
			return fmt.Errorf("two columns are named %q", c.TheirColumn)
		}
		fields[c.OurField], labels[c.TheirColumn] = true, true
	}
	return nil
}

// totalsLine is the recap's totals in the shape of a line (the sum row).
func totalsLine(t payroll.Totals) PayrollLine {
	return PayrollLine{GuardName: "Total", PayrollLine: payroll.PayrollLine{
		BaseHours: t.BaseHours, OvertimeHours: t.OvertimeHours, NightHours: t.NightHours, HolidayHours: t.HolidayHours,
		AllowanceRupiah: t.AllowanceRupiah, GrossRupiah: t.GrossRupiah,
	}}
}
