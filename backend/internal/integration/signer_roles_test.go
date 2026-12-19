//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRolesAfterHardening(t *testing.T) {
	ctx := context.Background()
	owner := chainPool(t)
	rt := rolePool(t, "sp_runtime")
	sg := rolePool(t, "sp_signer")
	s, _ := seedChain(t, owner, "sig roles")
	_ = s

	mustFail := func(p *pgxpool.Pool, who, sql string) {
		t.Helper()
		if _, err := p.Exec(ctx, sql); err == nil {
			t.Errorf("%s: %q succeeded, want permission denied", who, sql)
		}
	}
	// The runtime role keeps what the app needs: normal writes still chain (chain_append is
	// executable on purpose, D-071) ...
	site := chainSeed(t, owner, "sig roles rt")
	site.scan(t, rt)
	if n := chainLen(t, owner, site.site); n != 1 {
		t.Fatalf("a write through the runtime role chained %d entries, want 1", n)
	}
	wantValid(t, rt, site.site)
	// ... but it cannot reach the chain tables, the hash helper or the triggers directly.
	for _, q := range []string{
		`SELECT chain_entry_hash(gen_random_uuid(), 1, 'scan', gen_random_uuid(), '\x00', '\x00', 1::smallint, 'live', now())`,
		`INSERT INTO record_chain (site_id, seq, kind, record_id, record_hash, prev_hash, entry_hash) VALUES (gen_random_uuid(), 1, 'scan', gen_random_uuid(), '\x00', '\x00', '\x00')`,
		`UPDATE record_chain_heads SET last_seq = last_seq + 1`,
		`DELETE FROM record_chain`,
		`ALTER TABLE record_chain DISABLE TRIGGER USER`,
		`ALTER TABLE incidents DISABLE TRIGGER USER`,
		`INSERT INTO signed_heads (site_id, seq, entry_hash, signed_at, reason, key_id, signature) VALUES (gen_random_uuid(), 1, '\x00', now(), 'hourly', 'x', '\x00')`,
		`INSERT INTO keyring (key_id, epoch, kind, public_key, new_key_sig) VALUES ('x', 1, 'genesis', '\x00', '\x00')`,
	} {
		mustFail(rt, "runtime", q)
	}
	// The signer reads chain tables and writes only its own tables.
	if _, err := sg.Exec(ctx, `SELECT count(*) FROM record_chain`); err != nil {
		t.Errorf("signer cannot read the chain: %v", err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM attendance_records`, `SELECT count(*) FROM incidents`, `UPDATE sites SET name = name`,
		`SELECT chain_append('scan', gen_random_uuid())`,
		`DELETE FROM record_chain`, `UPDATE record_chain_heads SET last_seq = 0`,
		`UPDATE signed_heads SET reason = 'x'`, `DELETE FROM signed_heads`, `DELETE FROM keyring`,
	} {
		mustFail(sg, "signer", q)
	}
	// The app can read signed heads (to verify them) but not write them.
	if _, err := rt.Exec(ctx, `SELECT count(*) FROM signed_heads`); err != nil {
		t.Errorf("runtime cannot read signed_heads: %v", err)
	}
	// Tables added by later migrations are reachable by the runtime role without extra grants.
	if _, err := owner.Exec(ctx, `CREATE TABLE zz_default_priv_probe (id int)`); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Exec(ctx, `INSERT INTO zz_default_priv_probe VALUES (1)`); err != nil {
		t.Errorf("default privileges missing for the runtime role: %v", err)
	}
	_, _ = owner.Exec(ctx, `DROP TABLE zz_default_priv_probe`)
}

// The append-only tables (flag_reviews, export_audit) are guarded by a trigger, and
// since the owner/runtime split also by privileges: the runtime role can add and read
// rows but holds no UPDATE, DELETE or TRUNCATE on them (TAQ-57). The trigger stays as
// the second lock for the owner role.
func TestRuntimeRoleCannotChangeAppendOnlyTables(t *testing.T) {
	ctx := context.Background()
	owner := chainPool(t)
	rt := rolePool(t, "sp_runtime")
	site, _ := seedChain(t, owner, "sig append only")

	// What the app does keeps working: insert (first review wins) and read.
	if _, err := rt.Exec(ctx, `INSERT INTO flag_reviews (kind, record_id, flag, site_id, reviewed_by) VALUES ('scan', gen_random_uuid(), 'x', $1, 'sup')
		ON CONFLICT (kind, record_id, flag) DO NOTHING`, site.site); err != nil {
		t.Fatalf("runtime cannot insert flag_reviews: %v", err)
	}
	if _, err := rt.Exec(ctx, `INSERT INTO export_audit (realm, site_id, actor, kind, range_from, range_to, result)
		VALUES ('r', $1, 'sup', 'bundle', now(), now(), 'ok')`, site.site); err != nil {
		t.Fatalf("runtime cannot insert export_audit: %v", err)
	}
	for _, tbl := range []string{"flag_reviews", "export_audit"} {
		if _, err := rt.Exec(ctx, `SELECT count(*) FROM `+tbl); err != nil {
			t.Errorf("runtime cannot read %s: %v", tbl, err)
		}
		for _, q := range []string{`UPDATE ` + tbl + ` SET id = id`, `DELETE FROM ` + tbl, `TRUNCATE ` + tbl} {
			_, err := rt.Exec(ctx, q)
			if err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Errorf("runtime %q: err = %v, want permission denied from the privilege (not only the trigger)", q, err)
			}
		}
		// The owner is bound by the trigger alone (flag_reviews: updates only; its rows go with their site).
		if _, err := owner.Exec(ctx, `UPDATE `+tbl+` SET id = id`); err == nil {
			t.Errorf("owner updated %s: the trigger is gone", tbl)
		}
	}
	// chain_append keeps working for the runtime role (the chain tables are not touched directly).
	chainSeed(t, owner, "sig append only chain").scan(t, rt)
}
