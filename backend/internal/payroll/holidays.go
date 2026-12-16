package payroll

import "time"

// HolidayCalendar is the set of local calendar dates treated as holidays for
// the holiday_multiplier rule. PR 2 bundles ID 2026 and 2027 public holidays
// in Go; PR 4 will replace this with a DB-backed public_holidays table so an
// operator can seed a new year without a code change (architect §7).
type HolidayCalendar struct {
	dates map[string]struct{}
}

func (c HolidayCalendar) IsHoliday(localDay time.Time) bool {
	if c.dates == nil {
		return false
	}
	_, ok := c.dates[localDay.Format("2006-01-02")]
	return ok
}

// BundledHolidays holds the ID 2026 and 2027 public holidays (fixed-date
// subset of the Kemenko PMK SKB 3 Menteri calendar). Movable religious days
// are omitted on purpose: an operator cannot derive them from code. PR 4
// replaces this with the client-overridable public_holidays table.
// shortcut: fixed dates only, upgrade when migration 026 seeds the full year.
func BundledHolidays() HolidayCalendar {
	days := []string{
		"2026-01-01", // Tahun Baru
		"2026-02-17", // Tahun Baru Imlek
		"2026-05-01", // Hari Buruh
		"2026-06-01", // Hari Lahir Pancasila
		"2026-08-17", // Hari Kemerdekaan RI
		"2026-12-25", // Hari Natal
		"2027-01-01",
		"2027-02-06",
		"2027-05-01",
		"2027-06-01",
		"2027-08-17",
		"2027-12-25",
	}
	m := make(map[string]struct{}, len(days))
	for _, d := range days {
		m[d] = struct{}{}
	}
	return HolidayCalendar{dates: m}
}

// NewHolidayCalendar builds a calendar from the given local-date strings
// ("YYYY-MM-DD"); used by tests and by PR 4's DB-backed loader.
func NewHolidayCalendar(dates []string) HolidayCalendar {
	m := make(map[string]struct{}, len(dates))
	for _, d := range dates {
		m[d] = struct{}{}
	}
	return HolidayCalendar{dates: m}
}
