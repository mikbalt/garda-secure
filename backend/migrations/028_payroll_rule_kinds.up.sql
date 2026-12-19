-- 028 TAQ-81: payroll_rules stops accepting 'overtime_weekly' and
-- 'holiday_multiplier'. The recap never applied either kind (holiday hours come
-- from the holiday calendars of migration 025), so their rows are deleted: no
-- pay figure changes, only the rule_set_hash of the next close (D-147).
-- The params CHECK of 022 keeps its branches for the two kinds; the kind CHECK
-- below makes them unreachable. ASCII only (embedded Postgres under Windows may
-- not be UTF-8).

DELETE FROM payroll_rules WHERE rule_kind IN ('overtime_weekly', 'holiday_multiplier');

ALTER TABLE payroll_rules DROP CONSTRAINT payroll_rules_rule_kind_check;
ALTER TABLE payroll_rules ADD CONSTRAINT payroll_rules_rule_kind_check
    CHECK (rule_kind IN ('overtime_daily', 'night_diff', 'shift_allowance'));
