package handler

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// fill sets every exported field below v to a value that is not empty.
func fill(v reflect.Value) {
	switch v.Interface().(type) {
	case time.Time:
		v.Set(reflect.ValueOf(time.Unix(1, 0)))
		return
	case json.RawMessage: // config_json and changes
		v.SetBytes([]byte(`{"language":"en","x":1}`))
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i))
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		e := reflect.New(v.Type().Elem()).Elem()
		fill(e)
		v.SetMapIndex(reflect.ValueOf("x"), e)
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	default:
		panic("fill: add " + v.Type().String())
	}
}

// valuePaths lists the JSON paths of v that hold a value, e.g. "session.id".
func valuePaths(t *testing.T, v any) []string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := []string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(strings.TrimPrefix(path+"."+k, "."), e)
			}
		case []any:
			for _, e := range x {
				walk(path, e)
			}
		default:
			if v != nil && !reflect.ValueOf(v).IsZero() && v != "0001-01-01T00:00:00Z" {
				out = append(out, path)
			}
		}
	}
	walk("", doc)
	slices.Sort(out)
	return out
}

func covers[T any](t *testing.T, view func(T) T, shown, blank string) {
	t.Helper()
	var full T
	fill(reflect.ValueOf(&full).Elem())
	name := reflect.TypeFor[T]().String()
	all, got := valuePaths(t, full), valuePaths(t, view(full))
	show, hide := strings.Fields(shown), strings.Fields(blank)
	for _, p := range all {
		switch sent := slices.Contains(got, p); {
		case slices.Contains(show, p) && !sent:
			t.Errorf("%s: %s is blank for a client user, want it shown", name, p)
		case slices.Contains(hide, p) && sent:
			t.Errorf("%s: %s reaches a client user", name, p)
		case !slices.Contains(show, p) && !slices.Contains(hide, p):
			t.Errorf("%s: new field %s: decide here and in client_view.go whether a client user may see it", name, p)
		}
	}
	for _, p := range append(show, hide...) {
		if !slices.Contains(all, p) {
			t.Errorf("%s: %s is listed but is not a field", name, p)
		}
	}
}

// Every field of every record a client user is sent is listed here as shown or
// blank (D-141). A new field fails until someone decides.
func TestClientViewCoversEveryField(t *testing.T) {
	covers(t, clientSite, `id name client_org_id address timezone config_json.language active created_at`,
		`client_id keycloak_realm config_json.x`)
	covers(t, clientAttendance, `shift_id guard_id guard_name shift_start shift_end attendance_id status clock_in_at
		clock_out_at late_minutes early_out_minutes hours_worked`,
		`employee_id needs_review override_reason selfie_object_key flags`)
	covers(t, clientSessionRow, `session_id route_id route_name guard_id guard_name started_at ended_at status
		total_checkpoints scanned_count sla_breaches completion_pct expectation_id due_at late_start`,
		`flagged_scans flags`)
	covers(t, clientProgress, `session.id session.route_id session.site_id session.guard_id session.started_at
		session.ended_at session.status session.created_at route_name total scanned completion_pct next_index
		checkpoints.id checkpoints.name checkpoints.qr_code checkpoints.qr_signed checkpoints.qr_version
		checkpoints.sla_minutes checkpoints.order_index checkpoints.lat checkpoints.lng checkpoints.floorplan_id
		checkpoints.plan_x checkpoints.plan_y checkpoints.scan_id checkpoints.scanned_at checkpoints.method
		checkpoints.scanned_by checkpoints.due_at checkpoints.status`,
		`session.device_id session.flags checkpoints.scan_flags`)
	covers(t, clientIncident, `id site_id guard_id guard_name type severity description photo_object_keys location
		status occurred_at created_at updated_at received_at gps_lat gps_lng amended original_type original_severity
		original_description original_location`,
		`device_id flags`)
	covers(t, clientAmendment, `id incident_id changes.language changes.x created_at`, `reason amended_by`)
	covers(t, clientFloorplan, `id site_id name object_key content_type width height size_bytes created_at url`, `created_by`)
	covers(t, clientSummary, `shifts_today attended_today absent_today active_patrols open_incidents
		weekly_attendance.date weekly_attendance.present weekly_attendance.late weekly_attendance.absent
		incidents_by_severity.x`,
		`sos_alerts_unacknowledged open_defects attendance_pending_review`)
}
