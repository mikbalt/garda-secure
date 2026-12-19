package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func file(status, supersedes, supersededBy, heading string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("---\nstatus: " + status + "\ndate: 2026-12-19\nsupersedes: [" + supersedes +
		"]\nsuperseded_by: [" + supersededBy + "]\namends: []\namended_by: []\n---\n" + heading + "\n- body\n")}
}

// valid is a two-decision log where D-002 supersedes D-001.
func valid() fstest.MapFS {
	return fstest.MapFS{
		"D-001-old.md": file("Superseded", "", "D-002", "# D-001 — Old"),
		"D-002-new.md": file("Accepted", "D-001", "", "# D-002 - New"),
		"README.md":    {Data: []byte("not parsed")},
	}
}

func problems(fsys fstest.MapFS) []string {
	decs, p := load(fsys)
	return append(p, validate(decs)...)
}

func TestValidLogPasses(t *testing.T) {
	if p := problems(valid()); len(p) > 0 {
		t.Fatal(p)
	}
}

func TestBrokenLogsFail(t *testing.T) {
	cases := map[string]struct {
		edit func(fstest.MapFS)
		want string
	}{
		"duplicate ID": {func(f fstest.MapFS) { f["D-002-again.md"] = file("Accepted", "", "", "# D-002 - Again") }, "duplicate ID"},
		"one-way supersede": {func(f fstest.MapFS) {
			f["D-001-old.md"] = file("Accepted", "", "", "# D-001 - Old")
		}, "has no superseded_by D-002"},
		"superseded_by without status": {func(f fstest.MapFS) {
			f["D-001-old.md"] = file("Accepted", "", "D-002", "# D-001 - Old")
		}, "status Superseded if and only if"},
		"bad status":           {func(f fstest.MapFS) { f["D-002-new.md"] = file("Done", "D-001", "", "# D-002 - New") }, `status "Done"`},
		"missing front matter": {func(f fstest.MapFS) { f["D-003-x.md"] = &fstest.MapFile{Data: []byte("# D-003 - X\n")} }, "no front matter"},
		"heading ID mismatch":  {func(f fstest.MapFS) { f["D-003-x.md"] = file("Accepted", "", "", "# D-004 - X") }, "heading says D-004"},
		"bad file name":        {func(f fstest.MapFS) { f["notes.md"] = file("Accepted", "", "", "# D-003 - X") }, "file name"},
		"unknown target":       {func(f fstest.MapFS) { f["D-003-x.md"] = file("Accepted", "D-009", "", "# D-003 - X") }, "D-009, which has no file"},
		"unknown key": {func(f fstest.MapFS) {
			f["D-003-x.md"] = &fstest.MapFile{Data: []byte("---\nstate: Accepted\n---\n# D-003 - X\n")}
		}, `front matter line "state: Accepted"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := valid()
			c.edit(f)
			p := strings.Join(problems(f), "\n")
			if !strings.Contains(p, c.want) {
				t.Fatalf("want a problem containing %q, got:\n%s", c.want, p)
			}
		})
	}
}

func TestIndex(t *testing.T) {
	decs, _ := load(valid())
	got := string(index(decs))
	for _, want := range []string{
		"| [D-001](D-001-old.md) | Old | Superseded | 2026-12-19 | superseded by [D-002](D-002-new.md) |",
		"| [D-002](D-002-new.md) | New | Accepted | 2026-12-19 | supersedes [D-001](D-001-old.md) |",
		"The next free number is D-003.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("index lacks %q:\n%s", want, got)
		}
	}
}
