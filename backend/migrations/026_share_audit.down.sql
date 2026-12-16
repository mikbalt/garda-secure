-- rollback: clean
-- The export_audit rows of kind 'share_whatsapp' stay (the table is append-only
-- by trigger), so the narrowed CHECK is NOT VALID and only refuses new ones.

ALTER TABLE export_audit DROP CONSTRAINT export_audit_kind_check;
ALTER TABLE export_audit ADD CONSTRAINT export_audit_kind_check
    CHECK (kind IN ('bundle', 'proof_pack', 'scheduled', 'payroll')) NOT VALID;
