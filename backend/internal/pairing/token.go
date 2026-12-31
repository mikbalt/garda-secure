package pairing

import "time"

// Windows of D-194 (PairToken.tla: TTL, ApprovalWindow, CollectWindow).
const (
	TTL            = 10 * time.Minute // a QR can be scanned
	ApprovalWindow = 5 * time.Minute  // Setujui after the scan
	CollectWindow  = 10 * time.Minute // a lost answer is collected again after Setujui
)

// Scope is what a token pairs. Sealed: SiteScope or GuardScope.
type Scope interface{ isScope() }

// SiteScope pairs a tablet for one site (D-195).
type SiteScope struct {
	Realm  string
	SiteID string
}

// GuardScope pairs one guard's own phone at one site (D-196).
type GuardScope struct {
	Realm   string
	SiteID  string
	GuardID string
}

func (SiteScope) isScope()  {}
func (GuardScope) isScope() {}

// ClientKind is the device that redeems: a tablet takes site tokens, a phone
// guard tokens (D-194).
type ClientKind string

const (
	ClientTablet ClientKind = "tablet"
	ClientPhone  ClientKind = "phone"
)

// ParseClient reads the redeem body's client.
func ParseClient(s string) (ClientKind, error) {
	switch k := ClientKind(s); k {
	case ClientTablet, ClientPhone:
		return k, nil
	}
	return "", ErrInvalid
}

// scope is the pair_tokens.scope a client may scan.
func (k ClientKind) scope() string {
	if k == ClientPhone {
		return "guard"
	}
	return "site"
}

// Token is one pair_tokens row.
type Token struct {
	ID          string
	Realm       string
	SiteID      string
	CreatedBy   string // realm/subject of the issuer, the only one who decides
	CreatedAt   time.Time
	ExpiresAt   time.Time
	CancelledAt *time.Time
	ScannedAt   *time.Time
	Label       string
	ApprovedAt  *time.Time
	DeniedAt    *time.Time
	DeviceID    *string // tablet: set on the first collection
	GuardID     *string // set for a guard token (phone)
	PhoneID     *string // phone: set on the first collection

	installHash []byte
}

// scope is the token's pair_tokens.scope.
func (t Token) scope() string {
	if t.GuardID != nil {
		return "guard"
	}
	return "site"
}

// State is a token's state; the time-based ones are derived by StateAt.
type State interface{ isState() }

type (
	Open      struct{}
	Cancelled struct{ At time.Time }
	// Scanned is waiting for Setujui and holds no credential.
	Scanned struct {
		At    time.Time
		Label string
	}
	Denied struct {
		Scanned Scanned
		At      time.Time
	}
	// Approved has DeviceID (tablet) or PhoneID (phone) "" until the
	// first collection.
	Approved struct {
		Scanned  Scanned
		At       time.Time
		DeviceID string
		PhoneID  string
	}
	Expired         struct{}
	ApprovalExpired struct{ Scanned Scanned }
)

func (Open) isState()            {}
func (Cancelled) isState()       {}
func (Scanned) isState()         {}
func (Denied) isState()          {}
func (Approved) isState()        {}
func (Expired) isState()         {}
func (ApprovalExpired) isState() {}

// StateAt is the token's state at now.
func (t Token) StateAt(now time.Time) State {
	switch {
	case t.CancelledAt != nil:
		return Cancelled{At: *t.CancelledAt}
	case t.ScannedAt == nil && !now.Before(t.ExpiresAt):
		return Expired{}
	case t.ScannedAt == nil:
		return Open{}
	}
	sc := Scanned{At: *t.ScannedAt, Label: t.Label}
	switch {
	case t.ApprovedAt != nil:
		a := Approved{Scanned: sc, At: *t.ApprovedAt}
		if t.DeviceID != nil {
			a.DeviceID = *t.DeviceID
		}
		if t.PhoneID != nil {
			a.PhoneID = *t.PhoneID
		}
		return a
	case t.DeniedAt != nil:
		return Denied{Scanned: sc, At: *t.DeniedAt}
	case !now.Before(sc.At.Add(ApprovalWindow)):
		return ApprovalExpired{Scanned: sc}
	}
	return sc
}

// StateName is the API name of a state (GET /pair-tokens/:id).
func StateName(s State) string {
	switch s.(type) {
	case Open:
		return "open"
	case Cancelled:
		return "cancelled"
	case Scanned:
		return "scanned"
	case Denied:
		return "denied"
	case Approved:
		return "approved"
	case Expired:
		return "expired"
	case ApprovalExpired:
		return "approval_expired"
	}
	return "unknown"
}
