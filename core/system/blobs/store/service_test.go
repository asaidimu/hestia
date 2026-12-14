package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/asaidimu/blobs/object"
	"github.com/asaidimu/go-anansi/v8/core/common"
	"go.uber.org/zap"
)

func TestBlobMetaFromInfo(t *testing.T) {
	now := time.Now().UTC()
	info := &object.BlobInfo{
		Key:         "my-key",
		NamespaceID: "my-ns",
		Metadata: object.Metadata{
			ContentType: "image/png",
			Size:        4096,
			CreatedAt:   now,
			BlobID:      "sha256:abc123",
			ChunkCount:  1,
		},
	}

	meta := blobMetaFromInfo(info)
	if meta == nil {
		t.Fatal("blobMetaFromInfo returned nil")
	}
	if meta.Key != "my-key" {
		t.Fatalf("expected Key %q, got %q", "my-key", meta.Key)
	}
	if meta.NamespaceID != "my-ns" {
		t.Fatalf("expected NamespaceID %q, got %q", "my-ns", meta.NamespaceID)
	}
	if meta.ContentType != "image/png" {
		t.Fatalf("expected ContentType %q, got %q", "image/png", meta.ContentType)
	}
	if meta.Size != 4096 {
		t.Fatalf("expected Size %d, got %d", 4096, meta.Size)
	}
	if !meta.CreatedAt.Equal(now) {
		t.Fatalf("expected CreatedAt %v, got %v", now, meta.CreatedAt)
	}
}

func TestBlobMetaFromInfoZeroValues(t *testing.T) {
	info := &object.BlobInfo{
		Key:         "",
		NamespaceID: "",
		Metadata:    object.Metadata{},
	}

	meta := blobMetaFromInfo(info)
	if meta == nil {
		t.Fatal("blobMetaFromInfo returned nil")
	}
	if meta.Key != "" {
		t.Fatalf("expected empty Key, got %q", meta.Key)
	}
	if meta.NamespaceID != "" {
		t.Fatalf("expected empty NamespaceID, got %q", meta.NamespaceID)
	}
	if meta.ContentType != "" {
		t.Fatalf("expected empty ContentType, got %q", meta.ContentType)
	}
	if meta.Size != 0 {
		t.Fatalf("expected Size 0, got %d", meta.Size)
	}
	if !meta.CreatedAt.IsZero() {
		t.Fatal("expected zero CreatedAt")
	}
}

// TestServiceNamespaceLifecycle exercises the blobs v1.3.5 store through the
// Hestia wrapper: create, put/get, delete, and re-create the same name. The
// re-created namespace must not inherit the deleted namespace's data.
func TestServiceNamespaceLifecycle(t *testing.T) {
	svc, err := NewService(t.TempDir(), zap.NewNop())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer func() {
		if err := svc.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	ctx := context.Background()
	if err := svc.CreateNamespace(ctx, "test-ns", "Test", WithPublic(true)); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	info, err := svc.GetNamespace(ctx, "test-ns")
	if err != nil {
		t.Fatalf("GetNamespace: %v", err)
	}
	if info.ID != "test-ns" || !info.Public {
		t.Fatalf("unexpected namespace info: %+v", info)
	}

	ns := svc.Namespace("test-ns")
	if _, err := ns.Put(ctx, "hello.txt", "text/plain", bytes.NewReader([]byte("hello"))); err != nil {
		t.Fatalf("Put: %v", err)
	}
	rc, err := ns.Get(ctx, "hello.txt")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, err := io.ReadAll(rc)
	if closeErr := rc.Close(); closeErr != nil {
		t.Errorf("close reader: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("Get returned %q, want %q", got, "hello")
	}

	if err := svc.DeleteNamespace(ctx, "test-ns"); err != nil {
		t.Fatalf("DeleteNamespace: %v", err)
	}
	if _, err := svc.GetNamespace(ctx, "test-ns"); err == nil {
		t.Fatal("expected deleted namespace to be gone")
	}

	if err := svc.CreateNamespace(ctx, "test-ns", "Test again"); err != nil {
		t.Fatalf("re-create namespace: %v", err)
	}
	if _, err := svc.Namespace("test-ns").Head(ctx, "hello.txt"); err == nil {
		t.Fatal("re-created namespace inherited the deleted namespace's blob")
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := NewService(t.TempDir(), zap.NewNop())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return svc
}

func TestCreateNamespaceRejectsReservedCustomKeys(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	for _, key := range []string{"public", "_hestia_public", "_hestia_anything"} {
		err := svc.CreateNamespace(ctx, "reserved", "Reserved", WithCustom(map[string]string{key: "x"}))
		if err == nil {
			t.Fatalf("CreateNamespace accepted reserved custom key %q", key)
		}
		if code := common.SystemErrorFrom(err).Code; code != "VALIDATION_ERROR" {
			t.Errorf("key %q: code = %q, want VALIDATION_ERROR (%v)", key, code, err)
		}
		if _, getErr := svc.GetNamespace(ctx, "reserved"); getErr == nil {
			t.Fatalf("rejected create for %q left a namespace behind", key)
		}
	}
}

func TestNamespacePublicFlagIsOutOfBand(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	if err := svc.CreateNamespace(ctx, "pub-ns", "Public", WithPublic(true),
		WithCustom(map[string]string{"owner": "team"})); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}

	info, err := svc.GetNamespace(ctx, "pub-ns")
	if err != nil {
		t.Fatalf("GetNamespace: %v", err)
	}
	if !info.Public {
		t.Error("Public = false, want true")
	}
	if len(info.Custom) != 1 || info.Custom["owner"] != "team" {
		t.Errorf("caller custom = %v, want only owner=team", info.Custom)
	}

	// The flag itself lives under the reserved key, invisible to callers.
	raw, err := svc.s.GetNamespace(ctx, "pub-ns")
	if err != nil {
		t.Fatalf("raw GetNamespace: %v", err)
	}
	if raw.Custom[publicCustomKey] != "true" {
		t.Errorf("raw custom = %v, want %s=true", raw.Custom, publicCustomKey)
	}

	if err := svc.CreateNamespace(ctx, "private-ns", "Private", WithCustom(map[string]string{"owner": "team"})); err != nil {
		t.Fatalf("CreateNamespace(private): %v", err)
	}
	privateInfo, err := svc.GetNamespace(ctx, "private-ns")
	if err != nil {
		t.Fatalf("GetNamespace(private): %v", err)
	}
	if privateInfo.Public {
		t.Error("private namespace reports Public = true")
	}
	rawPrivate, err := svc.s.GetNamespace(ctx, "private-ns")
	if err != nil {
		t.Fatalf("raw GetNamespace(private): %v", err)
	}
	if _, ok := rawPrivate.Custom[publicCustomKey]; ok {
		t.Errorf("private namespace persisted a public marker: %v", rawPrivate.Custom)
	}
}

func TestNamespaceReadsLegacyPublicKey(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	// A namespace created before the reserved key existed still carries the
	// flag in custom["public"]; reads must honour it and hide the key.
	if err := svc.s.CreateNamespace(ctx, object.Namespace{
		ID:          "legacy",
		DisplayName: "Legacy",
		Custom:      map[string]string{"public": "true", "owner": "team"},
	}); err != nil {
		t.Fatalf("raw CreateNamespace: %v", err)
	}

	info, err := svc.GetNamespace(ctx, "legacy")
	if err != nil {
		t.Fatalf("GetNamespace: %v", err)
	}
	if !info.Public {
		t.Error("legacy public flag not honoured")
	}
	if len(info.Custom) != 1 || info.Custom["owner"] != "team" {
		t.Errorf("legacy custom = %v, want only owner=team", info.Custom)
	}
}

func TestPutIfAbsentHasOneWinner(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.CreateNamespace(ctx, "race", "Race"); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	ns := svc.Namespace("race")

	const writers = 16
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners []string
		losers  []string
	)
	for i := 0; i < writers; i++ {
		body := fmt.Sprintf("payload-%d", i)
		wg.Add(1)
		go func(body string) {
			defer wg.Done()
			_, err := ns.PutIfAbsent(ctx, "shared.txt", "text/plain", bytes.NewReader([]byte(body)), nil)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				winners = append(winners, body)
				return
			}
			var conflict *KeyAlreadyExistsError
			if !errors.As(err, &conflict) {
				t.Errorf("unexpected error type: %T %v", err, err)
				return
			}
			losers = append(losers, body)
		}(body)
	}
	wg.Wait()

	if len(winners) != 1 {
		t.Fatalf("%d writers won the key, want exactly 1 (%v)", len(winners), winners)
	}
	if len(losers) != writers-1 {
		t.Fatalf("%d writers lost, want %d", len(losers), writers-1)
	}

	rc, err := ns.Get(ctx, "shared.txt")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != winners[0] {
		t.Errorf("stored body = %q, want the winner %q", got, winners[0])
	}
}

func TestPutIfAbsentWritesWhenAbsent(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.CreateNamespace(ctx, "fresh", "Fresh"); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}

	meta, err := svc.Namespace("fresh").PutIfAbsent(ctx, "one.txt", "text/plain",
		bytes.NewReader([]byte("hello")), map[string]string{"owner": "team"})
	if err != nil {
		t.Fatalf("PutIfAbsent: %v", err)
	}
	if meta.Key != "one.txt" || meta.Custom["owner"] != "team" {
		t.Errorf("meta = %+v", meta)
	}
}

func TestDeleteNamespaceIsIdempotent(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.CreateNamespace(ctx, "gone", "Gone"); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if err := svc.DeleteNamespace(ctx, "gone"); err != nil {
		t.Fatalf("DeleteNamespace: %v", err)
	}
	if err := svc.DeleteNamespace(ctx, "gone"); err != nil {
		t.Fatalf("DeleteNamespace retry: %v", err)
	}
}
