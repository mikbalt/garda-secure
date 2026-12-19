package main

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/model"
)

type Inner struct {
	N int `json:"n"`
}

type Channel string

type Base struct {
	Embedded string `json:"embedded"`
}

// Mapping has one field per row of the two mapping tables.
type Mapping struct {
	Base
	S    string          `json:"s"`
	B    bool            `json:"b"`
	I    int64           `json:"i"`
	U    uint8           `json:"u"`
	F    float64         `json:"f"`
	T    time.Time       `json:"t"`
	R    json.RawMessage `json:"r"`
	L    []string        `json:"l"`
	M    map[string]int  `json:"m"`
	N    Inner           `json:"n"`
	C    Channel         `json:"c"`
	PO   *time.Time      `json:"po,omitempty"`
	P    *Inner          `json:"p"`
	ZO   string          `json:"zo,omitempty"`
	Skip string          `json:"-"`
	low  string          //nolint:unused // proves apigen skips unexported fields
}

func generated(t *testing.T, roots ...any) (dart, ts string) {
	t.Helper()
	types, err := collect(roots)
	if err != nil {
		t.Fatal(err)
	}
	return string(emitDart(types)), string(emitTS(types))
}

func TestMapping(t *testing.T) {
	dart, ts := generated(t, Mapping{})
	cases := []struct {
		row  string
		dart []string // substrings of the Dart class
		ts   string   // the TS member line
	}{
		{"string", []string{"required this.s", "final String s;", "s: j['s'] as String,", "'s': s,"}, "s: string"},
		{"bool", []string{"final bool b;", "b: j['b'] as bool,", "'b': b,"}, "b: boolean"},
		{"int", []string{"final int i;", "i: j['i'] as int,"}, "i: number"},
		{"uint", []string{"final int u;", "u: j['u'] as int,"}, "u: number"},
		{"float", []string{"final double f;", "f: (j['f'] as num).toDouble(),"}, "f: number"},
		{"time.Time", []string{"final DateTime t;", "t: DateTime.parse(j['t'] as String),", "'t': t.toUtc().toIso8601String(),"}, "t: string"},
		{"json.RawMessage", []string{"final Object? r;", "r: j['r'],", "'r': r,"}, "r: unknown"},
		{"slice without omitempty", []string{"final List<String> l;", "l: (j['l'] as List? ?? const []).map((e) => e as String).toList(),"}, "l: string[] | null"},
		{"map", []string{"final Map<String, int> m;", "m: (j['m'] as Map<String, dynamic>? ?? const {}).map((k, e) => MapEntry(k, e as int)),"}, "m: Record<string, number> | null"},
		{"named struct", []string{"final Inner n;", "n: Inner.fromJson(j['n'] as Map<String, dynamic>),", "'n': n.toJson(),", "final class Inner implements WireBody"}, "n: Inner"},
		{"named string", []string{"final String c;", "c: j['c'] as String,"}, "c: string"},
		{"*T with omitempty", []string{"this.po", "final DateTime? po;", "po: j['po'] == null ? null : DateTime.parse(j['po'] as String),", "if (po != null) 'po': po!.toUtc().toIso8601String(),"}, "po?: string"},
		{"*T without omitempty", []string{"this.p", "final Inner? p;", "p: j['p'] == null ? null : Inner.fromJson(j['p'] as Map<String, dynamic>),", "'p': p == null ? null : p!.toJson(),"}, "p: Inner | null"},
		{"T with omitempty", []string{"required this.zo", "final String zo;", "zo: j['zo'] as String? ?? '',", "if (zo.isNotEmpty) 'zo': zo,"}, "zo?: string"},
		{"embedded struct flattened", []string{"final String embedded;"}, "embedded: string"},
	}
	for _, c := range cases {
		t.Run(c.row, func(t *testing.T) {
			for _, want := range c.dart {
				if !strings.Contains(dart, want) {
					t.Errorf("Dart lacks %q in:\n%s", want, dart)
				}
			}
			if !strings.Contains(ts, "\n  "+c.ts+"\n") {
				t.Errorf("TS lacks %q in:\n%s", c.ts, ts)
			}
		})
	}
	t.Run("skipped fields", func(t *testing.T) {
		for _, gone := range []string{"Skip", "skip", "low"} {
			if strings.Contains(dart, gone) || strings.Contains(ts, gone) {
				t.Errorf("%q should be skipped", gone)
			}
		}
	})
	t.Run("only roots are decodable bodies", func(t *testing.T) {
		if !strings.Contains(dart, "'Mapping': Mapping.fromJson") || strings.Contains(dart, "'Inner':") {
			t.Errorf("wireDecoders wrong:\n%s", dart)
		}
	})
}

type customJSON struct{}

func (customJSON) MarshalJSON() ([]byte, error) { return []byte("1"), nil }

type customUnJSON struct{}

func (*customUnJSON) UnmarshalJSON([]byte) error { return nil }

type lvl int

func (lvl) MarshalText() ([]byte, error) { return []byte("x"), nil }

type unText struct{ N int }

func (*unText) UnmarshalText([]byte) error { return nil }

type (
	RejAny         struct{ X any }
	RejMarshaler   struct{ X customJSON }
	RejUnmarshaler struct{ X customUnJSON }
	RejMapKey      struct{ X map[int]string }
	RejText        struct{ X lvl }
	RejTextUn      struct{ X unText }
	RejNetip       struct{ X netip.Addr }
	RejBytes       struct{ X []byte }
	RejChan        struct{ X chan int }
	RejAnon        struct{ X struct{ Y int } }
	RejEmbedPtr    struct{ *Inner }
	RejStringOpt   struct {
		X int `json:"x,string"`
	}
	RejDupJSON struct {
		X int // untagged, so its JSON name is "X"
		Y int `json:"X"`
	}
)

func TestReject(t *testing.T) {
	type ClientOrg struct{ X int } // same name as model.ClientOrg
	cases := []struct {
		rule  string
		roots []any
		want  string // the error names the type and field
	}{
		{"interface", []any{RejAny{}}, "RejAny.X: interface"},
		{"json.Marshaler", []any{RejMarshaler{}}, "RejMarshaler.X: main.customJSON has custom JSON"},
		{"json.Unmarshaler", []any{RejUnmarshaler{}}, "RejUnmarshaler.X: main.customUnJSON has custom JSON"},
		{"non-string map key", []any{RejMapKey{}}, "RejMapKey.X: map key int"},
		{"duplicate type name", []any{model.ClientOrg{}, ClientOrg{}}, "type name ClientOrg is used by both"},
		{",string option", []any{RejStringOpt{}}, `RejStringOpt.X: json option "string"`},
		{"encoding.TextMarshaler", []any{RejText{}}, "RejText.X: main.lvl has custom text"},
		{"encoding.TextUnmarshaler", []any{RejTextUn{}}, "RejTextUn.X: main.unText has custom text"},
		{"netip.Addr", []any{RejNetip{}}, "RejNetip.X: netip.Addr has custom text"},
		{"root not a struct", []any{1}, "root int is not a struct"},
		{"[]byte", []any{RejBytes{}}, "RejBytes.X: []uint8 encodes as base64"},
		{"unsupported kind", []any{RejChan{}}, "RejChan.X: unsupported type chan int"},
		{"anonymous struct", []any{RejAnon{}}, "RejAnon.X: anonymous struct"},
		{"duplicate JSON name", []any{RejDupJSON{}}, `RejDupJSON: JSON name "X" appears twice`},
		{"embedded non-struct", []any{RejEmbedPtr{}}, "RejEmbedPtr.Inner: embedded *main.Inner is not a plain struct"},
	}
	for _, c := range cases {
		t.Run(c.rule, func(t *testing.T) {
			_, err := collect(c.roots)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
		})
	}
}
