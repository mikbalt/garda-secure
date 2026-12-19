package payroll

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
)

func mustRawParams(t *testing.T, k RuleKind, in Params) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	_, norm, err := ParseParams(k, b)
	if err != nil {
		t.Fatal(err)
	}
	return norm
}

func mkRule(id, client string, site, group *string, kind RuleKind, p json.RawMessage, from time.Time) model.PayrollRule {
	return model.PayrollRule{
		ID: id, ClientID: client, SiteID: site, GuardGroupID: group,
		RuleKind: string(kind), Params: p, ValidFrom: from,
	}
}

// shift is a 2026-02 shift starting at 08:00 WIB (UTC+7). Hours sets the span.
func shift(guardID string, dayOfMonth int, hours float64) repository.RecapShift {
	start := time.Date(2026, 2, dayOfMonth, 8, 0, 0, 0, time.UTC)
	return repository.RecapShift{GuardID: guardID, Start: start, Status: "present", Hours: hours}
}

// nightShift starts at 20:00 UTC (03:00 next day WIB) so the night window
// 22:00-05:00 WIB catches part of it.
func nightShift(guardID string, dayOfMonth int, hours float64) repository.RecapShift {
	start := time.Date(2026, 2, dayOfMonth, 15, 0, 0, 0, time.UTC) // 22:00 WIB
	return repository.RecapShift{GuardID: guardID, Start: start, Status: "present", Hours: hours}
}

// TestComputeCoversEveryRuleKind runs Compute against each PR 1 rule kind and
// asserts the matching PayrollLine field changed (D-134 gate item).
func TestComputeCoversEveryRuleKind(t *testing.T) {
	client, site := "c1", "s1"
	loc, _ := time.LoadLocation("Asia/Jakarta")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	baseShifts := []repository.RecapShift{shift("g1", 2, 9)} // Mon 2026-02-02 WIB

	t.Run("no rules: system defaults apply (OT above 8h, night window 22-05)", func(t *testing.T) {
		rs := NewRuleSet(nil, client, site, from)
		lines, _ := Compute(baseShifts, rs, HolidayCalendar{}, loc)
		if len(lines) != 1 || lines[0].BaseHours != 9 || lines[0].OvertimeHours != 1 || lines[0].AllowanceRupiah != 0 {
			t.Fatalf("system defaults: %+v", lines)
		}
	})

	t.Run("overtime_daily above threshold", func(t *testing.T) {
		rows := []model.PayrollRule{mkRule("r1", client, nil, nil, OvertimeDaily,
			mustRawParams(t, OvertimeDaily, Params{ThresholdHours: 8, Multiplier: 1.5}), from)}
		rs := NewRuleSet(rows, client, site, from)
		lines, _ := Compute(baseShifts, rs, HolidayCalendar{}, loc)
		if lines[0].OvertimeHours != 1 {
			t.Fatalf("overtime_daily: want 1h OT, got %+v", lines[0])
		}
	})

	t.Run("night_diff picks hours in window", func(t *testing.T) {
		rows := []model.PayrollRule{mkRule("r2", client, nil, nil, NightDiff,
			mustRawParams(t, NightDiff, Params{WindowStart: "22:00", WindowEnd: "05:00", Multiplier: 1.25}), from)}
		rs := NewRuleSet(rows, client, site, from)
		lines, _ := Compute([]repository.RecapShift{nightShift("g1", 2, 7)}, rs, HolidayCalendar{}, loc)
		if lines[0].NightHours <= 0 {
			t.Fatalf("night_diff: want non-zero NightHours, got %+v", lines[0])
		}
	})

	t.Run("holiday calendar marks whole shift", func(t *testing.T) {
		rs := NewRuleSet(nil, client, site, from)
		cal := NewHolidayCalendar([]string{"2026-02-02"})
		lines, _ := Compute(baseShifts, rs, cal, loc)
		if lines[0].HolidayHours != 9 {
			t.Fatalf("holiday hours: want 9h, got %+v", lines[0])
		}
	})

	t.Run("shift_allowance pays per shift", func(t *testing.T) {
		rows := []model.PayrollRule{mkRule("r4", client, nil, nil, ShiftAllowance,
			mustRawParams(t, ShiftAllowance, Params{AmountRupiah: 25000, AppliesTo: "every_shift"}), from)}
		rs := NewRuleSet(rows, client, site, from)
		lines, totals := Compute(baseShifts, rs, HolidayCalendar{}, loc)
		if lines[0].AllowanceRupiah != 25000 || totals.GrossRupiah != 25000 {
			t.Fatalf("shift_allowance: want 25000, got %+v / %+v", lines[0], totals)
		}
	})

	t.Run("shift_allowance applies_to=holiday skips non-holiday", func(t *testing.T) {
		rows := []model.PayrollRule{mkRule("r5", client, nil, nil, ShiftAllowance,
			mustRawParams(t, ShiftAllowance, Params{AmountRupiah: 25000, AppliesTo: "holiday"}), from)}
		rs := NewRuleSet(rows, client, site, from)
		lines, _ := Compute(baseShifts, rs, HolidayCalendar{}, loc)
		if lines[0].AllowanceRupiah != 0 {
			t.Fatalf("holiday-only allowance should be 0 on non-holiday, got %+v", lines[0])
		}
	})
}

// TestEveryAcceptedRuleKindIsApplied: a rule of each kind in Kinds, with
// params away from the system default, changes the recap. A kind that can be
// saved but has no effect on pay fails here (TAQ-81).
func TestEveryAcceptedRuleKindIsApplied(t *testing.T) {
	client, site := "c1", "s1"
	loc, _ := time.LoadLocation("Asia/Jakarta")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	shifts := []repository.RecapShift{shift("g1", 2, 9)} // 15:00-24:00 WIB
	proof := map[RuleKind]Params{
		OvertimeDaily:  {ThresholdHours: 6, Multiplier: 1.5},
		NightDiff:      {WindowStart: "15:00", WindowEnd: "16:00", Multiplier: 1.25},
		ShiftAllowance: {AmountRupiah: 25000, AppliesTo: "every_shift"},
	}
	base, _ := Compute(shifts, NewRuleSet(nil, client, site, from), HolidayCalendar{}, loc)
	for _, k := range Kinds {
		p, ok := proof[k]
		if !ok {
			t.Errorf("%s: accepted kind has no proof that Compute applies it", k)
			continue
		}
		rows := []model.PayrollRule{mkRule("r", client, nil, nil, k, mustRawParams(t, k, p), from)}
		got, _ := Compute(shifts, NewRuleSet(rows, client, site, from), HolidayCalendar{}, loc)
		if reflect.DeepEqual(got, base) {
			t.Errorf("%s: rule saved but the recap did not change: %+v", k, got)
		}
	}
}

// TestRuleSetHashIsDeterministic: reordering rows produces the same hash; a
// rule edit produces a different one (D-134 gate item).
func TestRuleSetHashIsDeterministic(t *testing.T) {
	client, site := "c1", "s1"
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rowA := mkRule("a", client, nil, nil, OvertimeDaily,
		mustRawParams(t, OvertimeDaily, Params{ThresholdHours: 8, Multiplier: 1.5}), from)
	rowB := mkRule("b", client, nil, nil, ShiftAllowance,
		mustRawParams(t, ShiftAllowance, Params{AmountRupiah: 25000, AppliesTo: "every_shift"}), from)

	h1 := NewRuleSet([]model.PayrollRule{rowA, rowB}, client, site, from).Hash()
	h2 := NewRuleSet([]model.PayrollRule{rowB, rowA}, client, site, from).Hash()
	if h1 != h2 {
		t.Fatalf("hash depends on input order: %s vs %s", h1, h2)
	}

	edited := rowA
	edited.Params = mustRawParams(t, OvertimeDaily, Params{ThresholdHours: 7, Multiplier: 1.75})
	h3 := NewRuleSet([]model.PayrollRule{edited, rowB}, client, site, from).Hash()
	if h3 == h1 {
		t.Fatalf("hash unchanged after rule edit")
	}
}

// TestRuleSetFiltersByValidity: a rule valid in the future is not part of the
// snapshot. This is how a mid-month rule edit stays out of the current recap.
func TestRuleSetFiltersByValidity(t *testing.T) {
	client, site := "c1", "s1"
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mar := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	active := mkRule("active", client, nil, nil, OvertimeDaily,
		mustRawParams(t, OvertimeDaily, Params{ThresholdHours: 8, Multiplier: 1.5}), jan)
	future := mkRule("future", client, nil, nil, OvertimeDaily,
		mustRawParams(t, OvertimeDaily, Params{ThresholdHours: 10, Multiplier: 2.0}), mar)

	rs := NewRuleSet([]model.PayrollRule{active, future}, client, site, jan)
	if len(rs.Rows) != 1 || rs.Rows[0].ID != "active" {
		t.Fatalf("future row leaked: %+v", rs.Rows)
	}
	if rs.OvertimeDaily("g1").ThresholdHours != 8 {
		t.Fatalf("resolved OT threshold = %v, want 8", rs.OvertimeDaily("g1").ThresholdHours)
	}
}

// TestComputeTotalsSumLines: totals are the sum of per-line fields (D-134
// half-up rounding note; fractional sums get rounded at the total only).
func TestComputeTotalsSumLines(t *testing.T) {
	client, site := "c1", "s1"
	loc, _ := time.LoadLocation("Asia/Jakarta")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := []model.PayrollRule{mkRule("r1", client, nil, nil, ShiftAllowance,
		mustRawParams(t, ShiftAllowance, Params{AmountRupiah: 25000, AppliesTo: "every_shift"}), from)}
	rs := NewRuleSet(rows, client, site, from)
	shifts := []repository.RecapShift{shift("g1", 2, 8), shift("g2", 3, 4)}
	lines, totals := Compute(shifts, rs, HolidayCalendar{}, loc)
	if totals.Guards != 2 || totals.BaseHours != 12 || totals.AllowanceRupiah != 50000 {
		t.Fatalf("totals wrong: %+v (lines=%+v)", totals, lines)
	}
}
