-- 026 TAQ-65: a report handed to WhatsApp from the web is recorded in
-- export_audit (migration 015), which gains the kind 'share_whatsapp' (D-138).
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

ALTER TABLE export_audit DROP CONSTRAINT export_audit_kind_check;
ALTER TABLE export_audit ADD CONSTRAINT export_audit_kind_check
    CHECK (kind IN ('bundle', 'proof_pack', 'scheduled', 'payroll', 'share_whatsapp'));
