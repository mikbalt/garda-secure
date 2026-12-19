//go:build integration

package integration

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/securepatrol/backend/internal/db"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/signer"
	"github.com/securepatrol/backend/internal/verdict"
)

// Signed chain heads (TAQ-56, D-071): the signer anchors each site's head
// outside the app, so a past rewritten and re-chained afterwards is detected.

func rolePool(t *testing.T, user string) *pgxpool.Pool {
	t.Helper()
	u := strings.Replace(dsn, "postgres:postgres@", user+":"+user+"-pw@", 1)
	pool, err := db.New(context.Background(), u, db.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// A signer with its own key, its own role, and a keyring starting from key.
// The keyring is install-wide, so each test gets a fresh one.
func newSigner(t *testing.T) (*signer.Signer, ed25519.PrivateKey) {
	t.Helper()
	resetKeyring(t)
	key := newKey(t)
	s, err := signer.New(rolePool(t, "sp_signer"), key, stateFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, key
}

// resetKeyring empties the (append-only) signer tables as the owner, like a fresh install.
func resetKeyring(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	pool := chainPool(t)
	withTriggerDisabled(t, pool, []string{"signed_heads", "keyring"}, func() {
		for _, q := range []string{`DELETE FROM signed_heads`, `DELETE FROM keyring`} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func pubID(k ed25519.PrivateKey) string { return signer.KeyID(k.Public().(ed25519.PublicKey)) }

func seedChain(t *testing.T, pool *pgxpool.Pool, name string) (chainSite, string) {
	t.Helper()
	s := chainSeed(t, pool, name)
	s.scan(t, pool)
	inc := s.incident(t, pool)
	s.scan(t, pool)
	return s, inc
}

func wantHeadsOK(t *testing.T, pool *pgxpool.Pool, site string, pins ...string) {
	t.Helper()
	b := signer.VerifyHeads(context.Background(), pool, site, pins)
	if b.Err != nil {
		t.Fatal(b.Err)
	}
	if b.Outcome() != verdict.Valid {
		t.Fatalf("signed heads should verify, got break at seq %d: %s", b.Seq, b.Detail)
	}
}

func TestSignerSignsAndStoresHead(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, key := newSigner(t)
	site, _ := seedChain(t, pool, "sig basic")

	h, err := s.SignSite(ctx, site.site, "hourly")
	if err != nil {
		t.Fatal(err)
	}
	if h.Seq != 3 || h.KeyID != pubID(key) {
		t.Fatalf("signed head = seq %d key %s, want seq 3 key %s", h.Seq, h.KeyID, pubID(key))
	}
	var n int
	var hash []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM signed_heads WHERE site_id = $1`, site.site).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored heads = %d (%v), want 1", n, err)
	}
	_ = pool.QueryRow(ctx, `SELECT entry_hash FROM signed_heads WHERE site_id = $1`, site.site).Scan(&hash)
	var head []byte
	_ = pool.QueryRow(ctx, `SELECT last_hash FROM record_chain_heads WHERE site_id = $1`, site.site).Scan(&head)
	if string(hash) != string(head) {
		t.Fatal("signed entry_hash is not the chain head")
	}
	wantHeadsOK(t, pool, site.site)

	// Signing the same head again is a no-op; a new entry gets a new head.
	again, err := s.SignSite(ctx, site.site, "on_demand")
	if err != nil || again.ID != h.ID {
		t.Fatalf("re-sign of an unchanged head: %v %v, want the existing row", again, err)
	}
	site.scan(t, pool)
	h2, err := s.SignSite(ctx, site.site, "day_end")
	if err != nil || h2.Seq != 4 {
		t.Fatalf("new head: %v %v", h2, err)
	}
	wantHeadsOK(t, pool, site.site)
}

func TestSignerRefusesLowerSeq(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _ := newSigner(t)
	site, _ := seedChain(t, pool, "sig lower")
	if _, err := s.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	// The newest entry (and the head) is dropped outside the app.
	dropNewestEntry(t, pool, site.site)
	if _, err := s.SignSite(ctx, site.site, "hourly"); !errors.Is(err, signer.ErrLowerSeq) {
		t.Fatalf("lower head: err = %v, want ErrLowerSeq", err)
	}
	// The table itself refuses a lower seq from the signer role.
	_, err := rolePool(t, "sp_signer").Exec(ctx, `INSERT INTO signed_heads (site_id, seq, entry_hash, signed_at, reason, key_id, signature)
		SELECT site_id, 1, entry_hash, now(), 'hourly', key_id, signature FROM signed_heads WHERE site_id = $1`, site.site)
	if err == nil {
		t.Fatal("signed_heads accepted a lower seq")
	}
}

func dropNewestEntry(t *testing.T, pool *pgxpool.Pool, site string) {
	t.Helper()
	ctx := context.Background()
	withTriggerDisabled(t, pool, []string{"record_chain", "record_chain_heads"}, func() {
		for _, q := range []string{
			`DELETE FROM record_chain WHERE site_id = $1 AND seq = (SELECT max(seq) FROM record_chain WHERE site_id = $1)`,
			`UPDATE record_chain_heads h SET last_seq = c.seq, last_hash = c.entry_hash FROM record_chain c
			  WHERE h.site_id = $1 AND c.site_id = h.site_id AND c.seq = (SELECT max(seq) FROM record_chain WHERE site_id = $1)`,
		} {
			if _, err := pool.Exec(ctx, q, site); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestSignerRefusesConflictingHashAtSignedSeq(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _ := newSigner(t)
	site, _ := seedChain(t, pool, "sig conflict")
	h, err := s.SignSite(ctx, site.site, "hourly")
	if err != nil {
		t.Fatal(err)
	}
	// Entry 3 is replaced by a different one with the same seq (head follows).
	withTriggerDisabled(t, pool, []string{"record_chain", "record_chain_heads"}, func() {
		for _, q := range []string{
			`UPDATE record_chain SET entry_hash = '\xdeadbeef' WHERE site_id = $1 AND seq = 3`,
			`UPDATE record_chain_heads SET last_hash = '\xdeadbeef' WHERE site_id = $1`,
		} {
			if _, err := pool.Exec(ctx, q, site.site); err != nil {
				t.Fatal(err)
			}
		}
	})
	if _, err := s.SignSite(ctx, site.site, "hourly"); !errors.Is(err, signer.ErrConflict) {
		t.Fatalf("conflicting head: err = %v, want ErrConflict", err)
	}
	// The table refuses it too, whatever the signer process does.
	_, err = rolePool(t, "sp_signer").Exec(ctx, `INSERT INTO signed_heads (site_id, seq, entry_hash, signed_at, reason, key_id, signature)
		VALUES ($1, 3, decode(repeat('ab', 32), 'hex'), now(), 'hourly', $2, $3)`, site.site, h.KeyID, h.Signature)
	if err == nil {
		t.Fatal("signed_heads accepted a second hash for a signed seq")
	}
}

// The attack of D-069: the past is edited, then the whole chain is rebuilt so
// chain_first_break is satisfied. Only the signed head still disagrees.
func TestSignedHeadsDetectRewrittenPast(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _ := newSigner(t)
	site, inc := seedChain(t, pool, "sig rewrite")
	if _, err := s.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	wantHeadsOK(t, pool, site.site)

	rewriteAndRechain(t, pool, site.site, inc)
	site.scan(t, pool) // life goes on, the chain is longer than the signed head
	wantValid(t, pool, site.site)

	b := signer.VerifyHeads(ctx, pool, site.site, nil)
	if b.Err != nil {
		t.Fatal(b.Err)
	}
	if b.Outcome() != verdict.Broken || b.Seq != 3 {
		t.Fatalf("rewritten past not detected at the signed seq: %+v", b)
	}
	// The chain verify of the app includes the signature check.
	if cb := repository.VerifyChain(ctx, pool, site.site, nil, signer.VerifyOptions{}); cb.Outcome() != verdict.Broken || cb.Seq != 3 {
		t.Fatalf("VerifyChain after a re-chained rewrite: %+v, want a break at seq 3", cb)
	}
	// The signer refuses to anchor the rewritten chain as well.
	if _, err := s.SignSite(ctx, site.site, "hourly"); !errors.Is(err, signer.ErrPastRewritten) {
		t.Fatalf("sign after rewrite: err = %v, want ErrPastRewritten", err)
	}
}

// Edit incident `inc`, drop the site's chain and head, and chain every record again.
func rewriteAndRechain(t *testing.T, pool *pgxpool.Pool, site, inc string) {
	t.Helper()
	ctx := context.Background()
	withTriggerDisabled(t, pool, []string{"record_chain", "record_chain_heads"}, func() {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`UPDATE incidents SET description = 'nothing happened' WHERE id = $1`, []any{inc}},
			{`DELETE FROM record_chain WHERE site_id = $1`, []any{site}}, {`DELETE FROM record_chain_heads WHERE site_id = $1`, []any{site}},
			{`SELECT chain_append(kind, record_id, 'live') FROM (
			   SELECT * FROM (
			     SELECT 'scan' AS kind, s.id AS record_id, 1 AS o, s.received_at AS ts FROM checkpoint_scans s JOIN routes r ON r.id = s.route_id WHERE r.site_id = $1
			     UNION ALL SELECT 'incident', id, 2, created_at FROM incidents WHERE site_id = $1) u ORDER BY o, ts OFFSET 0) x`, []any{site}},
		} {
			if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
				t.Fatalf("%s: %v", q.sql, err)
			}
		}
	})
}

func TestSignerKeyRotationAndHandover(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	sA, keyA := newSigner(t)
	site, _ := seedChain(t, pool, "sig rotate")
	if _, err := sA.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	keyB := newKey(t)
	sigPool := rolePool(t, "sp_signer")

	// The handover needs the current key: a stranger's old key is refused.
	if err := signer.Rotate(ctx, sigPool, newKey(t), keyB, time.Now()); err == nil {
		t.Fatal("rotation accepted an old key that is not the current one")
	}
	if err := signer.Rotate(ctx, sigPool, keyA, keyB, time.Now()); err != nil {
		t.Fatal(err)
	}
	sB, _ := signer.New(sigPool, keyB, stateFile(t))
	if err := sB.Bootstrap(ctx); err != nil {
		t.Fatal(err)
	}
	site.scan(t, pool)
	h, err := sB.SignSite(ctx, site.site, "hourly")
	if err != nil || h.KeyID != pubID(keyB) {
		t.Fatalf("sign with the new key: %v %v", h, err)
	}
	// Only the first key is pinned: the rotation vouches for the second, and the old head still verifies.
	wantHeadsOK(t, pool, site.site, pubID(keyA))
	// A head signed by a key that is not in the keyring never verifies; the old key stays valid for its heads.
	if err := func() *signer.Signer { x, _ := signer.New(sigPool, newKey(t), stateFile(t)); return x }().Bootstrap(ctx); !errors.Is(err, signer.ErrKeyNotInRing) {
		t.Fatalf("unknown key bootstrap: %v, want ErrKeyNotInRing", err)
	}
}

func TestSignerCompromisedKeyStartsNewEpoch(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	sA, keyA := newSigner(t)
	site, _ := seedChain(t, pool, "sig epoch")
	if _, err := sA.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	keyC := newKey(t)
	sigPool := rolePool(t, "sp_signer")
	if err := signer.NewEpoch(ctx, sigPool, keyC, "key A leaked", time.Now()); err != nil {
		t.Fatal(err)
	}
	sC, _ := signer.New(sigPool, keyC, stateFile(t))
	if err := sC.Bootstrap(ctx); err != nil {
		t.Fatal(err)
	}
	site.scan(t, pool)
	if _, err := sC.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	var epoch int
	if err := pool.QueryRow(ctx, `SELECT epoch FROM keyring WHERE key_id = $1`, pubID(keyC)).Scan(&epoch); err != nil || epoch != 2 {
		t.Fatalf("new key epoch = %d (%v), want 2", epoch, err)
	}
	// A new epoch is not vouched for by the old key: until the client re-pins it, its heads are untrusted.
	if b := signer.VerifyHeads(ctx, pool, site.site, []string{pubID(keyA)}); b.Outcome() != verdict.Broken || b.Seq != 4 {
		t.Fatalf("epoch 2 head without re-pin: %+v, want a break at seq 4", b)
	}
	wantHeadsOK(t, pool, site.site, pubID(keyA), pubID(keyC))
	// Whoever has the leaked key cannot add a key of epoch 1 afterwards.
	if err := signer.Rotate(ctx, sigPool, keyA, newKey(t), time.Now()); err == nil {
		t.Fatal("the compromised key could still rotate after a new epoch started")
	}
}

func stateFile(t *testing.T) string { return filepath.Join(t.TempDir(), "signed-heads.jsonl") }

// A second handover from the same key is a fork: neither successor is trusted.
func TestVerifyRejectsAForkedHandover(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	sA, keyA, _ := newStateSigner(t)
	site, _ := seedChain(t, pool, "sig fork")
	if _, err := sA.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	keyB, keyC := newKey(t), newKey(t)
	sigPool := rolePool(t, "sp_signer")
	if err := signer.Rotate(ctx, sigPool, keyA, keyB, time.Now()); err != nil {
		t.Fatal(err)
	}
	sB, err := signer.New(sigPool, keyB, stateFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := sB.Bootstrap(ctx); err != nil {
		t.Fatal(err)
	}
	site.scan(t, pool)
	if _, err := sB.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	wantHeadsOK(t, pool, site.site, pubID(keyA))
	// The old key (leaked) vouches for a second successor; the owner inserts it into the keyring.
	insertForkedRotation(t, pool, keyA, keyC)
	b := signer.VerifyHeads(ctx, pool, site.site, []string{pubID(keyA)})
	if b.Outcome() != verdict.Broken || !strings.Contains(b.Detail, "fork") {
		t.Fatalf("forked handover: %+v, want a break mentioning the fork", b)
	}
	// A key reachable from nothing pinned is refused even when it has a valid self-signature.
	if b := signer.VerifyHeads(ctx, pool, site.site, []string{pubID(newKey(t))}); b.Outcome() != verdict.Broken {
		t.Fatalf("unpinned root: %+v, want a break", b)
	}
}

func insertForkedRotation(t *testing.T, pool *pgxpool.Pool, oldKey, newKey ed25519.PrivateKey) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	pub := newKey.Public().(ed25519.PublicKey)
	id, prev := signer.KeyID(pub), pubID(oldKey)
	payload := signer.KeyPayload(signer.KindRotation, 1, id, pub, prev, now)
	if _, err := pool.Exec(context.Background(), `INSERT INTO keyring (key_id, epoch, kind, public_key, prev_key_id, created_at, new_key_sig, prev_key_sig)
		VALUES ($1, 1, 'rotation', $2, $3, $4, $5, $6)`, id, []byte(pub), prev, now, ed25519.Sign(newKey, payload), ed25519.Sign(oldKey, payload)); err != nil {
		t.Fatal(err)
	}
}

func TestSignerCanonicalisesTheSiteID(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _, _ := newStateSigner(t)
	site, _ := seedChain(t, pool, "sig upper")
	upper := strings.ToUpper(site.site)
	h, err := s.SignSite(ctx, upper, "on_demand")
	if err != nil {
		t.Fatal(err)
	}
	if h.SiteID != site.site {
		t.Fatalf("stored site id %q, want the lowercase %q", h.SiteID, site.site)
	}
	for _, id := range []string{upper, site.site} {
		wantHeadsOK(t, pool, id)
	}
	for _, bad := range []string{"", "not-a-uuid", site.site + "x", "{" + site.site + "}", strings.ReplaceAll(site.site, "-", "")} {
		if _, err := s.SignSite(ctx, bad, "on_demand"); err == nil {
			t.Errorf("SignSite accepted site id %q", bad)
		}
	}
	// The table refuses shapes that cannot be a real signature or key id.
	for _, q := range []string{
		`INSERT INTO signed_heads (site_id, seq, entry_hash, signed_at, reason, key_id, signature) SELECT gen_random_uuid(), 1, '\x00', now(), 'hourly', key_id, signature FROM signed_heads LIMIT 1`,
		`INSERT INTO signed_heads (site_id, seq, entry_hash, signed_at, reason, key_id, signature) SELECT gen_random_uuid(), 1, entry_hash, now(), 'hourly', key_id, '\x00' FROM signed_heads LIMIT 1`,
	} {
		if _, err := rolePool(t, "sp_signer").Exec(ctx, q); err == nil {
			t.Errorf("signed_heads accepted a malformed row: %s", q)
		}
	}
}

func TestVerifyReportsUnsignedAndStale(t *testing.T) {
	ctx := context.Background()
	pool := chainPool(t)
	s, _, _ := newStateSigner(t)
	site, _ := seedChain(t, pool, "sig unsigned")

	// A chain with entries and no signed head is not "fine".
	if b := signer.VerifyHeads(ctx, pool, site.site, nil); b.Reason != verdict.Unsigned || b.Outcome() != verdict.Unproven {
		t.Fatalf("unsigned chain: %+v, want reason unsigned", b)
	}
	// An empty chain has nothing to sign.
	empty := chainSeed(t, pool, "sig empty")
	if b := signer.VerifyHeads(ctx, pool, empty.site, nil); b.Outcome() != verdict.Valid {
		t.Fatalf("empty chain: %+v, want ok", b)
	}

	if _, err := s.SignSite(ctx, site.site, "hourly"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(3 * time.Hour)
	opts := signer.VerifyOptions{MaxAge: 2 * time.Hour, Now: later}
	// Quiet site: the newest head still covers the whole chain, however old it is.
	if b := signer.Verify(ctx, pool, site.site, nil, opts); b.Outcome() != verdict.Valid {
		t.Fatalf("quiet site: %+v, want ok", b)
	}
	// Entries after the newest head, and that head older than the limit: stale.
	site.scan(t, pool)
	if b := signer.Verify(ctx, pool, site.site, nil, opts); b.Reason != verdict.Stale || b.Outcome() != verdict.Broken {
		t.Fatalf("stale: %+v, want reason stale", b)
	}
	if b := signer.Verify(ctx, pool, site.site, nil, signer.VerifyOptions{MaxAge: 2 * time.Hour}); b.Outcome() != verdict.Valid {
		t.Fatalf("fresh head within the limit: %+v, want ok", b)
	}
}
