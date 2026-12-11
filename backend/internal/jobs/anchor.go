package jobs

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/securepatrol/backend/internal/chainproof"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/notification"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// anchorFromHour is the site-local hour from which the day's anchor is sent.
// By then the signer's hourly signing covers what was recorded the day before.
const anchorFromHour = 6

// SendAnchors queues the daily anchor of every active site, once per site,
// local day and recipient channel (TAQ-22, D-128). Delivery is the ordinary
// notification pipeline: each enabled chain_anchor rule gets a
// notification_log row that the worker sends through SMTP or WhatsApp Cloud
// (TAQ-7). A day that signed no new head still sends the message with a loud
// "no new seal today" line and the last known anchor — a silent skip would
// let an attacker who suppresses the signer also suppress the alarm. A site
// that was never signed is skipped (nothing to quote yet).
func (s *Scheduler) SendAnchors(ctx context.Context) error {
	sites, err := repository.ListAllSites(ctx, s.pool)
	if err != nil {
		return err
	}
	return eachIsolated(s.log, "daily anchor", len(sites), func(i int) error {
		return s.anchorSite(ctx, &sites[i])
	})
}

func (s *Scheduler) anchorSite(ctx context.Context, site *model.Site) error {
	now := service.Now().In(site.Location())
	if now.Hour() < anchorFromHour {
		return nil
	}
	head, err := repository.LatestSignedHead(ctx, s.pool, site.ID)
	if errors.Is(err, repository.ErrNotFound) {
		// Bootstrap: a site that was never signed has no last anchor to quote,
		// so the "no new seal today" line would be empty. One-time skip; the
		// next daily tick after the first seal starts the cadence.
		return nil
	}
	if err != nil {
		return err
	}
	date := now.Format("2006-01-02")
	subject, body, waBody := anchorMessage(site, date, head)
	staged, err := s.notifier.Stage(ctx, s.pool, notification.Event{
		Type: notification.EventChainAnchor, Site: site, DedupeKey: "anchor:" + site.ID + ":" + date,
		Subject: subject, Body: body, TextBody: waBody,
	})
	if err != nil {
		return fmt.Errorf("site %s: %w", site.ID, err)
	}
	s.notifier.Wake(ctx, staged)
	return nil
}

// anchorMessage renders the e-mail (subject + body with the AnchorBlock
// garda-verify --anchor reads) and a short WhatsApp body for the same event.
// When the latest signed head is older than `date` in the site's zone, both
// bodies are prefixed with a line that names the gap and quotes the last
// known anchor.
func anchorMessage(site *model.Site, date string, h *repository.AnchorHead) (subject, body, waBody string) {
	lang := site.Config().Language
	noSealToday := h.SignedAt.In(site.Location()).Format("2006-01-02") != date
	pending := h.ChainSeq - h.Seq
	var note string
	switch {
	case (!h.Intact || pending < 0) && lang == "en":
		note = "WARNING: the signed entry below is no longer in the records as it was signed: records were removed or changed afterwards. Keep this email and ask your security provider to explain it in writing."
	case !h.Intact || pending < 0:
		note = "PERINGATAN: entri bertanda tangan di bawah ini tidak lagi ada di catatan seperti saat ditandatangani: ada catatan yang dihapus atau diubah sesudahnya. Simpan email ini dan minta penjelasan tertulis dari penyedia keamanan Anda."
	case pending == 0 && lang == "en":
		note = "Every record entered so far is covered."
	case pending == 0:
		note = "Semua catatan sampai saat ini sudah tercakup."
	case lang == "en":
		note = fmt.Sprintf("%d newer chain entries are not signed yet; a later anchor covers them. If this repeats, ask your security provider about the signer.", pending)
	default:
		note = fmt.Sprintf("%d entri rantai yang lebih baru belum ditandatangani; anchor berikutnya akan mencakupnya. Jika berulang, tanyakan layanan penandatangan kepada penyedia keamanan Anda.", pending)
	}
	// The day to export: when the anchored record was entered, which on a quiet
	// site is well before the day of the e-mail. A lost record leaves only the
	// signing date, and the e-mail says which of the two it names.
	day, what := h.SignedAt, "the day it was signed"
	if lang != "en" {
		what = "hari ditandatangani"
	}
	if h.EntryDate != nil {
		day, what = *h.EntryDate, "the day that record was entered"
		if lang != "en" {
			what = "hari catatan itu dimasukkan"
		}
	}
	// One line: a name must not add lines of its own to what the client keeps.
	name := strings.Join(strings.Fields(site.Name), " ")
	recorded := day.In(site.Location()).Format("2006-01-02") + " (" + what + ")"
	subject, body = notification.Render(notification.EventChainAnchor, lang, map[string]string{
		"recorded": recorded, "site": name, "date": date, "timezone": site.Location().String(),
		"seq": strconv.FormatInt(h.Seq, 10), "hash": h.EntryHash, "key": h.KeyID,
		"signed": h.SignedAt.In(site.Location()).Format("2006-01-02 15:04:05 MST"), "note": note,
	})
	body = body + "\n\n" + chainproof.AnchorBlock(chainproof.Head{
		SiteID: site.ID, Seq: h.Seq, EntryHash: h.EntryHash, SignedAt: h.SignedAt.UTC().Format(time.RFC3339Nano),
		KeyID: h.KeyID, Signature: h.Signature,
	})
	// WhatsApp Cloud: plain text, one short message. Site name, the day the
	// record was entered, the chain-head hash and the one-line verify command
	// (the fingerprint comes from the operator's handover, not this message).
	verify := "garda-verify --pin <key fingerprint> --no-range-check --anchor email.eml bundle.zip"
	if lang == "en" {
		waBody = fmt.Sprintf("GARDA daily anchor for %s on %s.\nAnchored record entered on %s.\nChain head hash: %s\nVerify (needs the email and the export bundle):\n%s",
			name, date, recorded, h.EntryHash, verify)
	} else {
		waBody = fmt.Sprintf("Anchor harian GARDA untuk %s pada %s.\nCatatan ter-anchor dimasukkan pada %s.\nHash ujung rantai: %s\nPeriksa (butuh email dan bundle ekspor):\n%s",
			name, date, recorded, h.EntryHash, verify)
	}
	if noSealToday {
		sealedISO := h.SignedAt.In(site.Location()).Format(time.RFC3339)
		var warn string
		if lang == "en" {
			warn = fmt.Sprintf("No new seal today. Last anchor: %s at %s.", h.EntryHash, sealedISO)
		} else {
			warn = fmt.Sprintf("Tidak ada seal baru hari ini. Anchor terakhir: %s pada %s.", h.EntryHash, sealedISO)
		}
		body = warn + "\n\n" + body
		waBody = warn + "\n" + waBody
	}
	return subject, body, waBody
}
