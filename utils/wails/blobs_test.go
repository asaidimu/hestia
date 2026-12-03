package wails

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestProgressReaderReportsAndHonoursCancel(t *testing.T) {
	payload := []byte("0123456789")
	var (
		gotSent  int64
		gotTotal int64
	)
	reader := newProgressReader(
		context.Background(),
		io.NopCloser(bytes.NewReader(payload)),
		int64(len(payload)),
		func(sent, total int64) { gotSent, gotTotal = sent, total },
	)

	if _, err := io.ReadAll(reader); err != nil {
		t.Fatalf("read: %v", err)
	}
	if gotTotal != int64(len(payload)) {
		t.Errorf("reported total = %d, want %d", gotTotal, len(payload))
	}
	if gotSent != int64(len(payload)) {
		t.Errorf("reported sent = %d, want %d", gotSent, len(payload))
	}

	// Cancelling the context must make the next Read fail so the store's Put
	// aborts instead of finishing a cancelled upload.
	ctx, cancel := context.WithCancel(context.Background())
	cancelled := newProgressReader(ctx, io.NopCloser(bytes.NewReader(payload)), int64(len(payload)), nil)
	cancel()
	if _, err := cancelled.Read(make([]byte, 4)); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestLocalFilesTokenIsSingleUse(t *testing.T) {
	files := newLocalFiles()
	token, err := files.put(localFileEntry{path: "/tmp/a", name: "a", size: 1})
	if err != nil {
		t.Fatalf("put: %v", err)
	}

	if _, ok := files.take(token); !ok {
		t.Fatal("first take should succeed")
	}
	if _, ok := files.take(token); ok {
		t.Fatal("a token must only be usable once")
	}
}

func TestLocalFilesExpiredTokenRejected(t *testing.T) {
	files := newLocalFiles()
	token, err := files.put(localFileEntry{path: "/tmp/a", name: "a", size: 1})
	if err != nil {
		t.Fatalf("put: %v", err)
	}

	files.mu.Lock()
	entry := files.entries[token]
	entry.pickedAt = time.Now().Add(-localFileTokenTTL - time.Second)
	files.entries[token] = entry
	files.mu.Unlock()

	if _, ok := files.take(token); ok {
		t.Fatal("expired token should be rejected")
	}
}
