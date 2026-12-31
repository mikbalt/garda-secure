//go:build integration

package integration

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// buildVerifier builds cmd/garda-verify into dir and returns the binary's path.
// Windows only runs a file by path when it carries an executable extension.
func buildVerifier(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "garda-verify")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/garda-verify").CombinedOutput(); err != nil {
		t.Fatalf("build garda-verify: %v\n%s", err, out)
	}
	return bin
}

// withTriggerDisabled lifts the user triggers of tables for fn, standing in for an
// attacker with database owner rights. They come back when fn returns, and through
// t.Cleanup when fn never returns (t.Fatal), so no test leaves a guard off.
func withTriggerDisabled(t testing.TB, pool *pgxpool.Pool, tables []string, fn func()) {
	t.Helper()
	ctx := context.Background()
	var restores []func()
	for _, table := range tables {
		if _, err := pool.Exec(ctx, `ALTER TABLE `+table+` DISABLE TRIGGER USER`); err != nil {
			t.Fatalf("disable triggers on %s: %v", table, err)
		}
		done := false
		restore := func() {
			if done {
				return
			}
			done = true
			if _, err := pool.Exec(ctx, `ALTER TABLE `+table+` ENABLE TRIGGER USER`); err != nil {
				t.Fatalf("enable triggers on %s: %v", table, err)
			}
		}
		t.Cleanup(restore)
		restores = append(restores, restore)
	}
	fn()
	for _, restore := range restores {
		restore()
	}
}

func triggersEnabled(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var off int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_trigger
		WHERE tgrelid = $1::regclass AND NOT tgisinternal AND tgenabled = 'D'`, table).Scan(&off); err != nil {
		t.Fatal(err)
	}
	return off == 0
}

// fn ends through runtime.Goexit, the path t.Fatal takes, and the triggers still come
// back. t.SkipNow takes the same path without failing the suite, which a literal
// t.Fatal in the subtest would.
func TestWithTriggerDisabledRestoresAfterGoexit(t *testing.T) {
	pool := chainPool(t)
	tables := []string{"record_chain", "record_chain_heads"}
	t.Run("fn exits early", func(t *testing.T) {
		withTriggerDisabled(t, pool, tables, func() {
			for _, table := range tables {
				if triggersEnabled(t, pool, table) {
					t.Errorf("%s: triggers still enabled inside fn", table)
				}
			}
			t.SkipNow()
		})
		t.Error("fn returned after SkipNow")
	})
	for _, table := range tables {
		if !triggersEnabled(t, pool, table) {
			t.Errorf("%s: triggers left disabled after fn exited through Goexit", table)
		}
	}
}
