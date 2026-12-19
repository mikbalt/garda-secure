// Command decisions checks the decision log in docs/decisions and writes its index.
//
//	go run ./cmd/decisions          writes docs/decisions/README.md
//	go run ./cmd/decisions -check   exits 1, naming each broken rule or a stale README
//
// Run it from backend/; the default -dir is relative to it.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

type decision struct {
	ID, Title, File, Status, Date string
	Supersedes, SupersededBy      []string
	Amends, AmendedBy             []string
}

var (
	statuses  = []string{"Proposed", "Accepted", "Shipped", "Superseded"}
	fileRe    = regexp.MustCompile(`^(D-\d{3})-[a-z0-9-]+\.md$`)
	headingRe = regexp.MustCompile(`^# (D-\d{3})\s*(?:—|-)\s*(.+)$`)
	idRe      = regexp.MustCompile(`^D-\d{3}$`)
	keys      = []string{"status", "date", "supersedes", "superseded_by", "amends", "amended_by"}
)

func main() {
	dir := flag.String("dir", "../docs/decisions", "decision directory")
	check := flag.Bool("check", false, "exit 1 if a rule is broken or the README is stale instead of writing it")
	flag.Parse()
	decs, problems := load(os.DirFS(*dir))
	problems = append(problems, validate(decs)...)
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "decisions:", p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
	want := index(decs)
	readme := filepath.Join(*dir, "README.md")
	if !*check {
		if err := os.WriteFile(readme, want, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "decisions:", err)
			os.Exit(1)
		}
		return
	}
	have, err := fs.ReadFile(os.DirFS(*dir), "README.md")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "decisions:", err)
		os.Exit(1)
	}
	if !bytes.Equal(crlf(have), want) {
		fmt.Fprintf(os.Stderr, "decisions: %s is out of date; run `go run ./cmd/decisions` in backend/\n", readme)
		os.Exit(1)
	}
}

// crlf undoes a Windows checkout's LF -> CRLF (.gitattributes text=auto).
func crlf(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// load parses every .md file but README.md; a file it cannot parse is a problem, not a decision.
func load(fsys fs.FS) ([]decision, []string) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, []string{err.Error()}
	}
	var decs []decision
	var problems []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		d, err := parse(name, string(crlf(b)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		decs = append(decs, d)
	}
	return decs, problems
}

func parse(name, text string) (decision, error) {
	d := decision{File: name}
	m := fileRe.FindStringSubmatch(name)
	if m == nil {
		return d, errors.New("file name is not D-NNN-<slug>.md")
	}
	d.ID = m[1]
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return d, errors.New("no front matter (the file must start with ---)")
	}
	fm, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return d, errors.New("front matter is not closed with ---")
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(fm, "\n") {
		k, v, ok := strings.Cut(line, ":")
		v = strings.TrimSpace(v)
		if !ok || !slices.Contains(keys, k) || seen[k] {
			return d, fmt.Errorf("front matter line %q: want each of %v once, as key: value", line, keys)
		}
		seen[k] = true
		var err error
		switch k {
		case "status":
			d.Status = v
		case "date":
			d.Date = v
			_, err = time.Parse(time.DateOnly, v)
		case "supersedes":
			d.Supersedes, err = ids(v)
		case "superseded_by":
			d.SupersededBy, err = ids(v)
		case "amends":
			d.Amends, err = ids(v)
		case "amended_by":
			d.AmendedBy, err = ids(v)
		}
		if err != nil {
			return d, fmt.Errorf("%s: %v", k, err)
		}
	}
	if len(seen) != len(keys) {
		return d, fmt.Errorf("front matter needs all of %v", keys)
	}
	heading, _, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	h := headingRe.FindStringSubmatch(heading)
	if h == nil {
		return d, fmt.Errorf("first line after the front matter is %q, want \"# D-NNN - Title\"", heading)
	}
	if h[1] != d.ID {
		return d, fmt.Errorf("heading says %s, file name says %s", h[1], d.ID)
	}
	d.Title = h[2]
	return d, nil
}

// ids parses "[D-001, D-002]".
func ids(v string) ([]string, error) {
	inner, open := strings.CutPrefix(v, "[")
	inner, closed := strings.CutSuffix(inner, "]")
	if !open || !closed {
		return nil, fmt.Errorf("%q is not a [D-NNN, ...] list", v)
	}
	var out []string
	for _, s := range strings.Split(inner, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if !idRe.MatchString(s) {
			return nil, fmt.Errorf("%q is not a decision ID", s)
		}
		out = append(out, s)
	}
	return out, nil
}

func validate(decs []decision) []string {
	var problems []string
	byID := map[string]decision{}
	for _, d := range decs {
		if prev, dup := byID[d.ID]; dup {
			problems = append(problems, fmt.Sprintf("%s: duplicate ID, also %s", d.File, prev.File))
		}
		byID[d.ID] = d
	}
	// link checks that each forward list of a has its back link on the target.
	link := func(a decision, list []string, field, back string, backOf func(decision) []string) {
		for _, id := range list {
			b, ok := byID[id]
			switch {
			case id == a.ID:
				problems = append(problems, fmt.Sprintf("%s: %s names itself", a.File, field))
			case !ok:
				problems = append(problems, fmt.Sprintf("%s: %s %s, which has no file", a.File, field, id))
			case !slices.Contains(backOf(b), a.ID):
				problems = append(problems, fmt.Sprintf("%s: %s %s, but %s has no %s %s", a.File, field, id, b.File, back, a.ID))
			}
		}
	}
	for _, d := range decs {
		if !slices.Contains(statuses, d.Status) {
			problems = append(problems, fmt.Sprintf("%s: status %q, want one of %v", d.File, d.Status, statuses))
		}
		if (len(d.SupersededBy) > 0) != (d.Status == "Superseded") {
			problems = append(problems, fmt.Sprintf("%s: status Superseded if and only if superseded_by is not empty", d.File))
		}
		link(d, d.Supersedes, "supersedes", "superseded_by", func(x decision) []string { return x.SupersededBy })
		link(d, d.SupersededBy, "superseded_by", "supersedes", func(x decision) []string { return x.Supersedes })
		link(d, d.Amends, "amends", "amended_by", func(x decision) []string { return x.AmendedBy })
		link(d, d.AmendedBy, "amended_by", "amends", func(x decision) []string { return x.Amends })
	}
	return problems
}

func index(decs []decision) []byte {
	decs = slices.Clone(decs)
	sort.Slice(decs, func(i, j int) bool { return decs[i].ID < decs[j].ID })
	file := map[string]string{}
	used := map[int]bool{}
	last := 0
	for _, d := range decs {
		file[d.ID] = d.File
		var n int
		_, _ = fmt.Sscanf(d.ID, "D-%d", &n)
		used[n] = true
		last = max(last, n)
	}
	var gaps []string
	for n := 1; n < last; n++ {
		if !used[n] {
			gaps = append(gaps, fmt.Sprintf("D-%03d", n))
		}
	}
	var b strings.Builder
	b.WriteString(`<!-- Generated by ` + "`go run ./cmd/decisions`" + ` in backend/ from the front matter of each file. Do not edit; CI fails when it is stale. -->
# Decisions

One file per decision, ` + "`D-NNN-<slug>.md`" + `. Product-level questions also appear in PRD §9 (OQ-x).
The front matter of each file is the status of record:

- ` + "`status`" + `: Proposed, Accepted, Shipped or Superseded.
- ` + "`supersedes` / `superseded_by`" + `: the newer decision replaces the older one as a whole; the older one is Superseded.
- ` + "`amends` / `amended_by`" + `: the newer decision changes part of the older one, which otherwise stands.

Append-only: to change a decision, add a new file and link both ways (the older file gets ` + "`superseded_by`" + ` or
` + "`amended_by`" + `; a superseded one also gets status Superseded). Don't rewrite an older decision's text.
`)
	fmt.Fprintf(&b, "The next free number is D-%03d.", last+1)
	if len(gaps) > 0 {
		fmt.Fprintf(&b, " Numbers never used for a decision: %s.", strings.Join(gaps, ", "))
	}
	b.WriteString(" After any change run `go run ./cmd/decisions` in backend/.\n\n| ID | Title | Status | Date | Links |\n|---|---|---|---|---|\n")
	refs := func(label string, list []string) string {
		if len(list) == 0 {
			return ""
		}
		var l []string
		for _, id := range list {
			l = append(l, fmt.Sprintf("[%s](%s)", id, file[id]))
		}
		return label + " " + strings.Join(l, ", ")
	}
	for _, d := range decs {
		var links []string
		for _, s := range []string{
			refs("supersedes", d.Supersedes), refs("superseded by", d.SupersededBy),
			refs("amends", d.Amends), refs("amended by", d.AmendedBy),
		} {
			if s != "" {
				links = append(links, s)
			}
		}
		fmt.Fprintf(&b, "| [%s](%s) | %s | %s | %s | %s |\n", d.ID, d.File,
			strings.ReplaceAll(d.Title, "|", `\|`), d.Status, d.Date, strings.Join(links, "; "))
	}
	return []byte(b.String())
}
