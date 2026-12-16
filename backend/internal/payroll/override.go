package payroll

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// Upper bounds of a corrected line: the hours of a 31-day month, and an amount
// whose sum over any site stays far from int64 (and JavaScript) limits.
const (
	maxLineHours  = 744
	maxLineRupiah = 1_000_000_000_000
)

// overriddenClose rebuilds a corrected month from its latest override. The
// stored lines must still hash to the sealed totals_hash.
func overriddenClose(run *repository.RecapRun, after json.RawMessage) (Close, error) {
	var lines []PayrollLine
	if err := json.Unmarshal(after, &lines); err != nil {
		return Close{}, fmt.Errorf("override lines of run %s: %w", run.ID, err)
	}
	totals := TotalsOfLines(lines)
	hash := TotalsDigest(lines, totals)
	if run.TotalsHash == nil || *run.TotalsHash != hash {
		return Close{}, fmt.Errorf("override lines of run %s do not match its sealed totals_hash", run.ID)
	}
	return Close{RunID: run.ID, RuleSetHash: run.RuleSetHash, TotalsHash: hash, Lines: lines, Totals: totals, Overridden: true}, nil
}

// TotalsOfLines sums corrected lines, gross included as the admin set it.
func TotalsOfLines(lines []PayrollLine) Totals {
	t := Totals{Guards: len(lines)}
	for _, l := range lines {
		t.BaseHours += l.BaseHours
		t.OvertimeHours += l.OvertimeHours
		t.NightHours += l.NightHours
		t.HolidayHours += l.HolidayHours
		t.AllowanceRupiah += l.AllowanceRupiah
		t.GrossRupiah += l.GrossRupiah
	}
	t.BaseHours = round1(t.BaseHours)
	t.OvertimeHours = round1(t.OvertimeHours)
	t.NightHours = round1(t.NightHours)
	t.HolidayHours = round1(t.HolidayHours)
	return t
}

// NormalizeOverride checks an admin's lines against the current ones and
// returns them in canonical form (by guard, hours to one decimal). A
// correction changes figures only: it holds exactly the guards of the recap,
// so nobody is paid by a typo or dropped by omission.
func NormalizeOverride(siteID string, before, after []PayrollLine) ([]PayrollLine, error) {
	invalid := func(format string, args ...any) error {
		return service.BadRequest("override_lines_invalid", format, args...).WithField("after_lines")
	}
	missing := make(map[string]bool, len(before))
	for _, l := range before {
		missing[l.GuardID] = true
	}
	out := slices.Clone(after)
	for i := range out {
		l := &out[i]
		if !missing[l.GuardID] {
			return nil, invalid("guard %q is not in this recap or is listed twice", l.GuardID)
		}
		delete(missing, l.GuardID)
		if l.SiteID != siteID {
			return nil, invalid("guard %q: the line belongs to another site", l.GuardID)
		}
		for _, h := range []*float64{&l.BaseHours, &l.OvertimeHours, &l.NightHours, &l.HolidayHours} {
			if *h < 0 || *h > maxLineHours {
				return nil, invalid("guard %q: hours must be between 0 and %d", l.GuardID, maxLineHours)
			}
			*h = round1(*h)
		}
		for _, rp := range []int64{l.AllowanceRupiah, l.GrossRupiah} {
			if rp < 0 || rp > maxLineRupiah {
				return nil, invalid("guard %q: amounts must be between 0 and %d", l.GuardID, maxLineRupiah)
			}
		}
	}
	if len(missing) > 0 {
		return nil, invalid("%d guard(s) of the recap are missing", len(missing))
	}
	slices.SortFunc(out, func(a, b PayrollLine) int { return strings.Compare(a.GuardID, b.GuardID) })
	return out, nil
}
