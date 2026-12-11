package repository

import (
	"context"
	"fmt"
	"time"
)

// The daily anchor e-mail (TAQ-22, D-128). The anchor is a site's newest
// signed head (migration 013, TAQ-56); this file reads it two ways: the
// scheduler asks for the newest head at send time, the audit endpoint asks
// for the newest head sealed on a given local date.

// AnchorHead is a signed head of a site, as hex text, and how the chain
// looks now.
type AnchorHead struct {
	Seq       int64
	EntryHash string
	SignedAt  time.Time
	KeyID     string
	Signature string
	ChainSeq  int64 // the chain's own head (0: none): entries after Seq are not signed yet
	// Intact: the chain still has the signed hash at Seq. False means the
	// signed entry was removed or replaced.
	Intact    bool
	EntryDate *time.Time // when the anchored record was entered; nil when not Intact
}

const anchorHeadColumns = `s.seq, encode(s.entry_hash, 'hex'), s.signed_at, s.key_id, encode(s.signature, 'hex'),
	coalesce((SELECT last_seq FROM record_chain_heads WHERE site_id = s.site_id), 0),
	c.seq IS NOT NULL, c.created_at`

const anchorHeadFrom = `FROM signed_heads s
	LEFT JOIN record_chain c ON c.site_id = s.site_id AND c.seq = s.seq AND c.entry_hash = s.entry_hash`

// LatestSignedHead returns the newest signed head of the site, or
// ErrNotFound when the site was never signed.
func LatestSignedHead(ctx context.Context, db DBTX, siteID string) (*AnchorHead, error) {
	var h AnchorHead
	err := db.QueryRow(ctx, `SELECT `+anchorHeadColumns+` `+anchorHeadFrom+`
		WHERE s.site_id = $1::uuid ORDER BY s.seq DESC, s.id DESC LIMIT 1`, siteID,
	).Scan(&h.Seq, &h.EntryHash, &h.SignedAt, &h.KeyID, &h.Signature, &h.ChainSeq, &h.Intact, &h.EntryDate)
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &h, nil
}

// AnchorForDate returns the newest signed head of the site whose signed_at
// falls on `date` in the site's `loc` time zone, or ErrNotFound when no
// head was signed that day. Date is formatted YYYY-MM-DD.
func AnchorForDate(ctx context.Context, db DBTX, siteID, date string, loc *time.Location) (*AnchorHead, error) {
	day, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return nil, fmt.Errorf("AnchorForDate: %w", err)
	}
	from, to := day, day.AddDate(0, 0, 1)
	var h AnchorHead
	err = db.QueryRow(ctx, `SELECT `+anchorHeadColumns+` `+anchorHeadFrom+`
		WHERE s.site_id = $1::uuid AND s.signed_at >= $2 AND s.signed_at < $3
		ORDER BY s.seq DESC, s.id DESC LIMIT 1`, siteID, from, to,
	).Scan(&h.Seq, &h.EntryHash, &h.SignedAt, &h.KeyID, &h.Signature, &h.ChainSeq, &h.Intact, &h.EntryDate)
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &h, nil
}
