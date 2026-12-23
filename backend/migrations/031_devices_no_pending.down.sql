-- rollback: clean
-- notes: tablets the up revoked from pending stay revoked.

ALTER TABLE devices DROP CONSTRAINT devices_status_check;
ALTER TABLE devices ADD CONSTRAINT devices_status_check CHECK (status IN ('pending', 'active', 'revoked'));
ALTER TABLE devices ALTER COLUMN status SET DEFAULT 'pending';
