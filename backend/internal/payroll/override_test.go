package payroll

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

func overrideLines() []PayrollLine {
	return []PayrollLine{
		{GuardID: "g1", SiteID: "s1", BaseHours: 8, OvertimeHours: 1.5, AllowanceRupiah: 25000, GrossRupiah: 25000},
		{GuardID: "g2", SiteID: "s1", BaseHours: 7.5, AllowanceRupiah: 0, GrossRupiah: 0},
	}
}

// The seal of an override is the same canonical SHA-256 as a close, and covers
// the gross the admin set, not the allowance.
func TestOverrideHashIsCanonical(t *testing.T) {
	before := overrideLines()
	edit := []PayrollLine{before[1], before[0]} // any order
	edit[1].GrossRupiah = 3_000_000
	edit[1].BaseHours = 8.04 // one decimal is kept
	after, err := NormalizeOverride("s1", before, edit)
	if err != nil {
		t.Fatal(err)
	}
	const canonical = `{"lines":[` +
		`{"guard_id":"g1","site_id":"s1","base_hours":8,"overtime_hours":1.5,"night_hours":0,"holiday_hours":0,"allowance_rupiah":25000,"gross_rupiah":3000000},` +
		`{"guard_id":"g2","site_id":"s1","base_hours":7.5,"overtime_hours":0,"night_hours":0,"holiday_hours":0,"allowance_rupiah":0,"gross_rupiah":0}],` +
		`"totals":{"guards":2,"base_hours":15.5,"overtime_hours":1.5,"night_hours":0,"holiday_hours":0,"allowance_rupiah":25000,"gross_rupiah":3000000}}`
	sum := sha256.Sum256([]byte(canonical))
	hash := TotalsDigest(after, TotalsOfLines(after))
	if hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash of the override lines is not the canonical one: %s", hash)
	}

	// The stored lines reproduce the stored hash, and a changed line does not.
	raw, err := json.Marshal(after)
	if err != nil {
		t.Fatal(err)
	}
	run := &repository.RecapRun{ID: "r1", TotalsHash: &hash}
	got, err := overriddenClose(run, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Overridden || got.TotalsHash != hash || got.Totals.GrossRupiah != 3_000_000 {
		t.Fatalf("overridden close: %+v", got)
	}
	after[0].GrossRupiah++
	raw, _ = json.Marshal(after)
	if _, err := overriddenClose(run, raw); err == nil {
		t.Fatal("lines that do not match the sealed hash must be refused")
	}
}

func TestNormalizeOverrideRefuses(t *testing.T) {
	for name, edit := range map[string]func([]PayrollLine) []PayrollLine{
		"negative hours":    func(l []PayrollLine) []PayrollLine { l[0].NightHours = -1; return l },
		"impossible hours":  func(l []PayrollLine) []PayrollLine { l[0].BaseHours = 745; return l },
		"negative amount":   func(l []PayrollLine) []PayrollLine { l[0].AllowanceRupiah = -1; return l },
		"negative gross":    func(l []PayrollLine) []PayrollLine { l[1].GrossRupiah = -1; return l },
		"overflowing gross": func(l []PayrollLine) []PayrollLine { l[1].GrossRupiah = 1 << 62; return l },
		"duplicate guard":   func(l []PayrollLine) []PayrollLine { return append(l, l[0]) },
		"unknown guard":     func(l []PayrollLine) []PayrollLine { l[0].GuardID = "g9"; return l },
		"missing guard":     func(l []PayrollLine) []PayrollLine { return l[:1] },
		"no lines":          func([]PayrollLine) []PayrollLine { return nil },
		"another site":      func(l []PayrollLine) []PayrollLine { l[0].SiteID = "s2"; return l },
	} {
		_, err := NormalizeOverride("s1", overrideLines(), edit(overrideLines()))
		var se *service.Error
		if !errors.As(err, &se) || se.Code != "override_lines_invalid" {
			t.Errorf("%s: got %v, want override_lines_invalid", name, err)
		}
	}
}
