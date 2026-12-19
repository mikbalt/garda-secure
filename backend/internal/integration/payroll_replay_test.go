//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/securepatrol/backend/internal/db"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/payroll"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/verdict"
)

// TestPayrollReplayReproducesTotalsHash reruns a past month after inserting a
// future-only rule edit and asserts the rule-set hash and totals hash replay
// byte for byte (D-134 gate item: "rerun an old month with a changed rule set
// and assert the old totals_hash replays byte for byte when the recap_runs
// row's rule_set_hash is reloaded").
//
// The intended file name in the task spec was
// backend/internal/payroll/replay_integration_test.go, moved here so CI's
// existing `go test -tags integration ./internal/integration/` step runs it
// (payroll package has no TestMain to start the embedded Postgres).
func TestPayrollReplayReproducesTotalsHash(t *testing.T) {
	ctx := context.Background()
	pool, err := db.New(ctx, dsn, db.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// t.Cleanup is LIFO: register pool.Close first so it runs LAST, after the
	// payroll_rules delete. payroll_rules FKs back to client_orgs without
	// CASCADE (migration 022), so a later clientsEnv wipe would block the
	// DELETE FROM client_orgs without this cleanup. record_chain and
	// record_chain_heads are append-only (triggers) and stay on the test
	// site; the next test uses a fresh site UUID.
	t.Cleanup(pool.Close)

	clientID, siteID, _ := seedPayrollReplay(t, pool)
	site := &model.Site{ID: siteID, ClientOrgID: &clientID, KeycloakRealm: strPtr("replay")}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM payroll_rules WHERE client_id = $1`, clientID); err != nil {
			t.Error(err)
		}
	})

	// Rule v1: overtime_daily 8h/1.5x, valid from Jan.
	if _, err := pool.Exec(ctx, `INSERT INTO payroll_rules (id, client_id, rule_kind, params, valid_from, created_by)
		VALUES ($1, $2, 'overtime_daily', '{"threshold_hours":8,"multiplier":1.5}'::jsonb, '2026-01-01', 'test')`,
		uuid.NewString(), clientID); err != nil {
		t.Fatal(err)
	}

	first, err := payroll.CloseRun(ctx, pool, site, "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if first.RunID == "" || first.TotalsHash == "" || first.RuleSetHash == "" {
		t.Fatalf("first close missing hashes: %+v", first)
	}

	// Future-only edit: a rule that only applies from March. Reloading Feb's
	// snapshot must drop this row, so hash and totals stay identical.
	if _, err := pool.Exec(ctx, `INSERT INTO payroll_rules (id, client_id, rule_kind, params, valid_from, created_by)
		VALUES ($1, $2, 'shift_allowance', '{"amount_rupiah":99999,"applies_to":"every_shift"}'::jsonb, '2026-03-01', 'test')`,
		uuid.NewString(), clientID); err != nil {
		t.Fatal(err)
	}

	second, err := payroll.CloseRun(ctx, pool, site, "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if second.RuleSetHash != first.RuleSetHash {
		t.Fatalf("rule_set_hash drifted under future-only edit: %s vs %s", first.RuleSetHash, second.RuleSetHash)
	}
	if second.TotalsHash != first.TotalsHash {
		t.Fatalf("totals_hash drifted under future-only edit: %s vs %s", first.TotalsHash, second.TotalsHash)
	}
	if second.RunID != first.RunID {
		t.Fatalf("replay created a new recap_runs row (idempotency broken): %s vs %s", first.RunID, second.RunID)
	}

	// Reloading rules fresh from the DB and rebuilding the snapshot reproduces
	// the stored rule_set_hash — the replay invariant.
	rules, err := repository.ListPayrollRulesForClient(ctx, pool, clientID)
	if err != nil {
		t.Fatal(err)
	}
	periodStart := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	rs := payroll.NewRuleSet(rules, clientID, siteID, periodStart)
	if rs.Hash() != first.RuleSetHash {
		t.Fatalf("fresh reload hash: %s, stored: %s", rs.Hash(), first.RuleSetHash)
	}

	// Chain entry is present for the payroll_close.
	var chained int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM record_chain
		WHERE site_id = $1 AND kind = 'payroll_close' AND record_id = $2`, siteID, first.RunID).Scan(&chained); err != nil {
		t.Fatal(err)
	}
	if chained != 1 {
		t.Fatalf("record_chain payroll_close rows = %d, want 1", chained)
	}

	// And the chain is intact under FirstChainBreak.
	b := repository.FirstChainBreak(ctx, pool, siteID)
	if b.Err != nil {
		t.Fatal(b.Err)
	}
	if b.Outcome() != verdict.Valid {
		t.Fatalf("chain broke after payroll_close seal: seq %d (%s)", b.Seq, b.Detail)
	}
}

func seedPayrollReplay(t *testing.T, pool *pgxpool.Pool) (clientID, siteID, guardID string) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	clientID = uuid.NewString()
	must(mustExec(ctx, pool, `INSERT INTO client_orgs (id, name) VALUES ($1, $2)`, clientID, "Replay-"+uuid.NewString()[:8]))
	must(pool.QueryRow(ctx, `INSERT INTO sites (name, keycloak_realm, client_org_id)
		VALUES ($1, 'replay', $2) RETURNING id`, "replay-"+uuid.NewString()[:8], clientID).Scan(&siteID))
	must(pool.QueryRow(ctx, `INSERT INTO guards (name, role, site_id) VALUES ('G', 'guard', $1) RETURNING id`, siteID).Scan(&guardID))
	feb2 := time.Date(2026, 2, 2, 8, 0, 0, 0, time.UTC)
	for i, hours := range []int{8, 9} {
		start := feb2.AddDate(0, 0, i)
		end := start.Add(time.Duration(hours) * time.Hour)
		must(mustExec(ctx, pool, `INSERT INTO shifts (guard_id, site_id, start_time, end_time)
			VALUES ($1, $2, $3, $4)`, guardID, siteID, start, end))
	}
	return clientID, siteID, guardID
}

func mustExec(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) error {
	_, err := pool.Exec(ctx, sql, args...)
	return err
}

func strPtr(s string) *string { return &s }
