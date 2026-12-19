package main

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

type kind int

const (
	kString kind = iota
	kBool
	kInt
	kFloat
	kTime
	kRaw // json.RawMessage
	kList
	kMap
	kStruct
)

type ref struct {
	kind  kind
	elem  *ref   // kList, kMap (map keys are always strings)
	named string // kStruct: Go type name, which is also the Dart/TS name
}

type field struct {
	json      string // tag name
	t         ref
	omitEmpty bool // ",omitempty"
	pointer   bool // Go *T
}

type typ struct {
	name   string
	root   bool    // listed in the roots, not only reached through a field
	fields []field // Go declaration order; embedded untagged structs flattened like encoding/json does
}

var (
	timeType        = reflect.TypeFor[time.Time]()
	rawType         = reflect.TypeFor[json.RawMessage]()
	marshalerType   = reflect.TypeFor[json.Marshaler]()
	unmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	textMarshaler   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
)

type collector struct {
	byName map[string]reflect.Type
	out    []typ
}

// collect walks the roots and every struct they reach; the output is sorted by name.
func collect(roots []any) ([]typ, error) {
	c := &collector{byName: map[string]reflect.Type{}}
	for _, r := range roots {
		t := reflect.TypeOf(r)
		if t == nil || t.Kind() != reflect.Struct {
			return nil, fmt.Errorf("root %v is not a struct", t)
		}
		if _, err := c.ref(t, t.Name()); err != nil {
			return nil, err
		}
	}
	for i := range c.out {
		c.out[i].root = slices.ContainsFunc(roots, func(r any) bool { return reflect.TypeOf(r).Name() == c.out[i].name })
	}
	slices.SortFunc(c.out, func(a, b typ) int { return strings.Compare(a.name, b.name) })
	return c.out, nil
}

func implements(t, iface reflect.Type) bool {
	return t.Implements(iface) || reflect.PointerTo(t).Implements(iface)
}

// ref maps a Go type to a ref; where names the type and field for errors.
func (c *collector) ref(t reflect.Type, where string) (ref, error) {
	switch {
	case t == timeType:
		return ref{kind: kTime}, nil
	case t == rawType:
		return ref{kind: kRaw}, nil
	case t.Kind() == reflect.Interface:
		return ref{}, fmt.Errorf("%s: interface type %v has no fixed shape", where, t)
	case implements(t, marshalerType), implements(t, unmarshalerType):
		return ref{}, fmt.Errorf("%s: %v has custom JSON (un)marshalling", where, t)
	case implements(t, textMarshaler), implements(t, textUnmarshaler):
		// encoding/json sends these as a JSON string, not their Go shape.
		return ref{}, fmt.Errorf("%s: %v has custom text (un)marshalling", where, t)
	}
	switch t.Kind() {
	case reflect.String:
		return ref{kind: kString}, nil
	case reflect.Bool:
		return ref{kind: kBool}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return ref{kind: kInt}, nil
	case reflect.Float32, reflect.Float64:
		return ref{kind: kFloat}, nil
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return ref{}, fmt.Errorf("%s: %v encodes as base64", where, t)
		}
		e, err := c.ref(t.Elem(), where)
		return ref{kind: kList, elem: &e}, err
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return ref{}, fmt.Errorf("%s: map key %v is not a string", where, t.Key())
		}
		e, err := c.ref(t.Elem(), where)
		return ref{kind: kMap, elem: &e}, err
	case reflect.Struct:
		return ref{kind: kStruct, named: t.Name()}, c.walk(t, where)
	}
	return ref{}, fmt.Errorf("%s: unsupported type %v", where, t)
}

func (c *collector) walk(t reflect.Type, where string) error {
	if t.Name() == "" {
		return fmt.Errorf("%s: anonymous struct; give it a name", where)
	}
	if prev, ok := c.byName[t.Name()]; ok {
		if prev != t {
			return fmt.Errorf("%s: type name %s is used by both %s and %s", where, t.Name(), prev.PkgPath(), t.PkgPath())
		}
		return nil
	}
	c.byName[t.Name()] = t // before the fields, so a recursive type terminates
	fields, err := c.fields(t)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.json] {
			// shortcut: encoding/json's dominant-field rules are not modelled; split the name if this fires.
			return fmt.Errorf("%s: JSON name %q appears twice", t.Name(), f.json)
		}
		seen[f.json] = true
	}
	c.out = append(c.out, typ{name: t.Name(), fields: fields})
	return nil
}

func (c *collector) fields(t reflect.Type) ([]field, error) {
	var out []field
	for i := range t.NumField() {
		f := t.Field(i)
		where := t.Name() + "." + f.Name
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			sub, err := c.fields(f.Type)
			if err != nil {
				return nil, err
			}
			out = append(out, sub...)
			continue
		}
		if !f.IsExported() {
			continue
		}
		if f.Anonymous && name == "" {
			return nil, fmt.Errorf("%s: embedded %v is not a plain struct", where, f.Type)
		}
		omit := false
		for o := range strings.SplitSeq(opts, ",") {
			switch o {
			case "":
			case "omitempty":
				omit = true
			default:
				return nil, fmt.Errorf("%s: json option %q is not supported", where, o)
			}
		}
		if name == "" {
			name = f.Name
		}
		ft, ptr := f.Type, f.Type.Kind() == reflect.Pointer
		if ptr {
			ft = ft.Elem()
		}
		r, err := c.ref(ft, where)
		if err != nil {
			return nil, err
		}
		out = append(out, field{json: name, t: r, omitEmpty: omit, pointer: ptr})
	}
	return out, nil
}
