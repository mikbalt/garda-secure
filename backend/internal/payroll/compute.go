package payroll

import (
	"math"
	"sort"
	"time"

	"github.com/securepatrol/backend/internal/repository"
)

// PayrollLine is one guard's figures for a recap run. Hour fields are float
// rounded once at column end; rupiah fields are int64 (no float on money).
// No base pay rate exists yet, so GrossRupiah is the allowance total until a
// later PR adds base rates (architect brief §3).
type PayrollLine struct {
	GuardID         string  `json:"guard_id"`
	SiteID          string  `json:"site_id"`
	BaseHours       float64 `json:"base_hours"`
	OvertimeHours   float64 `json:"overtime_hours"`
	NightHours      float64 `json:"night_hours"`
	HolidayHours    float64 `json:"holiday_hours"`
	AllowanceRupiah int64   `json:"allowance_rupiah"`
	GrossRupiah     int64   `json:"gross_rupiah"`
}

// Totals sums the lines of a run.
type Totals struct {
	Guards          int     `json:"guards"`
	BaseHours       float64 `json:"base_hours"`
	OvertimeHours   float64 `json:"overtime_hours"`
	NightHours      float64 `json:"night_hours"`
	HolidayHours    float64 `json:"holiday_hours"`
	AllowanceRupiah int64   `json:"allowance_rupiah"`
	GrossRupiah     int64   `json:"gross_rupiah"`
}

// Compute buckets each guard's shifts into base, overtime (daily threshold),
// night-window and holiday hours, sums their shift allowances, and totals the
// rupiah gross. Rounding is half-up: once per column on each line (hours) and
// once at the grand total (D-134, laziness note).
func Compute(shifts []repository.RecapShift, rules RuleSet, cal HolidayCalendar, loc *time.Location) ([]PayrollLine, Totals) {
	if loc == nil {
		loc = time.UTC
	}
	// Index per guard. Site comes from the rule set scope (one site per run).
	type bucket struct {
		dayHours map[string]float64 // local date -> hours
		base     float64
		night    float64
		holiday  float64
		allowRp  int64
	}
	byGuard := map[string]*bucket{}
	for _, s := range shifts {
		b := byGuard[s.GuardID]
		if b == nil {
			b = &bucket{dayHours: map[string]float64{}}
			byGuard[s.GuardID] = b
		}
		b.base += s.Hours
		day := s.Start.In(loc).Format("2006-01-02")
		b.dayHours[day] += s.Hours

		b.night += nightHours(s, rules.NightDiff(s.GuardID), loc)

		if cal.IsHoliday(s.Start.In(loc)) {
			b.holiday += s.Hours
		}

		if a := rules.ShiftAllowance(s.GuardID); a.AmountRupiah > 0 {
			if appliesToShift(a, s, cal, rules.NightDiff(s.GuardID), loc) {
				b.allowRp += a.AmountRupiah
			}
		}
	}

	guardIDs := make([]string, 0, len(byGuard))
	for g := range byGuard {
		guardIDs = append(guardIDs, g)
	}
	sort.Strings(guardIDs)

	lines := make([]PayrollLine, 0, len(guardIDs))
	var tot Totals
	for _, g := range guardIDs {
		b := byGuard[g]
		ot := 0.0
		if daily := rules.OvertimeDaily(g); daily.ThresholdHours > 0 {
			for _, h := range b.dayHours {
				if h > daily.ThresholdHours {
					ot += h - daily.ThresholdHours
				}
			}
		}
		line := PayrollLine{
			GuardID:         g,
			SiteID:          rules.SiteID,
			BaseHours:       round1(b.base),
			OvertimeHours:   round1(ot),
			NightHours:      round1(b.night),
			HolidayHours:    round1(b.holiday),
			AllowanceRupiah: b.allowRp,
		}
		line.GrossRupiah = line.AllowanceRupiah
		lines = append(lines, line)
		tot.BaseHours += b.base
		tot.OvertimeHours += ot
		tot.NightHours += b.night
		tot.HolidayHours += b.holiday
		tot.AllowanceRupiah += b.allowRp
	}
	tot.Guards = len(lines)
	tot.BaseHours = round1(tot.BaseHours)
	tot.OvertimeHours = round1(tot.OvertimeHours)
	tot.NightHours = round1(tot.NightHours)
	tot.HolidayHours = round1(tot.HolidayHours)
	tot.GrossRupiah = tot.AllowanceRupiah
	return lines, tot
}

// nightHours returns the portion of a shift falling in the night-diff window,
// in site-local time. The window may wrap midnight (e.g. 22:00 to 05:00).
func nightHours(s repository.RecapShift, night Params, loc *time.Location) float64 {
	if night.WindowStart == "" || night.WindowEnd == "" {
		return 0
	}
	ws, ok1 := hhmmToMinutes(night.WindowStart)
	we, ok2 := hhmmToMinutes(night.WindowEnd)
	if !ok1 || !ok2 {
		return 0
	}
	start := s.Start.In(loc)
	end := start.Add(time.Duration(s.Hours * float64(time.Hour)))
	// Walk each local calendar day the shift touches and intersect with the
	// window in that day's local minutes. Wrapping windows become two spans.
	var total time.Duration
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	for ; !day.After(end); day = day.AddDate(0, 0, 1) {
		spans := windowSpans(day, ws, we)
		for _, sp := range spans {
			total += overlap(start, end, sp[0], sp[1])
		}
	}
	return total.Hours()
}

func windowSpans(day time.Time, startMin, endMin int) [][2]time.Time {
	s := day.Add(time.Duration(startMin) * time.Minute)
	e := day.Add(time.Duration(endMin) * time.Minute)
	if endMin > startMin {
		return [][2]time.Time{{s, e}}
	}
	// Wraps midnight: [start, 24:00) and [00:00, end).
	return [][2]time.Time{
		{s, day.AddDate(0, 0, 1)},
		{day, e},
	}
}

func overlap(a1, a2, b1, b2 time.Time) time.Duration {
	if a1.Before(b1) {
		a1 = b1
	}
	if a2.After(b2) {
		a2 = b2
	}
	if a2.After(a1) {
		return a2.Sub(a1)
	}
	return 0
}

func appliesToShift(a Params, s repository.RecapShift, cal HolidayCalendar, night Params, loc *time.Location) bool {
	switch a.AppliesTo {
	case "every_shift":
		return true
	case "holiday":
		return cal.IsHoliday(s.Start.In(loc))
	case "night":
		return nightHours(s, night, loc) > 0
	}
	return false
}

func hhmmToMinutes(s string) (int, bool) {
	if !isHHMM(s) {
		return 0, false
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	return h*60 + m, true
}

// round1 rounds half-away-from-zero to one decimal place. math.Round is
// half-away-from-zero, which matches half-up for non-negative values; hours
// are never negative here.
func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
