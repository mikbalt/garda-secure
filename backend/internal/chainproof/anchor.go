package chainproof

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/securepatrol/backend/internal/signer"
)

// The daily anchor (TAQ-22) is a signed head sent to the client by e-mail, so
// that a copy exists outside the server. Verify compares it with a bundle
// exported later: it catches a past that was rewritten or cut and signed again.

const (
	anchorBegin = "-----BEGIN GARDA ANCHOR-----"
	anchorEnd   = "-----END GARDA ANCHOR-----"
)

// What the comparison of one anchor with a bundle concluded.
const (
	AnchorMatch      = "match"
	AnchorMismatch   = "mismatch"
	AnchorNotCovered = "not_covered" // the bundle does not reach the anchor's entry
	AnchorNotChecked = "not_checked" // the chain does not hold up to the anchor
)

// AnchorCheck is the outcome for one anchor.
type AnchorCheck struct {
	Seq      int64  `json:"seq"`
	SignedAt string `json:"signed_at"`
	KeyID    string `json:"key_id"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

// AnchorBlock is the text of an anchor as it stands in the e-mail.
func AnchorBlock(h Head) string {
	return fmt.Sprintf("%s\nsite: %s\nseq: %d\nhash: %s\nsigned_at: %s\nkey: %s\nsignature: %s\n%s\n",
		anchorBegin, h.SiteID, h.Seq, h.EntryHash, h.SignedAt, h.KeyID, h.Signature, anchorEnd)
}

var anchorField = regexp.MustCompile(`^(site|seq|hash|signed_at|key|signature):(.*)$`)

// ParseAnchors reads every anchor block of a saved e-mail (.eml) or of text
// copied out of one. Quote marks and wrapped lines are tolerated.
func ParseAnchors(data []byte) ([]Head, error) {
	text := string(data)
	if body, ok := mailText(data, 0); ok && strings.Contains(body, anchorBegin) {
		text = body
	}
	var out []Head
	var cur map[string]string
	var last string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "> "))
		switch {
		case strings.Contains(line, anchorBegin):
			cur, last = map[string]string{}, ""
		case cur == nil:
		case strings.Contains(line, anchorEnd):
			h, err := anchorHead(cur)
			if err != nil {
				return nil, err
			}
			out, cur = append(out, h), nil
		default:
			if m := anchorField.FindStringSubmatch(line); m != nil {
				last = m[1]
				cur[last] = strings.TrimSpace(m[2])
			} else if last != "" {
				cur[last] += line
			}
		}
	}
	if cur != nil {
		return nil, errors.New("an anchor block has no END line")
	}
	if len(out) == 0 {
		return nil, errors.New("no anchor block found (" + anchorBegin + ")")
	}
	return out, nil
}

func anchorHead(f map[string]string) (Head, error) {
	for _, k := range []string{"site", "seq", "hash", "signed_at", "key", "signature"} {
		if f[k] == "" {
			return Head{}, fmt.Errorf("an anchor block has no %q line", k)
		}
	}
	seq, err := strconv.ParseInt(f["seq"], 10, 64)
	if err != nil || seq < 1 {
		return Head{}, fmt.Errorf("anchor seq %q is not a number", f["seq"])
	}
	h := Head{SiteID: strings.ToLower(f["site"]), Seq: seq, EntryHash: strings.ToLower(f["hash"]),
		SignedAt: f["signed_at"], KeyID: strings.ToLower(f["key"]), Signature: strings.ToLower(f["signature"])}
	if _, err := h.toSigner(); err != nil {
		return Head{}, fmt.Errorf("anchor at seq %d: %w", seq, err)
	}
	return h, nil
}

// mailText decodes the text parts of a mail message; ok is false when data is
// not one.
func mailText(data []byte, depth int) (string, bool) {
	m, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	return partText(m.Header.Get("Content-Type"), m.Header.Get("Content-Transfer-Encoding"), m.Body, depth), true
}

func partText(contentType, encoding string, r io.Reader, depth int) string {
	media, params, _ := mime.ParseMediaType(contentType)
	if strings.HasPrefix(media, "multipart/") && depth < 5 {
		var b strings.Builder
		mr := multipart.NewReader(r, params["boundary"])
		for {
			p, err := mr.NextRawPart()
			if err != nil {
				return b.String()
			}
			if t := p.Header.Get("Content-Type"); t == "" || strings.HasPrefix(t, "text/plain") || strings.HasPrefix(t, "multipart/") {
				b.WriteString(partText(t, p.Header.Get("Content-Transfer-Encoding"), p, depth+1))
				b.WriteString("\n")
			}
		}
	}
	switch strings.ToLower(encoding) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	raw, _ := io.ReadAll(io.LimitReader(r, 1<<20))
	return string(raw)
}

// checkAnchors compares every anchor with the bundle. The chain itself is
// checked by Verify; here only the anchor's signature and the hash at its seq.
func checkAnchors(b *Bundle, anchors []Head, pins []string) []AnchorCheck {
	var ring []signer.KeyringEntry
	for _, k := range b.Keyring {
		if e, err := k.toSigner(); err == nil {
			ring = append(ring, e)
		}
	}
	trust := signer.NewTrust(ring, pins)
	out := make([]AnchorCheck, 0, len(anchors))
	for _, a := range anchors {
		c := AnchorCheck{Seq: a.Seq, SignedAt: a.SignedAt, KeyID: a.KeyID}
		c.Status, c.Reason = checkAnchor(b, trust, a)
		out = append(out, c)
	}
	return out
}

func checkAnchor(b *Bundle, trust *signer.Trust, a Head) (status, reason string) {
	m := b.Manifest
	h, err := a.toSigner()
	if err != nil {
		return AnchorMismatch, err.Error()
	}
	if h.SiteID != m.SiteID {
		return AnchorMismatch, fmt.Sprintf("the anchor is for another site (%s), this bundle is for %s", h.SiteID, m.SiteID)
	}
	if p := trust.HeadProblem(h); p != "" {
		return AnchorMismatch, "the anchor does not hold against the signer keys: " + p
	}
	var got string
	switch {
	case a.Seq > m.LastSeq:
		exported, err := time.Parse(time.RFC3339Nano, m.ExportedAt)
		if m.ChainTipSeq < a.Seq && err == nil && !exported.Before(h.SignedAt) {
			return AnchorMismatch, fmt.Sprintf("the anchor is at seq %d, but the chain of this export ends at seq %d: entries that existed when the anchor was signed are gone", a.Seq, m.ChainTipSeq)
		}
		return AnchorNotCovered, fmt.Sprintf("the bundle ends at seq %d, before the anchor (seq %d): export a range that includes the anchor's day", m.LastSeq, a.Seq)
	case a.Seq < m.AnchorSeq:
		return AnchorNotCovered, fmt.Sprintf("the bundle starts after seq %d, past the anchor (seq %d): export a range that includes the anchor's day", m.AnchorSeq, a.Seq)
	case a.Seq == m.AnchorSeq && len(b.Entries) > 0:
		got = b.Entries[0].PrevHash
	default:
		e, ok := entryAt(b.Entries, a.Seq)
		if !ok {
			return AnchorMismatch, fmt.Sprintf("the bundle has no entry at seq %d", a.Seq)
		}
		got = e.EntryHash
	}
	if !strings.EqualFold(got, hex.EncodeToString(h.EntryHash)) {
		return AnchorMismatch, fmt.Sprintf("the entry at seq %d is not the one that was anchored (past rewritten)", a.Seq)
	}
	return AnchorMatch, ""
}

// applyAnchors adds the anchor checks to a result. A broken chain or bundle
// stays as it is, and an anchor it does not hold up to is never a match; a mismatch outranks everything else; an anchor the bundle
// does not reach spoils only an otherwise valid result.
func applyAnchors(res Result, checks []AnchorCheck) Result {
	res.Anchors = checks
	switch res.Status {
	case StatusBundle:
		for i := range checks {
			checks[i].Status, checks[i].Reason = AnchorNotChecked, "the bundle is unusable, so nothing can be said about this anchor"
		}
		return res
	case StatusBroken:
		for i, c := range checks {
			if c.Status == AnchorMatch && res.Break != nil && res.Break.Seq <= c.Seq {
				checks[i].Status = AnchorNotChecked
				checks[i].Reason = fmt.Sprintf("the chain breaks at seq %d, at or before the anchor (seq %d): the entry there no longer follows from the ones before it", res.Break.Seq, c.Seq)
			}
		}
		return res
	}
	for _, want := range []string{AnchorMismatch, AnchorNotCovered} {
		for _, c := range checks {
			if c.Status != want || (want == AnchorNotCovered && res.Status != StatusValid) {
				continue
			}
			res.Status = StatusAnchorNotCovered
			if want == AnchorMismatch {
				res.Status = StatusAnchorMismatch
			}
			res.Break = &Break{Seq: c.Seq, Kind: "anchor", ID: c.KeyID, Reason: c.Reason, Class: ClassHead}
			return res
		}
	}
	return res
}
