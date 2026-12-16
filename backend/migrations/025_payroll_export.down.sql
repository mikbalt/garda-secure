-- rollback: lossy
-- loses: payroll_export_templates (bundled and per client), client_holidays and
--        public_holidays (both created by 025), and which template a payroll
--        export used. The export_audit rows of kind 'payroll' stay (the table is
--        append-only by trigger; detail still names the template), so the
--        narrowed CHECK is NOT VALID and only refuses new ones.

ALTER TABLE export_audit DROP COLUMN template_id;
ALTER TABLE export_audit DROP CONSTRAINT export_audit_kind_check;
ALTER TABLE export_audit ADD CONSTRAINT export_audit_kind_check
    CHECK (kind IN ('bundle', 'proof_pack', 'scheduled')) NOT VALID;

DROP TABLE client_holidays;
DROP TABLE public_holidays;
DROP TABLE payroll_export_templates;
