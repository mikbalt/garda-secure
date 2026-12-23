-- D-195: a tablet is active from its pairing; registration and the pending
-- status go. A tablet still waiting for approval can never be approved now:
-- it is revoked and pairs again by QR.
UPDATE devices SET status = 'revoked', push_token = NULL, updated_at = now() WHERE status = 'pending';

ALTER TABLE devices DROP CONSTRAINT devices_status_check;
ALTER TABLE devices ADD CONSTRAINT devices_status_check CHECK (status IN ('active', 'revoked'));
ALTER TABLE devices ALTER COLUMN status SET DEFAULT 'active';
