---
status: Superseded
date: 2026-12-19
supersedes: []
superseded_by: [D-190]
amends: [D-133]
amended_by: []
---
# D-147 - Payroll rule kinds the recap never applied are removed: `overtime_weekly`, `holiday_multiplier` (TAQ-81)
- **Status.** accepted (owner authorised removing dead code, 2026-12-19).
- **Context.** D-133 stored five rule kinds; the compute of D-134 reads only `overtime_daily` (threshold), `night_diff`
  (window) and `shift_allowance`. A weekly-overtime or holiday rule could be saved, was part of `rule_set_hash`, and changed
  no figure: holiday hours come from the holiday calendars (D-136) whether or not a rule exists.
- **Decision.** The API, the settings tab and the database accept the three applied kinds only (400 `payroll_rule_kind` for
  the others). Migration 028 deletes the rows of the two kinds and narrows the `rule_kind` CHECK. A unit test fails when a
  kind in `payroll.Kinds` has no effect on the recap.
- **Consequences.** No pay figure changes. A client that had such a row gets a new `rule_set_hash`, and so a new seal, the
  next time a month is closed, as after any rule delete. Weekly overtime or a holiday multiplier comes back as a new kind
  together with the compute that applies it. The multipliers of `overtime_daily` and `night_diff` are still stored and not
  applied (no base pay rate yet, D-134); they stay, because their kinds are applied.
- **References.** `backend/migrations/028_payroll_rule_kinds.up.sql`, `backend/internal/payroll/{payroll,ruleset}.go`,
  `TestEveryAcceptedRuleKindIsApplied` in `backend/internal/payroll/compute_test.go`, D-133, D-134, D-136.
