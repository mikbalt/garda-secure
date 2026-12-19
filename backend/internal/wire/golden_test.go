package wire

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/api_contracts from the samples")

// goldenDir is shared with mobile/test/api_contract_test.dart.
const goldenDir = "../../../testdata/api_contracts"

func ptr[T any](v T) *T { return &v }

// at has millisecond precision with no trailing zero: Go and Dart print it identically.
var at = time.Date(2026, 1, 2, 3, 4, 5, 123_000_000, time.UTC)

// samples holds a full (every field set) and a minimal (only required fields)
// value per type in Tablet. Synthetic values only.
var samples = map[string]struct{ full, min any }{
	"ClockInBody": {
		full: ClockInBody{
			ID: ptr("00000000-0000-4000-8000-000000000001"),
			// Millisecond precision with no trailing zero: Go and Dart print it identically.
			ClockInAt:       ptr(time.Date(2026, 1, 2, 3, 4, 5, 123_000_000, time.UTC)),
			SelfieObjectKey: ptr("test/selfies/00000000-0000-4000-8000-000000000002.jpg"),
			GPSLat:          ptr(-6.2),
			GPSLng:          ptr(106.8),
		},
		min: ClockInBody{},
	},
	"ClockOutBody": {
		full: ClockOutBody{
			AttendanceID: ptr("00000000-0000-4000-8000-000000000003"),
			ClockOutAt:   ptr(at),
			GPSLat:       ptr(-6.2),
			GPSLng:       ptr(106.8),
		},
		min: ClockOutBody{},
	},
	"StartSessionBody": {
		full: StartSessionBody{
			ID:        ptr("00000000-0000-4000-8000-000000000004"),
			RouteID:   "00000000-0000-4000-8000-000000000005",
			StartedAt: ptr(at),
		},
		min: StartSessionBody{RouteID: "00000000-0000-4000-8000-000000000005"},
	},
	"ScanBody": {
		full: ScanBody{
			ID:             ptr("00000000-0000-4000-8000-000000000006"),
			CheckpointID:   "00000000-0000-4000-8000-000000000007",
			QRCode:         "TEST-CP-1",
			QRPayload:      "SP2:test-payload",
			Method:         "qr",
			PhotoObjectKey: ptr("test/scans/00000000-0000-4000-8000-000000000008.jpg"),
			ScannedAt:      ptr(at),
			GPSLat:         ptr(-6.2),
			GPSLng:         ptr(106.8),
		},
		min: ScanBody{Method: "manual"},
	},
	"EndSessionBody": {
		full: EndSessionBody{EndedAt: ptr(at), Abandoned: true},
		min:  EndSessionBody{},
	},
	"IncidentBody": {
		full: IncidentBody{
			ID:              ptr("00000000-0000-4000-8000-000000000009"),
			Type:            "theft",
			Severity:        "high",
			Description:     ptr("Test description"),
			Location:        ptr("Test gate"),
			PhotoObjectKeys: []string{"test/incidents/00000000-0000-4000-8000-00000000000a.jpg"},
			OccurredAt:      ptr(at),
			GPSLat:          ptr(-6.2),
			GPSLng:          ptr(106.8),
		},
		// The tablet always sends the list, empty when there are no photos.
		min: IncidentBody{Type: "theft", Severity: "low", PhotoObjectKeys: []string{}},
	},
	"DefectBody": {
		full: DefectBody{
			ID:             ptr("00000000-0000-4000-8000-00000000000b"),
			DefectType:     ptr("lamp"),
			Location:       ptr("Test corridor"),
			Description:    ptr("Test description"),
			PhotoObjectKey: ptr("test/defects/00000000-0000-4000-8000-00000000000c.jpg"),
			ReportedAt:     ptr(at),
		},
		min: DefectBody{},
	},
	"VisitorBody": {
		full: VisitorBody{
			ID:             ptr("00000000-0000-4000-8000-00000000000d"),
			VisitorName:    "Test Visitor",
			IDType:         ptr("ktp"),
			IDNumber:       ptr("0000000000000000"),
			Plate:          ptr("B 0000 TST"),
			HostName:       ptr("Test Host"),
			EntryAt:        ptr(at),
			Purpose:        ptr("Test purpose"),
			PhotoObjectKey: ptr("test/visitors/00000000-0000-4000-8000-00000000000e.jpg"),
		},
		min: VisitorBody{VisitorName: "Test Visitor"},
	},
	"VisitorExitBody": {
		full: VisitorExitBody{ExitAt: ptr(at)},
		min:  VisitorExitBody{},
	},
	"SosBody": {
		full: SosBody{
			ID:      ptr("00000000-0000-4000-8000-00000000000f"),
			FiredAt: ptr(at),
			GPSLat:  ptr(-6.2),
			GPSLng:  ptr(106.8),
		},
		min: SosBody{},
	},
	"RegisterDeviceBody": {
		full: RegisterDeviceBody{Name: "Test Tablet"},
		min:  RegisterDeviceBody{Name: "Test Tablet"},
	},
	"GuardSessionBody": {
		full: GuardSessionBody{GuardID: "00000000-0000-4000-8000-000000000010", Pin: "0000"},
		min:  GuardSessionBody{GuardID: "00000000-0000-4000-8000-000000000010", Pin: "0000"},
	},
	"PushTokenBody": {
		full: PushTokenBody{Token: "test-fcm-token-0000", Platform: "android"},
		min:  PushTokenBody{Token: "test-fcm-token-0000", Platform: "android"},
	},
	"TelemetryBody": {
		full: TelemetryBody{
			AppVersion:     "0.0.0-test",
			AppBuild:       "1",
			Platform:       "android",
			OSVersion:      "test-os",
			OutboxPending:  4,
			OutboxFailed:   1,
			OutboxPaused:   ptr(true),
			SOSPending:     2,
			LastSync:       ptr(at),
			RosterSyncedAt: ptr(at),
			ClockOffsetMs:  -1200,
			PrivateCA:      true,
			PinFailures:    ptr(3),
			DBKeyReset:     ptr(true),
			Errors:         []string{"Test error one", "Test error two"},
			SentAt:         ptr(at),
		},
		// The tablet always sends the list, empty when there are no errors.
		min: TelemetryBody{AppVersion: "0.0.0-test", AppBuild: "1", Platform: "android", OSVersion: "test-os", Errors: []string{}},
	},
}

func TestGoldenContracts(t *testing.T) {
	known := map[string]bool{}
	for _, v := range Tablet {
		typ := reflect.TypeOf(v)
		name := typ.Name()
		s, ok := samples[name]
		if !ok || reflect.TypeOf(s.full) != typ || reflect.TypeOf(s.min) != typ {
			t.Errorf("%s: add a full and a min sample of this type to samples", name)
			continue
		}
		for _, path := range zeroFields(reflect.ValueOf(s.full), name) {
			t.Errorf("%s: the full sample leaves it at its zero value", path)
		}
		for file, v := range map[string]any{name + ".json": s.full, name + ".min.json": s.min} {
			known[file] = true
			checkGolden(t, file, v)
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !known[e.Name()] {
			t.Errorf("%s/%s: no type in wire.Tablet; delete it or add the type", goldenDir, e.Name())
		}
	}
}

// checkGolden pins the encoding of v in file and decodes the file back strictly.
func checkGolden(t *testing.T, file string, v any) {
	t.Helper()
	path := filepath.Join(goldenDir, file)
	want, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *update {
		if err := os.WriteFile(path, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	have, err := os.ReadFile(path) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatalf("%v (run go test ./internal/wire -run TestGoldenContracts -update)", err)
	}
	if !bytes.Equal(have, want) {
		t.Errorf("%s differs from the sample:\n%s\nwant:\n%s\n(run go test ./internal/wire -run TestGoldenContracts -update)", file, have, want)
	}
	got := reflect.New(reflect.TypeOf(v))
	dec := json.NewDecoder(bytes.NewReader(have))
	dec.DisallowUnknownFields()
	if err := dec.Decode(got.Interface()); err != nil {
		t.Errorf("%s: strict decode: %v", file, err)
	} else if !reflect.DeepEqual(got.Elem().Interface(), v) {
		t.Errorf("%s: decodes to %#v, want %#v", file, got.Elem().Interface(), v)
	}
}

// zeroFields lists the exported fields of v, nested structs included, left at their zero value.
func zeroFields(v reflect.Value, path string) []string {
	for v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	switch {
	case v.Kind() == reflect.Slice && v.Len() > 0:
		return zeroFields(v.Index(0), path+"[0]")
	case v.Kind() != reflect.Struct || v.Type() == reflect.TypeFor[time.Time]():
		return nil
	}
	var out []string
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if !f.IsExported() || strings.HasPrefix(f.Tag.Get("json"), "-") {
			continue
		}
		p := path + "." + f.Name
		if v.Field(i).IsZero() {
			out = append(out, p)
			continue
		}
		out = append(out, zeroFields(v.Field(i), p)...)
	}
	return out
}
