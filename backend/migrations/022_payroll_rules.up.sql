-- 022 TAQ-33 PR 1: payroll rule rows, scoped to client, site or guard group.
-- Per-kind JSONB CHECK so illegal param shapes never land (D-133). System
-- defaults live in Go (no seed row); a "no rules" install still computes a
-- recap. ASCII only.

CREATE TABLE payroll_rules (
    id              UUID        PRIMARY KEY,
    client_id       UUID        NOT NULL REFERENCES client_orgs(id),
    site_id         UUID                 REFERENCES sites(id),
    -- guard_groups is a later PR; keep the column so PR 2+ can store at this
    -- scope without a follow-up migration. No FK yet.
    guard_group_id  UUID,
    rule_kind       TEXT        NOT NULL CHECK (rule_kind IN (
        'overtime_daily', 'overtime_weekly', 'night_diff',
        'holiday_multiplier', 'shift_allowance')),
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

-- One active rule per scope per kind. NULLs in scope columns are distinct in
-- unique indexes, so three partial indexes cover the four levels of scope:
-- client-only (both NULL), site-only, guard-group only; combining site and
-- group is possible but PR 1 UI never offers it.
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
