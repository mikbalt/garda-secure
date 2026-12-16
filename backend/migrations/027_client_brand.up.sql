-- 027 TAQ-26: a client company's brand. All NULL = GARDA's own look. ASCII only.
ALTER TABLE client_orgs
    ADD COLUMN brand_name        TEXT CHECK (char_length(brand_name) BETWEEN 1 AND 80),
    ADD COLUMN brand_primary_hex TEXT CHECK (brand_primary_hex ~ '^#[0-9a-fA-F]{6}$'),
    ADD COLUMN brand_logo_key    TEXT;
