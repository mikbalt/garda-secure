-- rollback: lossy
-- loses: payroll_overrides (every admin correction, with its before/after
--        lines and reason). The overridden recap_runs rows keep their updated
--        totals_hash, so the next close recomputes and seals a new run.
-- record_chain is append-only and hash-linked: deleting its origin 'override'
-- entries is blocked by a trigger and would break every later link. They stay,
-- and the narrowed CHECK is NOT VALID, so it only refuses new ones.

ALTER TABLE record_chain DROP CONSTRAINT record_chain_origin_check;
ALTER TABLE record_chain ADD CONSTRAINT record_chain_origin_check
    CHECK (origin IN ('live', 'backfill')) NOT VALID;

DROP TABLE payroll_overrides;
