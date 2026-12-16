package handler

import (
	"encoding/json"

	"github.com/gofiber/fiber/v2"

	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// What a client user is sent of a record (D-141). Each function copies the
// allowed fields one by one, so a field added to a record stays blank for
// clients until it is added here; TestClientViewCoversEveryField then asks for
// that choice. Keys stay in the JSON, only the values are blank.

// clientView: a web caller without a staff role. Tablets are excluded: they
// share GET /patrol/sessions/:id.
func clientView(c *fiber.Ctx) bool {
	return middleware.GetDevice(c) == nil && hidesEmployeeIDs(c)
}

// clientRows applies one of the functions below to a list in place.
func clientRows[T any](rows []T, view func(T) T) {
	for i := range rows {
		rows[i] = view(rows[i])
	}
}

func clientSite(s model.Site) model.Site {
	config, _ := json.Marshal(map[string]string{"language": s.Config().Language})
	return model.Site{
		ID: s.ID, Name: s.Name, ClientOrgID: s.ClientOrgID, Address: s.Address, Timezone: s.Timezone,
		ConfigJSON: config, Active: s.Active, CreatedAt: s.CreatedAt,
	}
}

func clientAttendance(r repository.DailyAttendanceRow) repository.DailyAttendanceRow {
	return repository.DailyAttendanceRow{
		ShiftID: r.ShiftID, GuardID: r.GuardID, GuardName: r.GuardName, ShiftStart: r.ShiftStart, ShiftEnd: r.ShiftEnd,
		AttendanceID: r.AttendanceID, Status: r.Status, ClockInAt: r.ClockInAt, ClockOutAt: r.ClockOutAt,
		LateMinutes: r.LateMinutes, EarlyOutMinutes: r.EarlyOutMinutes, HoursWorked: r.HoursWorked, Flags: []string{},
	}
}

func clientSessionRow(r repository.SessionSummaryRow) repository.SessionSummaryRow {
	return repository.SessionSummaryRow{
		SessionID: r.SessionID, RouteID: r.RouteID, RouteName: r.RouteName, GuardID: r.GuardID, GuardName: r.GuardName,
		StartedAt: r.StartedAt, EndedAt: r.EndedAt, Status: r.Status, TotalCheckpoints: r.TotalCheckpoints,
		ScannedCount: r.ScannedCount, SLABreaches: r.SLABreaches, CompletionPct: r.CompletionPct, Flags: []string{},
		ExpectationID: r.ExpectationID, DueAt: r.DueAt, LateStart: r.LateStart,
	}
}

func clientProgress(p service.SessionProgress) service.SessionProgress {
	s := p.Session
	out := service.SessionProgress{
		Session: model.PatrolSession{
			ID: s.ID, RouteID: s.RouteID, SiteID: s.SiteID, GuardID: s.GuardID, StartedAt: s.StartedAt,
			EndedAt: s.EndedAt, Status: s.Status, CreatedAt: s.CreatedAt, Flags: []string{},
		},
		RouteName: p.RouteName, Checkpoints: make([]service.CheckpointProgress, len(p.Checkpoints)),
		Total: p.Total, Scanned: p.Scanned, CompletionPct: p.CompletionPct, NextIndex: p.NextIndex,
	}
	for i, cp := range p.Checkpoints {
		// The checkpoint itself is as in GET /patrol/routes, QR code included (D-066).
		out.Checkpoints[i] = service.CheckpointProgress{
			Checkpoint: cp.Checkpoint, ScanID: cp.ScanID, ScannedAt: cp.ScannedAt, Method: cp.Method,
			ScannedBy: cp.ScannedBy, DueAt: cp.DueAt, Status: cp.Status,
		}
	}
	return out
}

func clientIncident(i model.Incident) model.Incident {
	return model.Incident{
		ID: i.ID, SiteID: i.SiteID, GuardID: i.GuardID, GuardName: i.GuardName, Type: i.Type, Severity: i.Severity,
		Description: i.Description, PhotoObjectKeys: i.PhotoObjectKeys, Location: i.Location, Status: i.Status,
		OccurredAt: i.OccurredAt, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, ReceivedAt: i.ReceivedAt,
		Flags: []string{}, GPSLat: i.GPSLat, GPSLng: i.GPSLng, Amended: i.Amended, OriginalType: i.OriginalType,
		OriginalSeverity: i.OriginalSeverity, OriginalDescription: i.OriginalDescription, OriginalLocation: i.OriginalLocation,
	}
}

// clientAmendment shows that a record was amended, what changed and when, not
// by whom or why.
func clientAmendment(a model.IncidentAmendment) model.IncidentAmendment {
	return model.IncidentAmendment{ID: a.ID, IncidentID: a.IncidentID, Changes: a.Changes, CreatedAt: a.CreatedAt}
}

func clientFloorplan(f model.Floorplan) model.Floorplan {
	return model.Floorplan{
		ID: f.ID, SiteID: f.SiteID, Name: f.Name, ObjectKey: f.ObjectKey, ContentType: f.ContentType,
		Width: f.Width, Height: f.Height, SizeBytes: f.SizeBytes, CreatedAt: f.CreatedAt, URL: f.URL,
	}
}

func clientSummary(d repository.DashboardSummary) repository.DashboardSummary {
	return repository.DashboardSummary{
		ShiftsToday: d.ShiftsToday, AttendedToday: d.AttendedToday, AbsentToday: d.AbsentToday,
		ActivePatrols: d.ActivePatrols, OpenIncidents: d.OpenIncidents,
		WeeklyAttendance: d.WeeklyAttendance, IncidentsBySeverity: d.IncidentsBySeverity,
	}
}
