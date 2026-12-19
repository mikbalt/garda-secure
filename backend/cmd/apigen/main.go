// Command apigen writes the client-side types from the Go wire types:
// Dart bodies for the tablet (internal/wire.Tablet) and TS interfaces for the
// web (webRoots). It reads the compiled types through reflect, so it sees
// exactly the fields, tags and omitempty that encoding/json sees.
//
//	go run ./cmd/apigen          writes the generated files
//	go run ./cmd/apigen -check   exits 1, naming each generated file that differs
//
// Run it from backend/; the output paths are relative to it.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/wire"
)

// webRoots are the Go types the web reads. Listed explicitly, never "a whole package".
var webRoots = []any{model.ClientOrg{}}

type target struct {
	out   string
	roots []any
	emit  func([]typ) []byte
}

var targets = []target{
	{out: "../mobile/lib/shared/models/wire.g.dart", roots: wire.Tablet, emit: emitDart},
	{out: "../web/src/types/generated.ts", roots: webRoots, emit: emitTS},
}

func main() {
	check := flag.Bool("check", false, "exit 1 if a generated file is out of date instead of writing it")
	flag.Parse()
	stale := false
	for _, t := range targets {
		types, err := collect(t.roots)
		if err != nil {
			fmt.Fprintf(os.Stderr, "apigen: %s: %v\n", t.out, err)
			os.Exit(1)
		}
		want := t.emit(types)
		if !*check {
			if err := os.WriteFile(t.out, want, 0o644); err != nil { //nolint:gosec // generated source, checked in
				fmt.Fprintf(os.Stderr, "apigen: %v\n", err)
				os.Exit(1)
			}
			continue
		}
		have, err := os.ReadFile(t.out)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "apigen: %v\n", err)
			os.Exit(1)
		}
		// A Windows checkout may turn LF into CRLF (.gitattributes text=auto).
		if !bytes.Equal(bytes.ReplaceAll(have, []byte("\r\n"), []byte("\n")), want) {
			fmt.Fprintf(os.Stderr, "apigen: %s is out of date; run `go run ./cmd/apigen` in backend/\n", t.out)
			stale = true
		}
	}
	if stale {
		os.Exit(1)
	}
}
