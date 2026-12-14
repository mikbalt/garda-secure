package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/chainproof"
)

// The e-mailed anchor (TAQ-22): --anchor <saved e-mail>.
func TestAnchorFlag(t *testing.T) {
	var head chainproof.Head
	path, _, pin := bundleFile(t, func(b *chainproof.Bundle) { head = b.Heads[0] }, 4, time.Hour)
	mailFile := func(text string) string {
		p := filepath.Join(t.TempDir(), "anchor.eml")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := mailFile("Subject: anchor\r\n\r\n" + chainproof.AnchorBlock(head))
	wrong := head
	wrong.Seq = 3
	args := []string{"--pin", pin, "--no-range-check"}

	code, out, errb := runCLI(append(args, "--anchor", good, path)...)
	if code != chainproof.CodeValid || !strings.Contains(out, "Anchor       seq 4, signed ") || !strings.Contains(out, ": MATCH") {
		t.Fatalf("match: %d\n%s%s", code, out, errb)
	}
	code, out, _ = runCLI(append(args, "--anchor", good, "--anchor", mailFile(chainproof.AnchorBlock(wrong)), path)...)
	if code != chainproof.CodeAnchorMismatch || !strings.Contains(out, "RESULT: ANCHOR MISMATCH") {
		t.Fatalf("mismatch: %d\n%s", code, out)
	}
	code, out, _ = runCLI(append(args, "--json", "--anchor", good, path)...)
	if code != 0 || !strings.Contains(out, `"anchors"`) || !strings.Contains(out, `"match"`) {
		t.Fatalf("json: %d\n%s", code, out)
	}
	for name, file := range map[string]string{"missing file": "/does/not/exist", "no block": mailFile("hello")} {
		if code, out, errb = runCLI(append(args, "--anchor", file, path)...); code != chainproof.CodeUsage || errb == "" {
			t.Fatalf("%s: %d\n%s%s", name, code, out, errb)
		}
	}
}
