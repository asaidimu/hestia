package blobs_test

import (
	"context"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/system/blobs"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
)

func int64Field(t *testing.T, res interface{ Get(string) (any, error) }, name string) int64 {
	t.Helper()
	v, err := res.Get(name)
	if err != nil {
		t.Fatalf("Get(%s): %v", name, err)
	}
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		t.Fatalf("Get(%s) = %T (%v), want an integer", name, v, v)
		return 0
	}
}

// TestCompactAllNamespaces covers the nightly maintenance pass: namespaces
// with dead chunks are compacted, clean namespaces are skipped, and totals
// aggregate across the pass.
func TestCompactAllNamespaces(t *testing.T) {
	ctx := context.Background()
	svc := newStagingStore(t, "dirty")
	if err := svc.CreateNamespace(ctx, "clean", "clean"); err != nil {
		t.Fatalf("CreateNamespace(clean): %v", err)
	}

	// Dirty namespace: write then delete, leaving dead chunks to reclaim.
	if _, err := svc.Namespace("dirty").Put(ctx, "a.bin", "text/plain", strings.NewReader("dead data")); err != nil {
		t.Fatalf("put dirty: %v", err)
	}
	if err := svc.Namespace("dirty").Delete(ctx, "a.bin"); err != nil {
		t.Fatalf("delete dirty: %v", err)
	}
	// Clean namespace: a live blob, no dead chunks.
	if _, err := svc.Namespace("clean").Put(ctx, "b.bin", "text/plain", strings.NewReader("live data")); err != nil {
		t.Fatalf("put clean: %v", err)
	}

	stats, err := svc.Namespace("dirty").Stats(ctx)
	if err != nil {
		t.Fatalf("stats dirty: %v", err)
	}
	if stats.DeadChunks == 0 && stats.DeadBytes == 0 {
		t.Fatalf("expected dead chunks after delete, stats=%+v", stats)
	}

	h := blobs.NewCompactAllNamespacesHandler(svc, zap.NewNop())
	res, err := h(ctx, testMessage{ctx: ctx})
	if err != nil {
		t.Fatalf("compact all: %v", err)
	}

	if got := int64Field(t, res.Document, "failed"); got != 0 {
		t.Fatalf("failed = %d, want 0", got)
	}
	if got := int64Field(t, res.Document, "namespaces_compacted"); got < 1 {
		t.Fatalf("namespaces_compacted = %d, want >= 1", got)
	}
	if got := int64Field(t, res.Document, "namespaces_skipped"); got < 1 {
		t.Fatalf("namespaces_skipped = %d, want >= 1", got)
	}
	if got := int64Field(t, res.Document, "chunks_removed"); got < 1 {
		t.Fatalf("chunks_removed = %d, want >= 1", got)
	}
	if got := int64Field(t, res.Document, "bytes_freed"); got <= 0 {
		t.Fatalf("bytes_freed = %d, want > 0", got)
	}
}

// TestCompactAllNamespacesEmptyStore is the quiet-store path: the seeded job
// must succeed and report nothing to do when there are no namespaces.
func TestCompactAllNamespacesEmptyStore(t *testing.T) {
	svc, err := blobutil.NewService(t.TempDir(), zap.NewNop())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	ctx := context.Background()
	h := blobs.NewCompactAllNamespacesHandler(svc, zap.NewNop())
	res, err := h(ctx, testMessage{ctx: ctx})
	if err != nil {
		t.Fatalf("compact all: %v", err)
	}
	for _, name := range []string{"namespaces_compacted", "namespaces_skipped", "failed", "bytes_freed"} {
		if got := int64Field(t, res.Document, name); got != 0 {
			t.Fatalf("%s = %d, want 0", name, got)
		}
	}
}
