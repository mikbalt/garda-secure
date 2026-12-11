package jobs

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/chainproof"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
)

func anchorTestHead() *repository.AnchorHead {
	return &repository.AnchorHead{Seq: 5, ChainSeq: 5, Intact: true, EntryHash: strings.Repeat("a", 64),
		KeyID: strings.Repeat("b", 64), Signature: strings.Repeat("c", 128), SignedAt: time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)}
}

// A chain that lost or changed the signed entry is never called covered.
func TestAnchorMessageWarnsWhenTheChainNoLongerHoldsTheHead(t *testing.T) {
	const covered, coveredID = "Every record entered so far is covered", "Semua catatan sampai saat ini sudah tercakup"
	for name, change := range map[string]func(*repository.AnchorHead){
		"shortened":             func(h *repository.AnchorHead) { h.ChainSeq, h.Intact = 3, false },
		"rewritten":             func(h *repository.AnchorHead) { h.Intact = false },
		"grown after a rewrite": func(h *repository.AnchorHead) { h.ChainSeq, h.Intact = 9, false },
	} {
		for lang, want := range map[string]string{"en": "WARNING", "id": "PERINGATAN"} {
			h := anchorTestHead()
			change(h)
			_, body, _ := anchorMessage(&model.Site{ID: "s", Name: "Gate", ConfigJSON: json.RawMessage(`{"language":"` + lang + `"}`)}, "2026-12-09", h)
			if !strings.Contains(body, want) || strings.Contains(body, covered) || strings.Contains(body, coveredID) {
				t.Fatalf("%s %s:\n%s", name, lang, body)
			}
		}
	}
}

// A site name cannot add lines or an anchor block of its own to the e-mail.
func TestAnchorMessageKeepsTheSiteNameOnOneLine(t *testing.T) {
	fake := chainproof.AnchorBlock(chainproof.Head{SiteID: "x", Seq: 999, EntryHash: strings.Repeat("f", 64),
		SignedAt: "2026-01-01T00:00:00Z", KeyID: strings.Repeat("f", 64), Signature: strings.Repeat("f", 128)})
	for _, lang := range []string{"en", "id"} {
		site := &model.Site{ID: "s", Name: "Gate\r\nHash: forged\nAll fine\n" + fake, ConfigJSON: json.RawMessage(`{"language":"` + lang + `"}`)}
		subject, body, _ := anchorMessage(site, "2026-12-09", anchorTestHead())
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "Hash: forged") || strings.HasPrefix(line, "All fine") || line == "seq: 999" {
				t.Fatalf("%s: the site name made its own line %q:\n%s", lang, line, body)
			}
		}
		if strings.ContainsAny(subject, "\r\n") {
			t.Fatalf("subject with newline: %q", subject)
		}
		got, err := chainproof.ParseAnchors([]byte(body))
		if err != nil || len(got) != 1 || got[0].Seq != 5 {
			t.Fatalf("%s: anchors %+v %v", lang, got, err)
		}
	}
}

// Without the record the only date left is the signing date: not the entry day.
func TestAnchorMessageDoesNotCallTheSigningDateTheEntryDay(t *testing.T) {
	for lang, want := range map[string][2]string{
		"en": {"(the day that record was entered)", "(the day it was signed)"},
		"id": {"(hari catatan itu dimasukkan)", "(hari ditandatangani)"},
	} {
		site := &model.Site{ID: "s", Name: "Gudang", Timezone: "Asia/Jakarta", ConfigJSON: []byte(`{"language":"` + lang + `"}`)}
		h := anchorTestHead()
		entered := h.SignedAt.AddDate(0, 0, -3)
		h.EntryDate = &entered
		if _, body, _ := anchorMessage(site, "2026-12-09", h); !strings.Contains(body, want[0]) {
			t.Errorf("%s with the record: %s", lang, body)
		}
		h.EntryDate, h.Intact = nil, false
		if _, body, _ := anchorMessage(site, "2026-12-09", h); strings.Contains(body, want[0]) || !strings.Contains(body, want[1]) {
			t.Errorf("%s without the record: %s", lang, body)
		}
	}
}

// A no-seal day (latest signed head is from an earlier site-local date) still
// sends the message and prefixes both the e-mail body and the WhatsApp body
// with a loud line that quotes the last known anchor. A seal day (same local
// date) does not.
func TestAnchorMessageNoSealTodaySaysSo(t *testing.T) {
	const prefixEN, prefixID = "No new seal today. Last anchor: ", "Tidak ada seal baru hari ini. Anchor terakhir: "
	for lang, prefix := range map[string]string{"en": prefixEN, "id": prefixID} {
		site := &model.Site{ID: "s", Name: "Gate", Timezone: "Asia/Jakarta", ConfigJSON: json.RawMessage(`{"language":"` + lang + `"}`)}
		h := anchorTestHead() // signed_at = 2026-12-08 03:00 UTC = 2026-12-08 10:00 Jakarta
		// Day after the signing day in Jakarta: no new seal today.
		_, body, wa := anchorMessage(site, "2026-12-09", h)
		want := prefix + h.EntryHash + " at 2026-12-08T10:00:00+07:00."
		if lang == "id" {
			want = prefix + h.EntryHash + " pada 2026-12-08T10:00:00+07:00."
		}
		if !strings.Contains(body, want) {
			t.Errorf("%s: e-mail body missing %q:\n%s", lang, want, body)
		}
		if !strings.Contains(wa, want) {
			t.Errorf("%s: WA body missing %q:\n%s", lang, want, wa)
		}
		// Seal day: signed head in the same local date as the anchor tick.
		_, body, wa = anchorMessage(site, "2026-12-08", h)
		if strings.Contains(body, prefix) {
			t.Errorf("%s: seal-day e-mail body has the no-seal prefix:\n%s", lang, body)
		}
		if strings.Contains(wa, prefix) {
			t.Errorf("%s: seal-day WA body has the no-seal prefix:\n%s", lang, wa)
		}
	}
}

// WhatsApp body is a short plain-text summary with the verify command.
func TestAnchorMessageWhatsAppIsShort(t *testing.T) {
	site := &model.Site{ID: "s", Name: "Gate", Timezone: "Asia/Jakarta", ConfigJSON: json.RawMessage(`{"language":"en"}`)}
	_, _, wa := anchorMessage(site, "2026-12-09", anchorTestHead())
	for _, want := range []string{"Gate", "2026-12-09", strings.Repeat("a", 64), "garda-verify"} {
		if !strings.Contains(wa, want) {
			t.Fatalf("WA body missing %q:\n%s", want, wa)
		}
	}
	if strings.Contains(wa, "-----BEGIN GARDA ANCHOR-----") {
		t.Fatalf("WA body still carries the email anchor block:\n%s", wa)
	}
}
