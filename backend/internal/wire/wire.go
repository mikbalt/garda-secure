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
