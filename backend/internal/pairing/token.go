package pairing

import "time"

// Windows of D-194 (PairToken.tla: TTL, ApprovalWindow, CollectWindow).
const (
	TTL            = 10 * time.Minute // a QR can be scanned
	ApprovalWindow = 5 * time.Minute  // Setujui after the scan
	CollectWindow  = 10 * time.Minute // a lost answer is collected again after Setujui
)

// Scope is what a token pairs. Sealed: SiteScope is the only kind until
// D-196 adds the guard phone.
type Scope interface{ isScope() }

// SiteScope pairs a tablet for one site.
type SiteScope struct {
	Realm  string
	SiteID string
}

func (SiteScope) isScope() {}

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
	DeviceID    *string // set on the first collection

	installHash []byte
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
	// Approved has DeviceID "" until the first collection.
	Approved struct {
		Scanned  Scanned
		At       time.Time
		DeviceID string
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
