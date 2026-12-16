-- rollback: lossy
-- loses: the brand name, colour and logo key of every client company. The logo files stay in the photos bucket under clients/.
ALTER TABLE client_orgs
    DROP COLUMN brand_logo_key,
    DROP COLUMN brand_primary_hex,
    DROP COLUMN brand_name;
