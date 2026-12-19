package payroll

import "time"

// HolidayCalendar is the set of local calendar dates treated as holidays for
// holiday hours and holiday shift allowances (repository.ClientHolidays, D-136).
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

// NewHolidayCalendar builds a calendar from local-date strings ("YYYY-MM-DD").
func NewHolidayCalendar(dates []string) HolidayCalendar {
	m := make(map[string]struct{}, len(dates))
	for _, d := range dates {
		m[d] = struct{}{}
	}
	return HolidayCalendar{dates: m}
}
