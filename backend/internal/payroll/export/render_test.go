package export

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
)

func columns(pairs ...string) (out []model.PayrollExportColumn) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, model.PayrollExportColumn{OurField: pairs[i], TheirColumn: pairs[i+1]})
	}
	return out
}

// The two bundled layouts; TestPayrollExport (integration) renders the seeded rows.
var (
	gadjian = Template{Name: "Gadjian", Format: "csv", ColumnMapping: columns("employee_id", "NIK", "guard_name", "Nama Karyawan",
		"base_hours", "Jam Kerja", "allowance_rupiah", "Tunjangan (Rp)", "gross_rupiah", "Total Kotor (Rp)")}
	talenta = Template{Name: "Talenta", Format: "xlsx", ColumnMapping: columns("employee_id", "Employee ID", "guard_name", "Name",
		"base_hours", "Base Hours", "allowance_rupiah", "Allowance", "gross_rupiah", "Gross Pay")}
)

func line(id, name string, hours float64, allowance, gross int64) PayrollLine {
	return PayrollLine{EmployeeID: id, GuardName: name, PayrollLine: payroll.PayrollLine{
		GuardID: id, BaseHours: hours, AllowanceRupiah: allowance, GrossRupiah: gross}}
}

func totalsOf(lines []PayrollLine) payroll.Totals {
	plain := make([]payroll.PayrollLine, len(lines))
	for i, l := range lines {
		plain[i] = l.PayrollLine
	}
	return payroll.TotalsOfLines(plain)
}

func render(t *testing.T, lines []PayrollLine, totals payroll.Totals, tmpl Template) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(lines, totals, tmpl, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRender(t *testing.T) {
	lines := []PayrollLine{
		line("0012345678901234", "Budi; Santoso", 160.5, 1_250_000, 1_000_000_000_000),
		line("", "=HYPERLINK(1)", 8, 0, 25_000),
	}
	rows := [][]string{
		{"0012345678901234", "Budi; Santoso", "160.5", "1250000", "1000000000000"},
		{"", "'=HYPERLINK(1)", "8", "0", "25000"},
	}
	for _, tc := range []struct {
		tmpl  Template
		lines []PayrollLine
		want  [][]string
	}{
		{gadjian, lines, [][]string{{"NIK", "Nama Karyawan", "Jam Kerja", "Tunjangan (Rp)", "Total Kotor (Rp)"},
			rows[0], {"", "'=HYPERLINK(1)", "8.0", "0", "25000"}}},
		{talenta, lines, [][]string{{"Employee ID", "Name", "Base Hours", "Allowance", "Gross Pay"},
			rows[0], rows[1], {"", "Total", "168.5", "1250000", "1000000025000"}}},
		{gadjian, nil, [][]string{{"NIK", "Nama Karyawan", "Jam Kerja", "Tunjangan (Rp)", "Total Kotor (Rp)"}}},
		{talenta, nil, [][]string{{"Employee ID", "Name", "Base Hours", "Allowance", "Gross Pay"}, {"", "Total", "0", "0", "0"}}},
	} {
		t.Run(fmt.Sprintf("%s with %d guards", tc.tmpl.Name, len(tc.lines)), func(t *testing.T) {
			out := render(t, tc.lines, totalsOf(tc.lines), tc.tmpl)
			got, err := readRows(bytes.NewReader(out), tc.tmpl.Format)
			if err != nil || !slices.EqualFunc(got, tc.want, slices.Equal) {
				t.Fatalf("rows %q (%v), want %q", got, err, tc.want)
			}
			if m, err := CompareTotals(totalsOf(tc.lines), bytes.NewReader(out), tc.tmpl); m != nil || err != nil {
				t.Fatalf("mismatch %+v, err %v", m, err)
			}
		})
	}
	if out := string(render(t, lines, totalsOf(lines), gadjian)); !strings.HasPrefix(out, "\xEF\xBB\xBFNIK;Nama Karyawan;") || strings.Count(out, "\r\n") != 3 {
		t.Fatalf("csv dialect: %q", out)
	}
}

func TestRenderRefusesABadTemplate(t *testing.T) {
	for what, tmpl := range map[string]Template{
		"unknown field":  {Format: "csv", ColumnMapping: columns("salary", "Gaji")},
		"unknown format": {Format: "pdf", ColumnMapping: gadjian.ColumnMapping},
		"no columns":     {Format: "xlsx"},
	} {
		if err := Render([]PayrollLine{line("1", "A", 1, 1, 1)}, payroll.Totals{}, tmpl, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: rendered", what)
		}
	}
}

func TestCompareTotalsFindsTheColumn(t *testing.T) {
	lines := []PayrollLine{line("1", "A", 8, 100, 300), line("2", "B", 8, 200, 400)}
	totals := totalsOf(lines)
	for _, tmpl := range []Template{gadjian, talenta} {
		allowance, gross := tmpl.ColumnMapping[3].TheirColumn, tmpl.ColumnMapping[4].TheirColumn
		changed := slices.Clone(lines)
		changed[1].GrossRupiah++
		for what, tc := range map[string]struct {
			file []byte
			want Mismatch
		}{
			"a guard is missing":      {render(t, lines[:1], totals, tmpl), Mismatch{allowance, 300, 100}},
			"an amount changed":       {render(t, changed, totals, tmpl), Mismatch{gross, 700, 701}},
			"a guard is listed twice": {render(t, append(slices.Clone(lines), lines[0]), totals, tmpl), Mismatch{allowance, 300, 400}},
		} {
			m, err := CompareTotals(totals, bytes.NewReader(tc.file), tmpl)
			if err != nil || m == nil || *m != tc.want {
				t.Errorf("%s, %s: %+v (%v), want %+v", tmpl.Name, what, m, err, tc.want)
			}
		}
	}
	// The sum row of a sheet is checked too.
	wrong := totals
	wrong.GrossRupiah = 1
	if m, err := CompareTotals(totals, bytes.NewReader(render(t, lines, wrong, talenta)), talenta); err != nil || m == nil || *m != (Mismatch{"Gross Pay", 700, 1}) {
		t.Errorf("sum row: %+v (%v)", m, err)
	}
	if _, err := CompareTotals(totals, strings.NewReader("NIK;a;b;c;d\r\n1;A;8;1.000;2\r\n"), gadjian); err == nil {
		t.Error("an amount with a thousands separator was accepted")
	}
}

// FuzzExportTotals: whatever the guards are called and paid, both files add up.
func FuzzExportTotals(f *testing.F) {
	f.Add("0012", "Budi", "Siti;\"x\"\r\n", int64(25_000), int64(1_000_000_000_000), uint8(3))
	f.Add("", "", "=1+1", int64(0), int64(0), uint8(0))
	f.Fuzz(func(t *testing.T, id, a, b string, allowance, gross int64, n uint8) {
		const limit = 1_000_000_000_001 // amounts of a recap line are 0..10^12 (payroll.NormalizeOverride)
		lines := make([]PayrollLine, 0, n)
		for i := range int64(n) {
			name := a
			if i%2 == 1 {
				name = b
			}
			lines = append(lines, line(id, name, float64(i)/10, int64(uint64(allowance+i*7919)%limit), int64(uint64(gross+i*104729)%limit)))
		}
		totals := totalsOf(lines)
		for _, tmpl := range []Template{gadjian, talenta} {
			if m, err := CompareTotals(totals, bytes.NewReader(render(t, lines, totals, tmpl)), tmpl); m != nil || err != nil {
				t.Fatalf("%s: mismatch %+v, err %v", tmpl.Name, m, err)
			}
		}
	})
}
