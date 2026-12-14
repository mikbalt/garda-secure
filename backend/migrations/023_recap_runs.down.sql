-- rollback: lossy
-- loses: recap_runs (every payroll close seal; the chain entries referencing
--        them would fail chain_first_break). PR 3 overrides also depend on
--        this table. record_chain's payroll_close entries are kept (the
--        kind CHECK is reverted so new ones cannot land, but old rows stay)
--        and will read as "unknown chain record kind" on a verify pass; a
--        production rollback needs a manual DELETE of those rows first.
-- Reverse of 023: restore chain_record_hash and chain_record_site to the
-- 011 shape (no payroll_close), revert the kind CHECK, drop recap_runs.

CREATE OR REPLACE FUNCTION chain_record_hash(p_kind TEXT, p_id UUID) RETURNS BYTEA
    LANGUAGE plpgsql STABLE
    SET TimeZone = 'UTC' SET extra_float_digits = 1 AS $$
DECLARE
    v JSONB;
BEGIN
    IF p_kind = 'attendance' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, shift_id, guard_id, site_id, clock_in_at, clock_out_at, status, late_minutes,
                   early_out_minutes, selfie_object_key, gps_lat, gps_lng, clock_out_gps_lat,
                   clock_out_gps_lng, device_id, override_reason, overridden_by, overridden_at,
                   needs_review, review_note, reviewed_by, reviewed_at, created_at, received_at, flags
            FROM attendance_records WHERE id = p_id) t;
    ELSIF p_kind = 'scan' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, session_id, route_id, checkpoint_id, guard_id, device_id, scanned_at,
                   received_at, method, photo_object_key, gps_lat, gps_lng, flags
            FROM checkpoint_scans WHERE id = p_id) t;
    ELSIF p_kind = 'incident' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, site_id, guard_id, device_id, type, severity, description, photo_object_keys,
                   location, status, occurred_at, received_at, flags, gps_lat, gps_lng,
                   created_at, updated_at
            FROM incidents WHERE id = p_id) t;
    ELSIF p_kind = 'incident_amendment' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, incident_id, changes, reason, amended_by, created_at
            FROM incident_amendments WHERE id = p_id) t;
    ELSE
        RAISE EXCEPTION 'unknown chain record kind %', p_kind;
    END IF;
    IF v IS NULL THEN
        RETURN NULL;
    END IF;
    RETURN sha256(convert_to(p_kind || ':' || v::text, 'UTF8'));
END $$;

CREATE OR REPLACE FUNCTION chain_record_canonical(p_kind TEXT, p_id UUID) RETURNS TEXT
    LANGUAGE plpgsql STABLE
    SET TimeZone = 'UTC' SET extra_float_digits = 1 AS $$
DECLARE
    v JSONB;
BEGIN
    IF p_kind = 'attendance' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, shift_id, guard_id, site_id, clock_in_at, clock_out_at, status, late_minutes,
                   early_out_minutes, selfie_object_key, gps_lat, gps_lng, clock_out_gps_lat,
                   clock_out_gps_lng, device_id, override_reason, overridden_by, overridden_at,
                   needs_review, review_note, reviewed_by, reviewed_at, created_at, received_at, flags
            FROM attendance_records WHERE id = p_id) t;
    ELSIF p_kind = 'scan' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, session_id, route_id, checkpoint_id, guard_id, device_id, scanned_at,
                   received_at, method, photo_object_key, gps_lat, gps_lng, flags
            FROM checkpoint_scans WHERE id = p_id) t;
    ELSIF p_kind = 'incident' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, site_id, guard_id, device_id, type, severity, description, photo_object_keys,
                   location, status, occurred_at, received_at, flags, gps_lat, gps_lng,
                   created_at, updated_at
            FROM incidents WHERE id = p_id) t;
    ELSIF p_kind = 'incident_amendment' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, incident_id, changes, reason, amended_by, created_at
            FROM incident_amendments WHERE id = p_id) t;
    ELSE
        RAISE EXCEPTION 'unknown chain record kind %', p_kind;
    END IF;
    RETURN v::text;
END $$;

CREATE OR REPLACE FUNCTION chain_record_site(p_kind TEXT, p_id UUID) RETURNS UUID
    LANGUAGE sql STABLE AS
$$ SELECT CASE p_kind
    WHEN 'attendance' THEN (SELECT site_id FROM attendance_records WHERE id = p_id)
    WHEN 'scan'       THEN (SELECT r.site_id FROM checkpoint_scans s JOIN routes r ON r.id = s.route_id WHERE s.id = p_id)
    WHEN 'incident'   THEN (SELECT site_id FROM incidents WHERE id = p_id)
    WHEN 'incident_amendment' THEN (SELECT i.site_id FROM incident_amendments a JOIN incidents i ON i.id = a.incident_id WHERE a.id = p_id)
  END $$;

ALTER TABLE record_chain DROP CONSTRAINT record_chain_kind_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_kind_check
    CHECK (kind IN ('attendance', 'scan', 'incident', 'incident_amendment'));

DROP TABLE recap_runs;
