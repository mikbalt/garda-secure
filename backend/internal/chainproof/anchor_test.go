package chainproof

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"mime/quotedprintable"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The daily anchor (TAQ-22): the signed head a client received by e-mail,
// compared with a bundle exported later.

func TestAnchorBlockSurvivesMail(t *testing.T) {
	f := newFixture(t, 5, 3)
	h := f.b.Heads[0]
	block := AnchorBlock(h)
	mailText := "Dear client,\nkeep this.\n\n" + block + "\nRegards\n"

	var qp strings.Builder
	w := quotedprintable.NewWriter(&qp)
	_, _ = w.Write([]byte(mailText))
	_ = w.Close()

	for name, data := range map[string]string{
		"pasted text":  mailText,
		"crlf":         strings.ReplaceAll(mailText, "\n", "\r\n"),
		"quoted":       "> " + strings.ReplaceAll(mailText, "\n", "\n> "),
		"hard wrapped": strings.Replace(mailText, h.Signature, h.Signature[:60]+"\n"+h.Signature[60:], 1),
		"eml qp":       "From: a@example.test\r\nSubject: x\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" + qp.String(),
		"eml multipart base64": "From: a@example.test\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=BB\r\n\r\n--BB\r\nContent-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
			base64.StdEncoding.EncodeToString([]byte(mailText)) + "\r\n--BB--\r\n",
	} {
		got, err := ParseAnchors([]byte(data))
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %v %v", name, got, err)
		}
		want := h
		want.Reason = ""
		if !reflect.DeepEqual(got[0], want) {
			t.Fatalf("%s:\n got %+v\nwant %+v", name, got[0], want)
		}
	}

	two, err := ParseAnchors([]byte(block + "\n" + block))
	if err != nil || len(two) != 2 {
		t.Fatalf("two blocks: %v %v", two, err)
	}
	for name, data := range map[string]string{
		"no block":      "hello",
		"missing field": strings.Replace(block, "seq: 3\n", "", 1),
		"unterminated":  strings.Replace(block, "-----END GARDA ANCHOR-----", "", 1),
		"bad seq":       strings.Replace(block, "seq: 3", "seq: three", 1),
	} {
		if got, err := ParseAnchors([]byte(data)); err == nil {
			t.Fatalf("%s: accepted %+v", name, got)
		}
	}
}

func (f *fixture) anchorAt(t *testing.T, seq int64) Head {
	t.Helper()
	return f.signHead(t, f.b, seq, f.b.Entries[seq-1].EntryHash, time.Time{})
}

func TestAnchorMatches(t *testing.T) {
	f := newFixture(t, 5, 3, 5)
	a := f.anchorAt(t, 3)
	r := f.verify(Options{Anchors: []Head{a}})
	wantStatus(t, r, StatusValid, CodeValid, 0, "")
	if len(r.Anchors) != 1 || r.Anchors[0].Status != AnchorMatch || r.Anchors[0].Seq != 3 {
		t.Fatalf("anchors = %+v", r.Anchors)
	}
}

// The whole chain was rewritten and signed again with the same key: the bundle
// on its own is valid, only the e-mailed anchor shows it.
func TestAnchorCatchesRewrittenPastSignedAgain(t *testing.T) {
	f := newFixture(t, 5, 5)
	a := f.anchorAt(t, 3)
	f.b.Entries[1].Record = `{"forged": true}`
	rechain(t, f.b, 1)
	f.b.Heads = []Head{f.signHead(t, f.b, 5, f.b.Entries[4].EntryHash, time.Time{})}
	wantStatus(t, f.verify(Options{}), StatusValid, CodeValid, 0, "")

	r := f.verify(Options{Anchors: []Head{a}})
	wantStatus(t, r, StatusAnchorMismatch, CodeAnchorMismatch, 3, "rewritten")
}

func TestAnchorCatchesTruncatedChain(t *testing.T) {
	f := newFixture(t, 5, 3)
	a := f.anchorAt(t, 5)
	f.b.Entries = f.b.Entries[:3]
	f.b.Manifest.LastSeq, f.b.Manifest.ChainTipSeq, f.b.Manifest.ChainTipHash = 3, 3, f.b.Entries[2].EntryHash
	f.b.Manifest.ExportedAt = t0.Add(48 * time.Hour).Format(time.RFC3339Nano)
	wantStatus(t, f.verify(Options{Anchors: []Head{a}}), StatusAnchorMismatch, CodeAnchorMismatch, 5, "ends at seq 3")

	// A bundle exported before the anchor was signed is only too old.
	f.b.Manifest.ExportedAt = t0.Format(time.RFC3339Nano)
	wantStatus(t, f.verify(Options{Anchors: []Head{a}}), StatusAnchorNotCovered, CodeAnchorNotCovered, 5, "export")
}

func TestAnchorAtTheStartOfTheBundle(t *testing.T) {
	f := newFixture(t, 5, 2, 5)
	a2, a1 := f.anchorAt(t, 2), f.anchorAt(t, 1)
	f.b.Entries = f.b.Entries[2:]
	f.b.Manifest.AnchorSeq, f.b.Manifest.FirstSeq = 2, 3

	wantStatus(t, f.verify(Options{Anchors: []Head{a2}}), StatusValid, CodeValid, 0, "")
	wantStatus(t, f.verify(Options{Anchors: []Head{a1}}), StatusAnchorNotCovered, CodeAnchorNotCovered, 1, "export")
}

func TestAnchorForeignOrForged(t *testing.T) {
	f := newFixture(t, 5, 5)
	good := f.anchorAt(t, 3)

	other := good
	other.SiteID = "99999999-2222-4333-8444-555555555555"
	edited := good
	edited.Seq = 4
	edited.EntryHash = f.b.Entries[3].EntryHash
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	sf := &fixture{key: stranger, pin: KeyEntry(stranger, t0).KeyID}
	unknownKey := sf.signHead(t, f.b, 3, f.b.Entries[2].EntryHash, time.Time{})

	for name, c := range map[string]struct {
		a      Head
		reason string
	}{
		"another site": {other, "another site"},
		"edited text":  {edited, "signature"},
		"unknown key":  {unknownKey, "key"},
	} {
		r := f.verify(Options{Anchors: []Head{c.a}})
		if r.Status != StatusAnchorMismatch || !strings.Contains(r.Break.Reason, c.reason) {
			t.Fatalf("%s: %s %+v", name, r.Status, r.Break)
		}
	}
	// One bad anchor among good ones is still a mismatch.
	if r := f.verify(Options{Anchors: []Head{good, edited}}); r.Status != StatusAnchorMismatch {
		t.Fatalf("mixed: %s", r.Status)
	}
}

// A broken bundle stays broken; the anchors are still reported.
func TestAnchorDoesNotHideABreak(t *testing.T) {
	f := newFixture(t, 5, 5)
	a := f.anchorAt(t, 5)
	f.b.Entries[1].Record = `{"forged": true}`
	r := f.verify(Options{Anchors: []Head{a}})
	wantStatus(t, r, StatusBroken, CodeChain, 2, "record modified")
	if len(r.Anchors) != 1 {
		t.Fatalf("anchors = %+v", r.Anchors)
	}
	if s := Summarize(Result{Status: StatusAnchorMismatch}, true); s.State != StateBroken {
		t.Fatalf("summary = %+v", s)
	}
}

// On a chain that does not hold up to the anchor, the stored hash at its seq
// proves nothing: never MATCH.
func TestAnchorNotCheckedOnABrokenChain(t *testing.T) {
	f := newFixture(t, 5, 5)
	a1, a2, a3 := f.anchorAt(t, 1), f.anchorAt(t, 2), f.anchorAt(t, 3)
	f.b.Entries[1].Record = `{"forged": true}`
	r := f.verify(Options{Anchors: []Head{a1, a2, a3}})
	wantStatus(t, r, StatusBroken, CodeChain, 2, "record modified")
	got := []string{r.Anchors[0].Status, r.Anchors[1].Status, r.Anchors[2].Status}
	if want := []string{AnchorMatch, AnchorNotChecked, AnchorNotChecked}; !reflect.DeepEqual(got, want) {
		t.Fatalf("anchors %v, want %v (%+v)", got, want, r.Anchors)
	}
	if !strings.Contains(r.Anchors[2].Reason, "seq 2") {
		t.Fatalf("reason %q", r.Anchors[2].Reason)
	}

	// An unusable bundle checks nothing.
	f = newFixture(t, 5, 5)
	a3 = f.anchorAt(t, 3)
	f.b.Manifest.From = "nonsense"
	r = f.verify(Options{Anchors: []Head{a3}})
	if r.Status != StatusBundle || r.Anchors[0].Status != AnchorNotChecked {
		t.Fatalf("bundle invalid: %s %+v", r.Status, r.Anchors)
	}
}
