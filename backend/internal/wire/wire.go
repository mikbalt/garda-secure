// Package wire holds the JSON bodies the tablet sends, as named types.
// cmd/apigen turns them into mobile/lib/shared/models/wire.g.dart, and
// golden_test.go pins their encoding in testdata/api_contracts. The handlers
// stay the trust boundary: they decode leniently and validate every field.
package wire

import "time"

// Tablet lists every JSON body the tablet sends. apigen emits each as a Dart
// class; golden_test.go requires a full and a minimal sample of each.
var Tablet = []any{
	ClockInBody{},
	ClockOutBody{},
	StartSessionBody{},
	ScanBody{},
	EndSessionBody{},
	IncidentBody{},
	DefectBody{},
	VisitorBody{},
	VisitorExitBody{},
	SosBody{},
	RegisterDeviceBody{},
	GuardSessionBody{},
	PushTokenBody{},
	TelemetryBody{},
}

// ClockInBody is POST /attendance/clock-in (handler/attendance.go clockIn).
// omitempty only shapes Go's encoding of the golden; decoding ignores it.
type ClockInBody struct {
	ID              *string    `json:"id,omitempty"`
	ClockInAt       *time.Time `json:"clock_in_at,omitempty"`
	SelfieObjectKey *string    `json:"selfie_object_key,omitempty"`
	GPSLat          *float64   `json:"gps_lat,omitempty"`
	GPSLng          *float64   `json:"gps_lng,omitempty"`
}

// ClockOutBody is POST /attendance/clock-out (handler/attendance.go clockOut).
type ClockOutBody struct {
	AttendanceID *string    `json:"attendance_id,omitempty"`
	ClockOutAt   *time.Time `json:"clock_out_at,omitempty"`
	GPSLat       *float64   `json:"gps_lat,omitempty"`
	GPSLng       *float64   `json:"gps_lng,omitempty"`
}

// StartSessionBody is POST /patrol/sessions (handler/patrol.go startSession).
type StartSessionBody struct {
	ID        *string    `json:"id,omitempty"`
	RouteID   string     `json:"route_id"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

// ScanBody is POST /patrol/sessions/:id/scans (handler/patrol.go recordScan).
// The tablet sends one of checkpoint_id, qr_code and qr_payload; omitempty
// keeps the others out of its body.
type ScanBody struct {
	ID             *string    `json:"id,omitempty"`
	CheckpointID   string     `json:"checkpoint_id,omitempty"`
	QRCode         string     `json:"qr_code,omitempty"`
	QRPayload      string     `json:"qr_payload,omitempty"`
	Method         string     `json:"method"`
	PhotoObjectKey *string    `json:"photo_object_key,omitempty"`
	ScannedAt      *time.Time `json:"scanned_at,omitempty"`
	GPSLat         *float64   `json:"gps_lat,omitempty"`
	GPSLng         *float64   `json:"gps_lng,omitempty"`
}

// EndSessionBody is POST /patrol/sessions/:id/end (handler/patrol.go endSession).
type EndSessionBody struct {
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	Abandoned bool       `json:"abandoned"`
}

// IncidentBody is POST /incidents (handler/incidents.go createIncident).
type IncidentBody struct {
	ID              *string    `json:"id,omitempty"`
	Type            string     `json:"type"`
	Severity        string     `json:"severity"`
	Description     *string    `json:"description,omitempty"`
	Location        *string    `json:"location,omitempty"`
	PhotoObjectKeys []string   `json:"photo_object_keys"`
	OccurredAt      *time.Time `json:"occurred_at,omitempty"`
	GPSLat          *float64   `json:"gps_lat,omitempty"`
	GPSLng          *float64   `json:"gps_lng,omitempty"`
}

// DefectBody is POST /defects (handler/incidents.go createDefect).
type DefectBody struct {
	ID             *string    `json:"id,omitempty"`
	DefectType     *string    `json:"defect_type,omitempty"`
	Location       *string    `json:"location,omitempty"`
	Description    *string    `json:"description,omitempty"`
	PhotoObjectKey *string    `json:"photo_object_key,omitempty"`
	ReportedAt     *time.Time `json:"reported_at,omitempty"`
}

// VisitorBody is POST /visitors (handler/incidents.go createVisitor).
type VisitorBody struct {
	ID             *string    `json:"id,omitempty"`
	VisitorName    string     `json:"visitor_name"`
	IDType         *string    `json:"id_type,omitempty"`
	IDNumber       *string    `json:"id_number,omitempty"`
	Plate          *string    `json:"plate,omitempty"`
	HostName       *string    `json:"host_name,omitempty"`
	EntryAt        *time.Time `json:"entry_at,omitempty"`
	Purpose        *string    `json:"purpose,omitempty"`
	PhotoObjectKey *string    `json:"photo_object_key,omitempty"`
}

// VisitorExitBody is POST /visitors/:id/exit (handler/incidents.go visitorExit).
type VisitorExitBody struct {
	ExitAt *time.Time `json:"exit_at,omitempty"`
}

// SosBody is POST /sos (handler/incidents.go createSos).
type SosBody struct {
	ID      *string    `json:"id,omitempty"`
	FiredAt *time.Time `json:"fired_at,omitempty"`
	GPSLat  *float64   `json:"gps_lat,omitempty"`
	GPSLng  *float64   `json:"gps_lng,omitempty"`
}

// RegisterDeviceBody is POST /device/register (handler/admin.go registerDevice).
type RegisterDeviceBody struct {
	Name string `json:"name"`
}

// GuardSessionBody is POST /device/guard-sessions (handler/field.go createGuardSession).
type GuardSessionBody struct {
	GuardID string `json:"guard_id"`
	Pin     string `json:"pin"`
}

// PushTokenBody is PUT /device/push-token (handler/push.go putDevicePushToken).
type PushTokenBody struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
}
