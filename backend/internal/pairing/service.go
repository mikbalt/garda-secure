package pairing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/secret"
	"github.com/securepatrol/backend/internal/service"
)

// Errors of D-194. A caller who does not hold the bound install ID learns
// only "unknown", "dead" or "used"; issuer routes answer 404 for a token
// that is not the caller's, as for one that does not exist.
var (
	ErrCodeInvalid     = service.NotFound("pair_code_invalid", "unknown pair code")
	ErrCodeExpired     = service.Gone("pair_code_expired", "the pair code has expired")
	ErrCodeUsed        = service.Conflict("pair_code_used", "the pair code was already used")
	ErrWrongDevice     = service.Conflict("pair_wrong_device", "this pair code is for another kind of device")
	ErrDenied          = service.Forbidden("pair_denied", "the pairing was refused")
	ErrApprovalExpired = service.Gone("pair_approval_expired", "the pairing was not approved in time")
	ErrNotScanned      = service.Conflict("pair_not_scanned", "no device has scanned the code yet")
	ErrDecided         = service.Conflict("pair_decided", "the pairing was already decided")
	ErrNotFound        = service.NotFound("not_found", "not found")
)

// RedeemResult is what a scan or a poll hands back.
type RedeemResult interface{ isRedeemResult() }

// AwaitingApproval: the device waits for Setujui. FirstScan is true for the
// scan that bound the token (audited as pair_scanned).
type AwaitingApproval struct {
	FirstScan bool
	Token     Token
}

// TabletEnrollment is the credential of a paired tablet (D-195).
type TabletEnrollment struct {
	DeviceID     string
	Realm        string
	SiteID       string
	OfflineToken secret.Value
}

// PhoneEnrollment is the credential of a paired guard phone (D-196): the
// cookie secret of its guard_phones row.
type PhoneEnrollment struct {
	PhoneID string
	GuardID string
	SiteID  string
	Cookie  secret.Value
}

func (AwaitingApproval) isRedeemResult() {}
func (TabletEnrollment) isRedeemResult() {}
func (PhoneEnrollment) isRedeemResult()  {}

// PhoneIdle is how long a phone session lasts without use (D-196).
const PhoneIdle = 30 * 24 * time.Hour

// TabletAccounts issues a tablet's Keycloak credential (D-195): it creates
// the token's device user, or reuses userID (or the user tagged with the
// token's ID) after logging out its sessions, and returns a fresh offline
// refresh token.
type TabletAccounts interface {
	Credential(ctx context.Context, t Token, userID string) (string, secret.Value, error)
}

// Service runs the token lifecycle.
type Service struct {
	DB       *pgxpool.Pool
	Now      func() time.Time
	Accounts TabletAccounts
}

// Issue creates a token for scope; by is the issuer (realm/subject). The
// code is returned once and never stored.
func (s *Service) Issue(ctx context.Context, by string, scope Scope) (Token, Code, error) {
	code := NewCode()
	t, err := insertToken(ctx, s.DB, scope, by, code.Hash(), s.Now())
	return t, code, err
}

// Get returns the issuer's token.
func (s *Service) Get(ctx context.Context, by, id string) (Token, error) {
	t, err := tokenByID(ctx, s.DB, id)
	if errors.Is(err, repository.ErrNotFound) || err == nil && t.CreatedBy != by {
		return Token{}, ErrNotFound
	}
	return t, err
}

// Approve is Setujui; Deny is Tolak.
func (s *Service) Approve(ctx context.Context, by, id string) error {
	return s.decide(ctx, by, id, true)
}
func (s *Service) Deny(ctx context.Context, by, id string) error { return s.decide(ctx, by, id, false) }

func (s *Service) decide(ctx context.Context, by, id string, approve bool) error {
	now := s.Now()
	ok, err := decide(ctx, s.DB, id, by, approve, now)
	if err != nil || ok {
		return err
	}
	t, err := s.Get(ctx, by, id)
	if err != nil {
		return err
	}
	switch t.StateAt(now).(type) {
	case ApprovalExpired:
		return ErrApprovalExpired
	case Approved, Denied:
		return ErrDecided
	}
	return ErrNotScanned
}

// Cancel closes an open token (the issuer closed the QR). Closing a dead
// token again is a no-op; a scanned one must be denied instead.
func (s *Service) Cancel(ctx context.Context, by, id string) error {
	ok, err := cancel(ctx, s.DB, id, by, s.Now())
	if err != nil || ok {
		return err
	}
	t, err := s.Get(ctx, by, id)
	if err != nil {
		return err
	}
	if t.ScannedAt != nil {
		return ErrCodeUsed
	}
	return nil
}

// Redeem is a device's scan or poll. The first scan binds the token to id;
// after Setujui only the same id collects the credential, again within
// CollectWindow when an answer was lost. A client of the other kind never
// binds the token (pair_wrong_device).
func (s *Service) Redeem(ctx context.Context, code Code, id InstallID, client ClientKind, label string) (RedeemResult, error) {
	now := s.Now()
	var out RedeemResult
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		t, bound, err := scan(ctx, tx, code, id, client, label, now)
		if err != nil || bound {
			out = AwaitingApproval{FirstScan: true, Token: t}
			return err
		}
		t, err = tokenByCodeForUpdate(ctx, tx, code) // serialises the polls of one token
		switch {
		case errors.Is(err, repository.ErrNotFound):
			return ErrCodeInvalid
		case err != nil:
			return err
		case t.scope() != client.scope():
			return ErrWrongDevice
		case t.ScannedAt == nil:
			return ErrCodeExpired // cancelled or past its scan window
		case subtle.ConstantTimeCompare(t.installHash, id.Hash()) != 1:
			return ErrCodeUsed
		}
		switch st := t.StateAt(now).(type) {
		case Denied:
			return ErrDenied
		case ApprovalExpired:
			return ErrApprovalExpired
		case Scanned:
			out = AwaitingApproval{Token: t}
			return nil
		case Approved:
			if !now.Before(st.At.Add(CollectWindow)) {
				return ErrCodeUsed
			}
			if t.GuardID != nil {
				out, err = collectPhone(ctx, tx, t, now)
			} else {
				out, err = s.collect(ctx, tx, t)
			}
			return err
		}
		return ErrCodeUsed
	})
	return out, err
}

// collect issues the tablet credential and, the first time, the active
// devices row of the token's site (D-195).
func (s *Service) collect(ctx context.Context, tx pgx.Tx, t Token) (TabletEnrollment, error) {
	userID := ""
	if t.DeviceID != nil {
		d, err := repository.GetDevice(ctx, tx, *t.DeviceID)
		if err != nil {
			return TabletEnrollment{}, err
		}
		userID = d.KeycloakUserID
	}
	userID, token, err := s.Accounts.Credential(ctx, t, userID)
	if err != nil {
		return TabletEnrollment{}, err
	}
	if t.DeviceID == nil {
		d, err := repository.InsertPairedDevice(ctx, tx, t.Realm, userID, t.Label, t.SiteID, t.CreatedBy, *t.ApprovedAt)
		if err != nil {
			return TabletEnrollment{}, err
		}
		if err := setDevice(ctx, tx, t.ID, d.ID); err != nil {
			return TabletEnrollment{}, err
		}
		t.DeviceID = &d.ID
	}
	return TabletEnrollment{DeviceID: *t.DeviceID, Realm: t.Realm, SiteID: t.SiteID, OfflineToken: token}, nil
}

// collectPhone issues the phone's cookie secret: the first time a new
// guard_phones row that replaces the guard's previous phone, after a lost
// answer a new secret for the same row, so the previous one stops working.
func collectPhone(ctx context.Context, tx pgx.Tx, t Token, now time.Time) (PhoneEnrollment, error) {
	cookie := newPhoneSecret()
	h := sha256.Sum256([]byte(cookie.Reveal()))
	var id string
	if t.PhoneID == nil {
		var err error
		if id, err = insertPhone(ctx, tx, t, h[:], now); err != nil {
			return PhoneEnrollment{}, err
		}
	} else {
		ok, err := rekeyPhone(ctx, tx, *t.PhoneID, h[:], now)
		if err != nil {
			return PhoneEnrollment{}, err
		}
		if !ok {
			return PhoneEnrollment{}, ErrCodeUsed // revoked since: it never comes back
		}
		id = *t.PhoneID
	}
	return PhoneEnrollment{PhoneID: id, GuardID: *t.GuardID, SiteID: t.SiteID, Cookie: cookie}, nil
}

// newPhoneSecret is 256 bits from crypto/rand, base64url without padding.
func newPhoneSecret() secret.Value {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return secret.New(base64.RawURLEncoding.EncodeToString(b[:]))
}

// PhoneSecretLen is the length of a phone cookie secret.
const PhoneSecretLen = 43
