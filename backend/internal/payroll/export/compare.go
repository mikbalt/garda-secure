package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/xuri/excelize/v2"

	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/payroll"
)

// Mismatch is a rupiah column of a rendered file that does not add up to the
// recap.
type Mismatch struct {
	Column   string // the vendor's column name
	Expected int64
	Got      int64
}

// CompareTotals reads a rendered file back and sums its rupiah columns. It
// returns the first one that differs from the recap's totals, or nil.
func CompareTotals(totals payroll.Totals, rendered io.Reader, tmpl Template) (*Mismatch, error) {
	rows, err := readRows(rendered, tmpl.Format)
	if err != nil {
		return nil, fmt.Errorf("read the rendered file back: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("the rendered file has no header")
	}
	// Each part must add up to the totals: the guards, and in XLSX the sum row.
	parts := [][][]string{rows[1:]}
	if tmpl.Format == export.FormatXLSX {
		if len(rows) < 2 {
			return nil, errors.New("the rendered file has no sum row")
		}
		last := len(rows) - 1
		parts = [][][]string{rows[1:last], rows[last:]}
	}
	want := totalsLine(totals)
	for i, c := range tmpl.ColumnMapping {
		v, err := value(want, c.OurField)
		if err != nil {
			return nil, err
		}
		expected, isRupiah := v.(int64)
		if !isRupiah {
			continue
		}
		for _, part := range parts {
			var got int64
			for _, row := range part {
				if i >= len(row) {
					return nil, fmt.Errorf("a row has no column %q", c.TheirColumn)
				}
				n, err := strconv.ParseInt(row[i], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("column %q: %w", c.TheirColumn, err)
				}
				got += n
			}
			if got != expected {
				return &Mismatch{Column: c.TheirColumn, Expected: expected, Got: got}, nil
			}
		}
	}
	return nil, nil
}

func readRows(r io.Reader, format string) ([][]string, error) {
	if format == export.FormatXLSX {
		f, err := excelize.OpenReader(r)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		return f.GetRows(sheet, excelize.Options{RawCellValue: true})
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte(utf8BOM))))
	cr.Comma = csvDelimiter
	return cr.ReadAll()
}
