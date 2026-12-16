package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SiteOverview is one site on the vendor overview (D-142). Shared figures are
// counted as in DashboardSummary, so a row agrees with the page it opens.
type SiteOverview struct {
	SiteID          string          `json:"site_id"`
	SiteName        string          `json:"site_name"`
	Client          *OverviewClient `json:"client"`
	OpenIncidents   int             `json:"open_incidents"`
	MissedPatrols   int             `json:"missed_patrols"`
	AbsentGuards    int             `json:"absent_guards"`
	ShiftsToday     int             `json:"shifts_today"`
	ActivePatrols   int             `json:"active_patrols"`
	SLABreaches     int             `json:"sla_breaches"`  // patrols started today
	ActiveGuards    int             `json:"active_guards"` // who work at the site
	LastSealedMonth *string         `json:"last_sealed_month"`
}

// OverviewClient is the client company of a site.
type OverviewClient struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SitesOverview counts for every listed site; from[i] and to[i] bound today in
// the time zone of siteIDs[i]. A payroll month counts as sealed only when that
// happened after it ended: opening the report seals a running month too.
//
// shortcut: open incidents reads a site's whole incident history, and a cold
// cache was not measured (warm, a year of data: p95 21 ms for 10 sites, 157 ms
// for 100). When the endpoint passes 500 ms at p95, add CREATE INDEX
// idx_incidents_open ON incidents(site_id) WHERE status <> 'resolved'.
func SitesOverview(ctx context.Context, db DBTX, siteIDs []string, from, to []time.Time) ([]SiteOverview, error) {
	rows, err := db.Query(ctx, `
		SELECT s.id, s.name, c.id, c.name,
		  (SELECT COUNT(*) FROM incidents i WHERE i.site_id = s.id AND i.status <> 'resolved'),
		  (SELECT COUNT(*) FROM patrol_expectations e
		    WHERE e.site_id = s.id AND e.due_at >= d.day_from AND e.due_at < d.day_to AND e.status = 'missed'),
		  (SELECT COUNT(*) FROM shifts sh JOIN attendance_records a ON a.shift_id = sh.id
		    WHERE sh.site_id = s.id AND sh.start_time >= d.day_from AND sh.start_time < d.day_to AND a.status = 'absent'),
		  (SELECT COUNT(*) FROM shifts sh WHERE sh.site_id = s.id AND sh.start_time >= d.day_from AND sh.start_time < d.day_to),
		  (SELECT COUNT(*) FROM patrol_sessions ps WHERE ps.site_id = s.id AND ps.status = 'in_progress'),
		  (SELECT COUNT(*) FROM sla_breaches b JOIN patrol_sessions ps ON ps.id = b.session_id
		    WHERE ps.site_id = s.id AND ps.started_at >= d.day_from AND ps.started_at < d.day_to),
		  (SELECT COUNT(*) FROM guards g WHERE g.status = 'active' AND `+worksAt("s.id")+`),
		  (SELECT to_char(MAX(r.period_month), 'YYYY-MM') FROM recap_runs r
		    WHERE r.site_id = s.id AND r.closed_at >= (r.period_month + interval '1 month') AT TIME ZONE s.timezone)
		FROM unnest($1::uuid[], $2::timestamptz[], $3::timestamptz[]) AS d(site_id, day_from, day_to)
		JOIN sites s ON s.id = d.site_id
		LEFT JOIN client_orgs c ON c.id = s.client_org_id
		ORDER BY s.name, s.id`, siteIDs, from, to)
	if err != nil {
		return nil, fmt.Errorf("SitesOverview: %w", err)
	}
	return collect(rows, func(r pgx.Rows) (SiteOverview, error) {
		var o SiteOverview
		var clientID, clientName *string
		err := r.Scan(&o.SiteID, &o.SiteName, &clientID, &clientName, &o.OpenIncidents, &o.MissedPatrols, &o.AbsentGuards,
			&o.ShiftsToday, &o.ActivePatrols, &o.SLABreaches, &o.ActiveGuards, &o.LastSealedMonth)
		if clientID != nil && clientName != nil {
			o.Client = &OverviewClient{*clientID, *clientName}
		}
		return o, err
	})
}
