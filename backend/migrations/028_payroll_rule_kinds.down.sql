-- rollback: clean
-- notes: the overtime_weekly and holiday_multiplier rows the up deleted are not
--        restored; the kind CHECK of migration 022 accepts those kinds again.

ALTER TABLE payroll_rules DROP CONSTRAINT payroll_rules_rule_kind_check;
ALTER TABLE payroll_rules ADD CONSTRAINT payroll_rules_rule_kind_check CHECK (rule_kind IN (
    'overtime_daily', 'overtime_weekly', 'night_diff',
    'holiday_multiplier', 'shift_allowance'));
