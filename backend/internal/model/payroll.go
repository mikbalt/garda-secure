package model

import (
	"encoding/json"
	"time"
)

// PayrollRule is one overtime, night-diff, holiday or allowance rule scoped to
// a client, a site or a guard group (TAQ-33 PR 1, D-133). Precedence at lookup
// time is guard_group > site > client > system default (built into Go, no row).
type PayrollRule struct {
	ID           string          `json:"id"`
	ClientID     string          `json:"client_id"`
	SiteID       *string         `json:"site_id,omitempty"`
	GuardGroupID *string         `json:"guard_group_id,omitempty"`
	RuleKind     string          `json:"rule_kind"`
	Params       json.RawMessage `json:"params"`
	ValidFrom    time.Time       `json:"valid_from"`
	ValidTo      *time.Time      `json:"valid_to,omitempty"`
	CreatedBy    string          `json:"created_by"`
	CreatedAt    time.Time       `json:"created_at"`
}
