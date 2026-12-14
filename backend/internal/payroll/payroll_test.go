package payroll

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/securepatrol/backend/internal/model"
)

func mustParams(t *testing.T, kind RuleKind, in Params) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	_, norm, err := ParseParams(kind, b)
	if err != nil {
		t.Fatalf("ParseParams %s: %v", kind, err)
	}
	return norm
}

func rule(id, client string, site, group *string, kind RuleKind, params json.RawMessage) model.PayrollRule {
	return model.PayrollRule{
		ID: id, ClientID: client, SiteID: site, GuardGroupID: group,
		RuleKind: string(kind), Params: params,
		ValidFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func ptr(s string) *string { return &s }

// Every combination of the four precedence levels (D-133): a guard group row
// beats a site row beats a client row beats the system default. Each case
// seeds the rows below the level it tests, so the returned Level proves
// precedence, not absence.
func TestResolveEffectivePrecedence(t *testing.T) {
	client, site, group := "c1", "s1", "g1"
	otClient := mustParams(t, OvertimeDaily, Params{ThresholdHours: 8, Multiplier: 1.5})
	otSite := mustParams(t, OvertimeDaily, Params{ThresholdHours: 7, Multiplier: 1.75})
	otGroup := mustParams(t, OvertimeDaily, Params{ThresholdHours: 6, Multiplier: 2.0})
	cases := []struct {
		name  string
		rows  []model.PayrollRule
		scope Scope
		kind  RuleKind
		level string
		want  Params
	}{
		{
			name:  "system default when no row",
			rows:  nil,
			scope: Scope{ClientID: client, SiteID: site, GuardGroupID: group},
			kind:  OvertimeDaily,
			level: "system_default",
			want:  SystemDefaults[OvertimeDaily],
		},
		{
			name:  "client row wins over default",
			rows:  []model.PayrollRule{rule("r-c", client, nil, nil, OvertimeDaily, otClient)},
			scope: Scope{ClientID: client, SiteID: site, GuardGroupID: group},
			kind:  OvertimeDaily,
			level: "client",
			want:  Params{ThresholdHours: 8, Multiplier: 1.5},
		},
		{
			name: "site row wins over client",
			rows: []model.PayrollRule{
				rule("r-c", client, nil, nil, OvertimeDaily, otClient),
				rule("r-s", client, ptr(site), nil, OvertimeDaily, otSite),
			},
			scope: Scope{ClientID: client, SiteID: site, GuardGroupID: group},
			kind:  OvertimeDaily,
			level: "site",
			want:  Params{ThresholdHours: 7, Multiplier: 1.75},
		},
		{
			name: "guard group row wins over site and client",
			rows: []model.PayrollRule{
				rule("r-c", client, nil, nil, OvertimeDaily, otClient),
				rule("r-s", client, ptr(site), nil, OvertimeDaily, otSite),
				rule("r-g", client, nil, ptr(group), OvertimeDaily, otGroup),
			},
			scope: Scope{ClientID: client, SiteID: site, GuardGroupID: group},
			kind:  OvertimeDaily,
			level: "guard_group",
			want:  Params{ThresholdHours: 6, Multiplier: 2.0},
		},
		{
			name: "site row from another site does not match",
			rows: []model.PayrollRule{
				rule("r-c", client, nil, nil, OvertimeDaily, otClient),
				rule("r-other", client, ptr("other-site"), nil, OvertimeDaily, otSite),
			},
			scope: Scope{ClientID: client, SiteID: site},
			kind:  OvertimeDaily,
			level: "client",
			want:  Params{ThresholdHours: 8, Multiplier: 1.5},
		},
		{
			name: "group row ignored when guard is not in it",
			rows: []model.PayrollRule{
				rule("r-c", client, nil, nil, OvertimeDaily, otClient),
				rule("r-g", client, nil, ptr(group), OvertimeDaily, otGroup),
			},
			scope: Scope{ClientID: client, SiteID: site},
			kind:  OvertimeDaily,
			level: "client",
			want:  Params{ThresholdHours: 8, Multiplier: 1.5},
		},
		{
			name: "another client's row is ignored",
			rows: []model.PayrollRule{
				rule("r-foreign", "c2", nil, nil, OvertimeDaily, otClient),
			},
			scope: Scope{ClientID: client, SiteID: site},
			kind:  OvertimeDaily,
			level: "system_default",
			want:  SystemDefaults[OvertimeDaily],
		},
		{
			name: "rule_kind other than requested is ignored",
			rows: []model.PayrollRule{
				rule("r-weekly", client, nil, nil, OvertimeWeekly, mustParams(t, OvertimeWeekly, Params{ThresholdHours: 40, Multiplier: 2})),
			},
			scope: Scope{ClientID: client, SiteID: site},
			kind:  OvertimeDaily,
			level: "system_default",
			want:  SystemDefaults[OvertimeDaily],
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveEffective(tc.rows, tc.scope, tc.kind)
			if got.Level != tc.level {
				t.Errorf("level = %q, want %q", got.Level, tc.level)
			}
			if got.Params != tc.want {
				t.Errorf("params = %+v, want %+v", got.Params, tc.want)
			}
		})
	}
}

func TestParseParamsRejectsBadShapes(t *testing.T) {
	cases := []struct {
		kind RuleKind
		raw  string
	}{
		{OvertimeDaily, `{}`},
		{OvertimeDaily, `{"threshold_hours": -1, "multiplier": 1.5}`},
		{OvertimeDaily, `{"threshold_hours": 8, "multiplier": 0}`},
		{NightDiff, `{"window_start": "25:00", "window_end": "05:00", "multiplier": 1.25}`},
		{NightDiff, `{"window_start": "22:00", "window_end": "ab:cd", "multiplier": 1.25}`},
		{HolidayMultiplier, `{"multiplier": 2, "scope": "other"}`},
		{ShiftAllowance, `{"amount_rupiah": -1, "applies_to": "night"}`},
		{ShiftAllowance, `{"amount_rupiah": 25000, "applies_to": "weekend"}`},
		{"unknown_kind", `{}`},
	}
	for _, tc := range cases {
		t.Run(string(tc.kind)+"/"+tc.raw, func(t *testing.T) {
			if _, _, err := ParseParams(tc.kind, json.RawMessage(tc.raw)); err == nil {
				t.Errorf("accepted bad params")
			}
		})
	}
}

// ParseParams drops unknown keys so they never reach storage.
func TestParseParamsNormalisesParams(t *testing.T) {
	in := `{"threshold_hours": 9, "multiplier": 1.5, "ignored": "nope"}`
	_, norm, err := ParseParams(OvertimeDaily, json.RawMessage(in))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(norm, &m); err != nil {
		t.Fatal(err)
	}
	if _, has := m["ignored"]; has {
		t.Errorf("normalised params kept unknown key: %s", norm)
	}
}
