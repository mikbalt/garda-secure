-- 025 TAQ-33 PR 4: payroll export templates and the holiday calendar (D-136).
-- A template says which columns a payroll vendor's file has, in order. Bundled
-- templates (client_id NULL) are offered to every client. The export itself is
-- recorded in export_audit (migration 015), which gains the kind 'payroll' and
-- the template that was used.
-- ASCII only (embedded Postgres under Windows may not be UTF-8).

CREATE TABLE payroll_export_templates (
    id              UUID        PRIMARY KEY,
    client_id       UUID                 REFERENCES client_orgs(id),
    name            TEXT        NOT NULL,
    format          TEXT        NOT NULL CHECK (format IN ('csv', 'xlsx')),
    -- [{"our_field": ..., "their_column": ...}]: an array, its order is the column order.
    column_mapping  JSONB       NOT NULL CHECK (jsonb_typeof(column_mapping) = 'array'),
    is_bundled      BOOLEAN     NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- A row without a client is visible to every client, so only a bundled one may be.
    CHECK (is_bundled = (client_id IS NULL))
);
CREATE UNIQUE INDEX uq_payroll_export_templates_name
    ON payroll_export_templates (client_id, name) WHERE client_id IS NOT NULL;

-- Defaults until a real sample file of each vendor confirms the columns.
INSERT INTO payroll_export_templates (id, name, format, is_bundled, column_mapping) VALUES
('0a25c5f0-0000-4000-8000-000000000001', 'Gadjian ringkasan bulanan', 'csv', true, '[
    {"our_field": "employee_id",      "their_column": "NIK"},
    {"our_field": "guard_name",       "their_column": "Nama Karyawan"},
    {"our_field": "base_hours",       "their_column": "Jam Kerja"},
    {"our_field": "overtime_hours",   "their_column": "Lembur (jam)"},
    {"our_field": "allowance_rupiah", "their_column": "Tunjangan (Rp)"},
    {"our_field": "gross_rupiah",     "their_column": "Total Kotor (Rp)"}]'),
('0a25c5f0-0000-4000-8000-000000000002', 'Talenta monthly payroll', 'xlsx', true, '[
    {"our_field": "employee_id",      "their_column": "Employee ID"},
    {"our_field": "guard_name",       "their_column": "Name"},
    {"our_field": "base_hours",       "their_column": "Base Hours"},
    {"our_field": "overtime_hours",   "their_column": "Overtime Hours"},
    {"our_field": "night_hours",      "their_column": "Night Hours"},
    {"our_field": "holiday_hours",    "their_column": "Holiday Hours"},
    {"our_field": "allowance_rupiah", "their_column": "Allowance"},
    {"our_field": "gross_rupiah",     "their_column": "Gross Pay"}]');

ALTER TABLE export_audit DROP CONSTRAINT export_audit_kind_check;
ALTER TABLE export_audit ADD CONSTRAINT export_audit_kind_check
    CHECK (kind IN ('bundle', 'proof_pack', 'scheduled', 'payroll'));
ALTER TABLE export_audit ADD COLUMN template_id UUID
    REFERENCES payroll_export_templates(id) ON DELETE RESTRICT;

-- National holidays, and per client the days it adds (a name) or does not
-- observe (an empty name). The client's row wins over the national one.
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

-- The national holidays (libur nasional) of the joint decree of three ministers.
-- Collective leave (cuti bersama) is not a public holiday and is left out.
INSERT INTO public_holidays (date, name, source)
SELECT d::date, n, 'SKB 3 Menteri 1497/2025, 2/2025, 5/2025' FROM (VALUES
    ('2026-01-01', 'Tahun Baru 2026 Masehi'),
    ('2026-01-16', 'Isra Mikraj Nabi Muhammad'),
    ('2026-02-17', 'Tahun Baru Imlek 2577 Kongzili'),
    ('2026-03-19', 'Hari Suci Nyepi (Tahun Baru Saka 1948)'),
    ('2026-03-21', 'Idulfitri 1447 Hijriah'),
    ('2026-03-22', 'Idulfitri 1447 Hijriah'),
    ('2026-04-03', 'Wafat Yesus Kristus'),
    ('2026-04-05', 'Kebangkitan Yesus Kristus (Paskah)'),
    ('2026-05-01', 'Hari Buruh Internasional'),
    ('2026-05-14', 'Kenaikan Yesus Kristus'),
    ('2026-05-27', 'Iduladha 1447 Hijriah'),
    ('2026-05-31', 'Hari Raya Waisak 2570 BE'),
    ('2026-06-01', 'Hari Lahir Pancasila'),
    ('2026-06-16', 'Tahun Baru Islam 1448 Hijriah'),
    ('2026-08-17', 'Proklamasi Kemerdekaan'),
    ('2026-08-25', 'Maulid Nabi Muhammad'),
    ('2026-12-25', 'Kelahiran Yesus Kristus')) v(d, n);
INSERT INTO public_holidays (date, name, source)
SELECT d::date, n, 'SKB 3 Menteri 1205/2026, 3/2026, 2/2026' FROM (VALUES
    ('2027-01-01', 'Tahun Baru 2027 Masehi'),
    ('2027-01-05', 'Isra Mikraj Nabi Muhammad 1448 Hijriah'),
    ('2027-02-06', 'Tahun Baru Imlek 2578 Kongzili'),
    ('2027-03-08', 'Hari Suci Nyepi (Tahun Baru Saka 1949)'),
    ('2027-03-10', 'Idulfitri 1448 Hijriah'),
    ('2027-03-11', 'Idulfitri 1448 Hijriah'),
    ('2027-03-26', 'Wafat Yesus Kristus'),
    ('2027-03-28', 'Kebangkitan Yesus Kristus (Paskah)'),
    ('2027-05-01', 'Hari Buruh Internasional'),
    ('2027-05-06', 'Kenaikan Yesus Kristus'),
    ('2027-05-17', 'Iduladha 1448 Hijriah'),
    ('2027-05-20', 'Hari Raya Waisak 2571 BE'),
    ('2027-06-01', 'Hari Lahir Pancasila'),
    ('2027-06-06', 'Tahun Baru Islam 1449 Hijriah'),
    ('2027-08-15', 'Maulid Nabi Muhammad'),
    ('2027-08-17', 'Proklamasi Kemerdekaan'),
    ('2027-12-25', 'Kelahiran Yesus Kristus'),
    ('2027-12-26', 'Isra Mikraj Nabi Muhammad 1449 Hijriah')) v(d, n);
