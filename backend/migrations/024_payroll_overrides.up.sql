-- 024 TAQ-33 PR 3: payroll_overrides records every admin correction to a
-- closed recap run (D-135). One row per override; before_lines + after_lines
-- are frozen JSONB copies of the recap lines, so the row explains exactly what
-- an admin changed. The FK to recap_runs is ON DELETE RESTRICT: a run with
-- overrides cannot be deleted, so the audit trail is never silently lost.
-- The re-seal of an override is chained with origin 'override', which the
-- CHECK of 011 did not allow.
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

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

ALTER TABLE record_chain DROP CONSTRAINT record_chain_origin_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_origin_check
    CHECK (origin IN ('live', 'backfill', 'override'));
