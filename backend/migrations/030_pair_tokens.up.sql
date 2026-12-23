-- 030 TAQ-157 (D-194, D-195, D-199): one pair token per QR. The server keeps
-- sha256(code) only. Scope 'site' pairs a tablet; the guard phone of D-196
-- widens the scope CHECK and adds its columns in its own migration.
-- The time-based states (expired, approval expired) are derived, not stored.
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

CREATE TABLE pair_tokens (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    code_hash       BYTEA       NOT NULL UNIQUE,
    keycloak_realm  TEXT        NOT NULL,
    scope           TEXT        NOT NULL CHECK (scope IN ('site')),
    site_id         UUID        NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    created_by      TEXT        NOT NULL,           -- realm/subject: the only one who may approve or deny
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL,           -- scan window, created_at + 10 min
    cancelled_at    TIMESTAMPTZ,
    scanned_at      TIMESTAMPTZ,
    install_id_hash BYTEA,
    device_label    TEXT        CHECK (char_length(device_label) BETWEEN 1 AND 60),
    approved_at     TIMESTAMPTZ,
    denied_at       TIMESTAMPTZ,
    device_id       UUID        REFERENCES devices(id), -- set on the first collection
    CHECK ((scanned_at IS NULL) = (install_id_hash IS NULL)),
    CHECK ((scanned_at IS NULL) = (device_label IS NULL)),
    CHECK (scanned_at IS NULL OR cancelled_at IS NULL),
    CHECK (approved_at IS NULL OR denied_at IS NULL),
    CHECK ((approved_at IS NULL AND denied_at IS NULL) OR scanned_at IS NOT NULL),
    CHECK (device_id IS NULL OR approved_at IS NOT NULL)
);

-- The daily job deletes tokens older than 7 days.
CREATE INDEX pair_tokens_created_at ON pair_tokens (created_at);
