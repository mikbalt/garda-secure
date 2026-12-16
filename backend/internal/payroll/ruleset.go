package payroll

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"github.com/securepatrol/backend/internal/model"
)

// RuleSet is the resolved rule snapshot for one recap run (site, period).
// Hash() is stable: the same input rows produce the same digest regardless of
// their SELECT order, so a replay of an old month with the original rule rows
// reproduces the recap_runs.rule_set_hash byte for byte (D-134).
type RuleSet struct {
	ClientID string
	SiteID   string
	// Rows are sorted by (rule_kind, scope hierarchy, id) for a deterministic
	// Hash; callers pass the raw rows from the DB.
	Rows []model.PayrollRule
	// Resolved effective params per kind at (client, site); guard-group scope
	// has no data in PR 2 (no guard_groups table) so the lookup stops at site.
	overtimeDaily     Params
	overtimeWeekly    Params
	nightDiff         Params
	holidayMultiplier Params
	shiftAllowance    Params
}

// NewRuleSet filters rows active at asOf (valid_from <= asOf and valid_to is
// NULL or > asOf), sorts them, and resolves the effective params for the
// (client, site) scope.
func NewRuleSet(rows []model.PayrollRule, clientID, siteID string, asOf time.Time) RuleSet {
	active := make([]model.PayrollRule, 0, len(rows))
	for _, r := range rows {
		if r.ClientID != clientID {
			continue
		}
		if !r.ValidFrom.After(asOf) && (r.ValidTo == nil || r.ValidTo.After(asOf)) {
			active = append(active, r)
		}
	}
	sort.Slice(active, func(i, j int) bool { return lessRow(active[i], active[j]) })
	rs := RuleSet{ClientID: clientID, SiteID: siteID, Rows: active}
	scope := Scope{ClientID: clientID, SiteID: siteID}
	rs.overtimeDaily = ResolveEffective(active, scope, OvertimeDaily).Params
	rs.overtimeWeekly = ResolveEffective(active, scope, OvertimeWeekly).Params
	rs.nightDiff = ResolveEffective(active, scope, NightDiff).Params
	rs.holidayMultiplier = ResolveEffective(active, scope, HolidayMultiplier).Params
	rs.shiftAllowance = ResolveEffective(active, scope, ShiftAllowance).Params
	return rs
}

func (r RuleSet) OvertimeDaily(_ string) Params     { return r.overtimeDaily }
func (r RuleSet) OvertimeWeekly(_ string) Params    { return r.overtimeWeekly }
func (r RuleSet) NightDiff(_ string) Params         { return r.nightDiff }
func (r RuleSet) HolidayMultiplier(_ string) Params { return r.holidayMultiplier }
func (r RuleSet) ShiftAllowance(_ string) Params    { return r.shiftAllowance }

// Hash is sha256 of the canonicalised rule rows (sorted; params re-parsed
// through ParseParams so unknown keys and key order never leak in). A rule
// edit changes the hash; a SELECT re-order does not.
func (r RuleSet) Hash() string {
	type canon struct {
		Kind      string          `json:"kind"`
		Client    string          `json:"client"`
		Site      string          `json:"site"`
		Group     string          `json:"group"`
		ValidFrom string          `json:"valid_from"`
		ValidTo   string          `json:"valid_to"`
		Params    json.RawMessage `json:"params"`
	}
	rows := make([]canon, 0, len(r.Rows))
	for _, row := range r.Rows {
		_, norm, err := ParseParams(RuleKind(row.RuleKind), row.Params)
		if err != nil {
			// A row that would not parse should not exist, but keep going:
			// hash the raw bytes rather than silently drop it.
			norm = row.Params
		}
		rows = append(rows, canon{
			Kind: row.RuleKind, Client: row.ClientID,
			Site: strDeref(row.SiteID), Group: strDeref(row.GuardGroupID),
			ValidFrom: row.ValidFrom.UTC().Format(time.RFC3339),
			ValidTo:   validToStr(row.ValidTo), Params: norm,
		})
	}
	b, _ := json.Marshal(rows)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func validToStr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func lessRow(a, b model.PayrollRule) bool {
	if a.RuleKind != b.RuleKind {
		return a.RuleKind < b.RuleKind
	}
	as, bs := strDeref(a.SiteID), strDeref(b.SiteID)
	if as != bs {
		return as < bs
	}
	ag, bg := strDeref(a.GuardGroupID), strDeref(b.GuardGroupID)
	if ag != bg {
		return ag < bg
	}
	return a.ID < b.ID
}
