package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// The write-once final proof pack (D-074) relies on the object store honouring
// If-None-Match: *. The unit tests use an in-memory fake, so this one talks to a
// real MinIO-compatible server. It runs where MINIO_TEST_ENDPOINT is set (CI starts the
// image the stack pins, see ci-backend.yml) and is skipped elsewhere.
func testClient(t *testing.T) *Client {
	t.Helper()
	endpoint := os.Getenv("MINIO_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("MINIO_TEST_ENDPOINT is not set: no object store to test against")
	}
	c, err := New(Options{Endpoint: endpoint, AccessKey: os.Getenv("MINIO_TEST_ACCESS_KEY"), SecretKey: os.Getenv("MINIO_TEST_SECRET_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testBucket(t *testing.T, c *Client, versioned bool) string {
	t.Helper()
	bucket := fmt.Sprintf("packtest-%d", time.Now().UnixNano())
	if err := c.EnsureBuckets(context.Background(), []string{bucket}); err != nil {
		t.Fatal(err)
	}
	if versioned { // the backups bucket, where the packs live, is versioned
		if err := c.EnableVersioning(context.Background(), bucket); err != nil {
			t.Fatal(err)
		}
	}
	return bucket
}

// pack is how the proof-pack job stores a pack (the metadata names are on the wire: keep them).
func pack(status, unpinned string, writeOnce bool) PutOptions {
	meta := map[string]string{"Proofpack-Status": status}
	if unpinned != "" {
		meta["Proofpack-Unpinned-Keys"] = unpinned
	}
	return PutOptions{ContentType: "application/pdf", Meta: meta, WriteOnce: writeOnce}
}

func TestPutBytesWriteOnceAndMetaOnARealStore(t *testing.T) {
	c := testClient(t)
	ctx := context.Background()
	for _, versioned := range []bool{false, true} {
		t.Run(fmt.Sprintf("versioned=%v", versioned), func(t *testing.T) {
			bucket := testBucket(t, c, versioned)
			key := "proof-packs/site/2026-10.pdf"
			first, second := []byte("%PDF-1 signed pack"), []byte("%PDF-1 replaced?")

			if err := c.PutBytes(ctx, bucket, key, first, pack("signed", "", true)); err != nil {
				t.Fatalf("first write: %v", err)
			}
			if err := c.PutBytes(ctx, bucket, key, second, pack("unsigned_tail", "", true)); !errors.Is(err, ErrExists) {
				t.Fatalf("second write-once: %v, want ErrExists", err)
			}
			data, meta, ok, err := c.GetWithMeta(ctx, bucket, key, 1<<20)
			if err != nil || !ok || meta["Proofpack-Status"] != "signed" || !bytes.Equal(data, first) {
				t.Fatalf("after the refused write: %q %v %v %v, want the first pack untouched", data, meta, ok, err)
			}
			if _, present := meta["Proofpack-Unpinned-Keys"]; present {
				t.Fatalf("empty unpinned keys were stored: %v", meta)
			}

			// The open copy is replaced on purpose.
			open := "proof-packs/site/2026-10.open.pdf"
			if err := c.PutBytes(ctx, bucket, open, first, pack("unsigned_tail", "", false)); err != nil {
				t.Fatal(err)
			}
			if err := c.PutBytes(ctx, bucket, open, second, pack("failed", "abc, +2", false)); err != nil {
				t.Fatalf("replace: %v", err)
			}
			data, meta, ok, err = c.GetWithMeta(ctx, bucket, open, 1<<20)
			if meta["Proofpack-Unpinned-Keys"] != "abc, +2" {
				t.Fatalf("unpinned keys not kept: %v", meta)
			}
			if err != nil || !ok || meta["Proofpack-Status"] != "failed" || !bytes.Equal(data, second) {
				t.Fatalf("after replace: %q %v %v %v", data, meta, ok, err)
			}
			if _, _, ok, err := c.GetWithMeta(ctx, bucket, open, int64(len(second)-1)); !ok || !errors.Is(err, ErrTooLarge) {
				t.Fatalf("over the limit: ok=%v err=%v, want ErrTooLarge", ok, err)
			}
			if _, _, ok, err := c.GetWithMeta(ctx, bucket, "proof-packs/site/none.pdf", 1<<20); err != nil || ok {
				t.Fatalf("missing key: ok=%v err=%v", ok, err)
			}

			// PutNew is write-once and keeps the hash Stat reads.
			photo := "photos/x.jpg"
			if err := c.PutNew(ctx, bucket, photo, first, "image/jpeg", "abc123"); err != nil {
				t.Fatal(err)
			}
			if err := c.PutNew(ctx, bucket, photo, second, "image/jpeg", "def456"); !errors.Is(err, ErrExists) {
				t.Fatalf("PutNew twice: %v, want ErrExists", err)
			}
			if info, ok, err := c.Stat(ctx, bucket, photo); err != nil || !ok || info.SHA256 != "abc123" || info.Size != int64(len(first)) {
				t.Fatalf("Stat: %+v %v %v", info, ok, err)
			}
		})
	}
}

// Two jobs racing to keep the final copy: exactly one wins.
func TestPutBytesWriteOnceRaceHasOneWinner(t *testing.T) {
	c := testClient(t)
	bucket := testBucket(t, c, true)
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = c.PutBytes(context.Background(), bucket, "race.pdf", []byte(fmt.Sprintf("pack %d", i)), pack("signed", "", true))
		}()
	}
	wg.Wait()
	won := 0
	for _, err := range results {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, ErrExists):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d writers won, want exactly 1", won)
	}
}
