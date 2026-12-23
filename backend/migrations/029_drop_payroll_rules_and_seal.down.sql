-- rollback: clean
-- notes: the tables come back empty. The rules, overrides, client holidays and
--        the seeded national holidays the up dropped are not restored.

ALTER TABLE record_chain DROP CONSTRAINT record_chain_kind_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_kind_check
    CHECK (kind IN ('attendance', 'scan', 'incident', 'incident_amendment', 'payroll_close'));

CREATE TABLE public_holidays (
    date    DATE PRIMARY KEY,
    name    TEXT NOT NULL,
    source  TEXT NOT NULL
);
CREATE TABLE client_holidays (
    client_id  UUID NOT NULL REFERENCES client_orgs(id) ON DELETE CASCADE,
    date       DATE NOT NULL,
    name       TEXT NOT NULL,
    PRIMARY KEY (client_id, date)
);

-- As left by 022 and 028.
CREATE TABLE payroll_rules (
    id              UUID        PRIMARY KEY,
    client_id       UUID        NOT NULL REFERENCES client_orgs(id),
    site_id         UUID                 REFERENCES sites(id),
    guard_group_id  UUID,
    rule_kind       TEXT        NOT NULL CHECK (rule_kind IN (
        'overtime_daily', 'night_diff', 'shift_allowance')),
    params          JSONB       NOT NULL CHECK (
        CASE rule_kind
            WHEN 'overtime_daily'     THEN jsonb_typeof(params->'threshold_hours') = 'number'
                                      AND jsonb_typeof(params->'multiplier') = 'number'
            WHEN 'overtime_weekly'    THEN jsonb_typeof(params->'threshold_hours') = 'number'
                                      AND jsonb_typeof(params->'multiplier') = 'number'
            WHEN 'night_diff'         THEN jsonb_typeof(params->'window_start') = 'string'
                                      AND jsonb_typeof(params->'window_end') = 'string'
                                      AND jsonb_typeof(params->'multiplier') = 'number'
            WHEN 'holiday_multiplier' THEN jsonb_typeof(params->'multiplier') = 'number'
                                      AND params->>'scope' IN ('public', 'client')
            WHEN 'shift_allowance'    THEN jsonb_typeof(params->'amount_rupiah') = 'number'
                                      AND params->>'applies_to' IN ('every_shift', 'night', 'holiday')
        END),
    valid_from      DATE        NOT NULL,
    valid_to        DATE                 CHECK (valid_to IS NULL OR valid_to >= valid_from),
    created_by      TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_payroll_rules_client_active
    ON payroll_rules (client_id, rule_kind)
    WHERE valid_to IS NULL AND site_id IS NULL AND guard_group_id IS NULL;
CREATE UNIQUE INDEX uq_payroll_rules_site_active
    ON payroll_rules (client_id, site_id, rule_kind)
    WHERE valid_to IS NULL AND site_id IS NOT NULL AND guard_group_id IS NULL;
CREATE UNIQUE INDEX uq_payroll_rules_group_active
    ON payroll_rules (client_id, guard_group_id, rule_kind)
    WHERE valid_to IS NULL AND guard_group_id IS NOT NULL;
CREATE INDEX idx_payroll_rules_client ON payroll_rules (client_id);
CREATE INDEX idx_payroll_rules_site ON payroll_rules (site_id) WHERE site_id IS NOT NULL;

CREATE TABLE payroll_overrides (
    id              UUID        PRIMARY KEY,
    recap_run_id    UUID        NOT NULL REFERENCES recap_runs(id) ON DELETE RESTRICT,
    actor           TEXT        NOT NULL,
    reason          TEXT        NOT NULL,
    before_lines    JSONB       NOT NULL,
    after_lines     JSONB       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_payroll_overrides_run ON payroll_overrides (recap_run_id, created_at DESC);
