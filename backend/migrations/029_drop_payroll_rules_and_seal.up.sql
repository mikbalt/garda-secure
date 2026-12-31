-- 029 D-190 (owner decision, item 286): payroll stops at hours. The payroll
-- rules engine and the monthly payroll seal are removed, so their tables go:
-- payroll_rules (022, 028), payroll_overrides (024) and the holiday calendars
-- public_holidays and client_holidays (025), which only the rules engine read.
--
-- Kept on purpose:
--   recap_runs (023) and the payroll_close branches of chain_record_hash,
--   chain_record_canonical and chain_record_site: past seals are entries of
--   the append-only record_chain, and verifying them reads recap_runs.
--   payroll_export_templates and export_audit.template_id (025): the history
--   of past payroll exports.
-- New payroll_close entries are refused; the CHECK is NOT VALID so the old
-- entries stay (record_chain rows are never updated, a trigger blocks it).
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

DROP TABLE payroll_overrides;
DROP TABLE payroll_rules;
DROP TABLE client_holidays;
DROP TABLE public_holidays;

ALTER TABLE record_chain DROP CONSTRAINT record_chain_kind_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_kind_check
    CHECK (kind IN ('attendance', 'scan', 'incident', 'incident_amendment')) NOT VALID;
