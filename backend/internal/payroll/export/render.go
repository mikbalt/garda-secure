package export

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"

	"github.com/xuri/excelize/v2"

	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/payroll"
)

const (
	sheet        = "Payroll"
	utf8BOM      = "\xEF\xBB\xBF"
	csvDelimiter = ';' // what a spreadsheet with Indonesian settings opens as columns
)

// Render writes the lines as the template's file: a header and one row per
// guard, in XLSX also a sum row. Rupiah are plain digits, without separators.
func Render(lines []PayrollLine, totals payroll.Totals, tmpl Template, w io.Writer) error {
	if len(tmpl.ColumnMapping) == 0 {
		return errors.New("the template has no columns")
	}
	switch tmpl.Format {
	case export.FormatCSV:
		return renderCSV(lines, tmpl, w)
	case export.FormatXLSX:
		return renderXLSX(append(lines[:len(lines):len(lines)], totalsLine(totals)), tmpl, w)
	}
	return fmt.Errorf("unknown template format %q", tmpl.Format)
}

func renderCSV(lines []PayrollLine, tmpl Template, w io.Writer) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma, cw.UseCRLF = csvDelimiter, true
	rec := make([]string, len(tmpl.ColumnMapping))
	for i, c := range tmpl.ColumnMapping {
		rec[i] = export.SafeText(c.TheirColumn)
	}
	if err := cw.Write(rec); err != nil {
		return err
	}
	for _, l := range lines {
		for i, c := range tmpl.ColumnMapping {
			v, err := value(l, c.OurField)
			if err != nil {
				return err
			}
			rec[i] = export.FormatCell(v, export.Text)
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func renderXLSX(lines []PayrollLine, tmpl Template, w io.Writer) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	digits, err := f.NewStyle(&excelize.Style{NumFmt: 1}) // "0": Excel would show a large amount as 1E+12
	if err != nil {
		return err
	}
	row := make([]any, len(tmpl.ColumnMapping))
	for i, c := range tmpl.ColumnMapping {
		row[i] = export.SafeText(c.TheirColumn)
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	if err := sw.SetRow("A1", row); err != nil {
		return err
	}
	for ri, l := range lines {
		for i, c := range tmpl.ColumnMapping {
			v, err := value(l, c.OurField)
			if err != nil {
				return err
			}
			switch x := v.(type) {
			case string:
				v = export.SafeText(x)
			case int64:
				v = excelize.Cell{StyleID: digits, Value: x}
			}
			row[i] = v
		}
		if err := sw.SetRow(fmt.Sprintf("A%d", ri+2), row); err != nil {
			return err
		}
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	return f.Write(w)
}
