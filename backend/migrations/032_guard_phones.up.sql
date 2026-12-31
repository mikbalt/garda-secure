-- 032 TAQ-158 (D-194, D-196, D-200): a guard QR pairs the guard's own phone.
-- pair_tokens gets the guard scope and its columns; guard_phones holds one
-- session per paired phone (sha256 of the cookie secret only). At most one
-- active phone per guard: pairing a new one revokes the old one.
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

ALTER TABLE pair_tokens DROP CONSTRAINT pair_tokens_scope_check;
ALTER TABLE pair_tokens ADD CONSTRAINT pair_tokens_scope_check CHECK (scope IN ('site', 'guard'));
ALTER TABLE pair_tokens
    ADD COLUMN guard_id       UUID REFERENCES guards(id) ON DELETE CASCADE,
    ADD COLUMN guard_phone_id UUID, -- set on the first collection; FK below
    ADD CONSTRAINT pair_tokens_guard_scope CHECK ((scope = 'guard') = (guard_id IS NOT NULL)),
    ADD CONSTRAINT pair_tokens_phone_approved CHECK (guard_phone_id IS NULL OR approved_at IS NOT NULL),
    ADD CONSTRAINT pair_tokens_device_site CHECK (scope = 'site' OR device_id IS NULL),
    ADD CONSTRAINT pair_tokens_phone_guard CHECK (scope = 'guard' OR guard_phone_id IS NULL);

CREATE TABLE guard_phones (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    keycloak_realm TEXT        NOT NULL,
    guard_id       UUID        NOT NULL REFERENCES guards(id) ON DELETE CASCADE,
    site_id        UUID        NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    secret_hash    BYTEA       NOT NULL UNIQUE,
    label          TEXT        NOT NULL,            -- "Chrome, Android 14"
    paired_via     UUID        NOT NULL REFERENCES pair_tokens(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at   TIMESTAMPTZ,
    expires_at     TIMESTAMPTZ NOT NULL,            -- 30 days idle
    revoked_at     TIMESTAMPTZ,
    revoked_reason TEXT CHECK (revoked_reason IN ('supervisor', 'replaced', 'guard_deactivated')),
    CHECK ((revoked_at IS NULL) = (revoked_reason IS NULL))
);
CREATE UNIQUE INDEX guard_phones_one_active ON guard_phones (guard_id) WHERE revoked_at IS NULL;
ALTER TABLE pair_tokens ADD CONSTRAINT pair_tokens_guard_phone_fk FOREIGN KEY (guard_phone_id) REFERENCES guard_phones(id);
