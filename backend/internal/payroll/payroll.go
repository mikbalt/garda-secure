// Package payroll holds the rule model and system defaults used by the TAQ-28
// recap (PR 2 wires the compute). PR 1 ships only the data types, defaults,
// per-kind param parsing, and the precedence lookup helper (D-133).
package payroll

import (
	"encoding/json"
	"fmt"

	"github.com/securepatrol/backend/internal/model"
)

// RuleKind is one of the five kinds the migration 022 CHECK allows.
type RuleKind string

const (
	OvertimeDaily      RuleKind = "overtime_daily"
	OvertimeWeekly     RuleKind = "overtime_weekly"
	NightDiff          RuleKind = "night_diff"
	HolidayMultiplier  RuleKind = "holiday_multiplier"
	ShiftAllowance     RuleKind = "shift_allowance"
)

// Kinds is every valid rule kind, in the order the UI lists them.
var Kinds = []RuleKind{OvertimeDaily, OvertimeWeekly, NightDiff, HolidayMultiplier, ShiftAllowance}

// ValidKind reports whether s is a known rule kind.
func ValidKind(s string) bool {
	for _, k := range Kinds {
		if string(k) == s {
			return true
		}
	}
	return false
}

// Params holds one rule's parameters. Only the fields of the rule's kind are
// read; the others stay zero. Multipliers are hours->money ratios (float is
// fine, the compute keeps money as int64 micros when it applies them).
type Params struct {
	// overtime_daily, overtime_weekly
	ThresholdHours float64 `json:"threshold_hours,omitempty"`
	// overtime_*, night_diff, holiday_multiplier
	Multiplier float64 `json:"multiplier,omitempty"`
	// night_diff: site-local HH:MM window
	WindowStart string `json:"window_start,omitempty"`
	WindowEnd   string `json:"window_end,omitempty"`
	// holiday_multiplier: "public" (bundled calendar) | "client" (per-client override)
	Scope string `json:"scope,omitempty"`
	// shift_allowance: flat rupiah per shift
	AmountRupiah int64  `json:"amount_rupiah,omitempty"`
	AppliesTo    string `json:"applies_to,omitempty"` // every_shift | night | holiday
}

// ParseParams decodes and validates the params JSON for the given kind.
// It returns the normalised JSON so storage never holds unknown keys.
func ParseParams(kind RuleKind, raw json.RawMessage) (Params, json.RawMessage, error) {
	var p Params
	if len(raw) == 0 {
		return p, nil, fmt.Errorf("params required")
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, nil, fmt.Errorf("params must be a JSON object: %w", err)
	}
	switch kind {
	case OvertimeDaily, OvertimeWeekly:
		if p.ThresholdHours <= 0 || p.ThresholdHours > 168 {
			return p, nil, fmt.Errorf("threshold_hours must be between 0 and 168")
		}
		if p.Multiplier <= 0 || p.Multiplier > 10 {
			return p, nil, fmt.Errorf("multiplier must be between 0 and 10")
		}
		p = Params{ThresholdHours: p.ThresholdHours, Multiplier: p.Multiplier}
	case NightDiff:
		if !isHHMM(p.WindowStart) || !isHHMM(p.WindowEnd) {
			return p, nil, fmt.Errorf("window_start and window_end must be HH:MM")
		}
		if p.Multiplier <= 0 || p.Multiplier > 10 {
			return p, nil, fmt.Errorf("multiplier must be between 0 and 10")
		}
		p = Params{WindowStart: p.WindowStart, WindowEnd: p.WindowEnd, Multiplier: p.Multiplier}
	case HolidayMultiplier:
		if p.Multiplier <= 0 || p.Multiplier > 10 {
			return p, nil, fmt.Errorf("multiplier must be between 0 and 10")
		}
		if p.Scope != "public" && p.Scope != "client" {
			return p, nil, fmt.Errorf("scope must be public or client")
		}
		p = Params{Multiplier: p.Multiplier, Scope: p.Scope}
	case ShiftAllowance:
		if p.AmountRupiah < 0 {
			return p, nil, fmt.Errorf("amount_rupiah must be at or above 0")
		}
		if p.AppliesTo != "every_shift" && p.AppliesTo != "night" && p.AppliesTo != "holiday" {
			return p, nil, fmt.Errorf("applies_to must be every_shift, night or holiday")
		}
		p = Params{AmountRupiah: p.AmountRupiah, AppliesTo: p.AppliesTo}
	default:
		return p, nil, fmt.Errorf("unknown rule_kind %q", kind)
	}
	out, err := json.Marshal(p)
	if err != nil {
		return p, nil, err
	}
	return p, out, nil
}

func isHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	return s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9' &&
		s[3] >= '0' && s[3] <= '9' && s[4] >= '0' && s[4] <= '9' &&
		h >= 0 && h < 24 && m >= 0 && m < 60
}

// SystemDefaults are the fallback params for when no rule row matches. They
// keep the recap sensible on a fresh install (architect §2.3).
var SystemDefaults = map[RuleKind]Params{
	OvertimeDaily:     {ThresholdHours: 8, Multiplier: 1.5},
	OvertimeWeekly:    {ThresholdHours: 40, Multiplier: 2.0},
	NightDiff:         {WindowStart: "22:00", WindowEnd: "05:00", Multiplier: 1.25},
	HolidayMultiplier: {Multiplier: 2.0, Scope: "public"},
	ShiftAllowance:    {AmountRupiah: 0, AppliesTo: "every_shift"},
}

// Scope is who a resolved rule is picked for. SiteID and GuardGroupID are
// empty when the guard is not at a site or in a group.
type Scope struct {
	ClientID     string
	SiteID       string
	GuardGroupID string
}

// Effective is the rule chosen for a Scope, with the level that matched. Level
// is "guard_group" | "site" | "client" | "system_default".
type Effective struct {
	Kind   RuleKind
	Params Params
	Level  string
	RuleID string // empty on system_default
}

// ResolveEffective picks the highest-precedence rule for scope and kind. A nil
// rows slice (or no match) returns the system default. The first row whose
// scope columns satisfy precedence wins; rows must be filtered to active ones
// (valid_to IS NULL or in the future) by the caller.
func ResolveEffective(rows []model.PayrollRule, scope Scope, kind RuleKind) Effective {
	// Order: guard_group > site > client > default.
	var byGroup, bySite, byClient *model.PayrollRule
	for i := range rows {
		r := &rows[i]
		if r.RuleKind != string(kind) || r.ClientID != scope.ClientID {
			continue
		}
		switch {
		case r.GuardGroupID != nil && scope.GuardGroupID != "" && *r.GuardGroupID == scope.GuardGroupID:
			if byGroup == nil || r.ValidFrom.After(byGroup.ValidFrom) {
				byGroup = r
			}
		case r.SiteID != nil && scope.SiteID != "" && *r.SiteID == scope.SiteID && r.GuardGroupID == nil:
			if bySite == nil || r.ValidFrom.After(bySite.ValidFrom) {
				bySite = r
			}
		case r.SiteID == nil && r.GuardGroupID == nil:
			if byClient == nil || r.ValidFrom.After(byClient.ValidFrom) {
				byClient = r
			}
		}
	}
	for _, c := range []struct {
		row   *model.PayrollRule
		level string
	}{{byGroup, "guard_group"}, {bySite, "site"}, {byClient, "client"}} {
		if c.row == nil {
			continue
		}
		var p Params
		_ = json.Unmarshal(c.row.Params, &p)
		return Effective{Kind: kind, Params: p, Level: c.level, RuleID: c.row.ID}
	}
	return Effective{Kind: kind, Params: SystemDefaults[kind], Level: "system_default"}
}
