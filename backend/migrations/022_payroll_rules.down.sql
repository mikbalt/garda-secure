-- rollback: lossy
-- loses: payroll_rules (every overtime, night-diff, holiday, allowance rule an
--        admin entered); system defaults live in Go, so the recap still runs
DROP TABLE IF EXISTS payroll_rules;
