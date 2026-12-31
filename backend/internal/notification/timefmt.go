package notification

import (
	"fmt"
	"time"

	"github.com/securepatrol/backend/internal/model"
)

// Go's layouts only know English month names.
var idMonths = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// FormatDate renders t as a date in the site's zone and notification language
// ("22 Desember 2026" / "22 December 2026").
func FormatDate(t time.Time, site *model.Site) string {
	t = t.In(site.Location())
	if site.Config().Language == "en" {
		return t.Format("02 January 2006")
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), idMonths[t.Month()-1], t.Year())
}

// FormatClock renders t as a time of day in the site's zone and language
// ("18.37" / "18:37").
func FormatClock(t time.Time, site *model.Site) string {
	t = t.In(site.Location())
	if site.Config().Language == "en" {
		return t.Format("15:04")
	}
	return t.Format("15.04")
}

// FormatDateTime renders t as date and time in the site's zone and language
// ("22 Desember 2026 pukul 18.37" / "22 December 2026 18:37").
func FormatDateTime(t time.Time, site *model.Site) string {
	if site.Config().Language == "en" {
		return FormatDate(t, site) + " " + FormatClock(t, site)
	}
	return FormatDate(t, site) + " pukul " + FormatClock(t, site)
}
