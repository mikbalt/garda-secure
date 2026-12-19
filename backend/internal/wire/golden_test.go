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
