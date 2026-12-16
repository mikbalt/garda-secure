-- 023 TAQ-33 PR 2: recap_runs binds a payroll close to its rule-set snapshot
-- and its totals. One row per (site, period_month) per close (D-134). Adds a
-- new record_chain kind 'payroll_close' so chain_append('payroll_close',
-- recap_runs.id) seals a close to the per-site hash chain; chain_record_site
-- and chain_record_hash are replaced to recognise the new kind. ASCII only.

CREATE TABLE recap_runs (
    id              UUID        PRIMARY KEY,
    client_id       UUID        NOT NULL REFERENCES client_orgs(id) ON DELETE CASCADE,
    site_id         UUID        NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    period_month    DATE        NOT NULL,
    rule_set_hash   TEXT        NOT NULL,
    totals_hash     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at       TIMESTAMPTZ
);
CREATE INDEX idx_recap_runs_site_period ON recap_runs (site_id, period_month, created_at DESC);
CREATE INDEX idx_recap_runs_client_period ON recap_runs (client_id, period_month);

ALTER TABLE record_chain DROP CONSTRAINT record_chain_kind_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_kind_check
    CHECK (kind IN ('attendance', 'scan', 'incident', 'incident_amendment', 'payroll_close'));

-- Extend chain_record_site so chain_append can map a payroll_close record_id
-- (= recap_runs.id) to its site. Recap_runs always carries site_id.
CREATE OR REPLACE FUNCTION chain_record_site(p_kind TEXT, p_id UUID) RETURNS UUID
    LANGUAGE sql STABLE AS
$$ SELECT CASE p_kind
    WHEN 'attendance' THEN (SELECT site_id FROM attendance_records WHERE id = p_id)
    WHEN 'scan'       THEN (SELECT r.site_id FROM checkpoint_scans s JOIN routes r ON r.id = s.route_id WHERE s.id = p_id)
    WHEN 'incident'   THEN (SELECT site_id FROM incidents WHERE id = p_id)
    WHEN 'incident_amendment' THEN (SELECT i.site_id FROM incident_amendments a JOIN incidents i ON i.id = a.incident_id WHERE a.id = p_id)
    WHEN 'payroll_close' THEN (SELECT site_id FROM recap_runs WHERE id = p_id)
  END $$;

-- Extend chain_record_canonical (TAQ-18, migration 014) so the verification
-- export + proof pack readers do not blow up when they walk past a
-- payroll_close row. Mirrors the payroll_close branch added to
-- chain_record_hash below.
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
    ELSIF p_kind = 'payroll_close' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, client_id, site_id, period_month, rule_set_hash, totals_hash
            FROM recap_runs WHERE id = p_id) t;
    ELSE
        RAISE EXCEPTION 'unknown chain record kind %', p_kind;
    END IF;
    RETURN v::text;
END $$;

-- Extend chain_record_hash so payroll_close hashes the recap_runs row's
-- immutable sealing fields (D-134). The seal covers recap_run_id, rule_set_hash
-- and totals_hash; later overrides (PR 3) extend the hash body.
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
    ELSIF p_kind = 'payroll_close' THEN
        SELECT to_jsonb(t) INTO v FROM (
            SELECT id, client_id, site_id, period_month, rule_set_hash, totals_hash
            FROM recap_runs WHERE id = p_id) t;
    ELSE
        RAISE EXCEPTION 'unknown chain record kind %', p_kind;
    END IF;
    IF v IS NULL THEN
        RETURN NULL;
    END IF;
    RETURN sha256(convert_to(p_kind || ':' || v::text, 'UTF8'));
END $$;
