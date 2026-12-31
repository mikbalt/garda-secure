-- rollback: lossy
-- loses: every guard QR and every paired guard phone (the phones must pair again).

ALTER TABLE pair_tokens DROP CONSTRAINT pair_tokens_guard_phone_fk;
DROP TABLE guard_phones;
DELETE FROM pair_tokens WHERE scope = 'guard';
ALTER TABLE pair_tokens DROP CONSTRAINT pair_tokens_device_site;
ALTER TABLE pair_tokens DROP COLUMN guard_phone_id, DROP COLUMN guard_id;
ALTER TABLE pair_tokens DROP CONSTRAINT pair_tokens_scope_check;
ALTER TABLE pair_tokens ADD CONSTRAINT pair_tokens_scope_check CHECK (scope IN ('site'));
