package wails

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asaidimu/hestia/core/runtime"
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

func TestLocalFilesGetKeepsTokenUntilRelease(t *testing.T) {
	files := newLocalFiles()
	token, err := files.put(localFileEntry{path: "/tmp/a", name: "a", size: 1})
	if err != nil {
		t.Fatalf("put: %v", err)
	}

	if _, ok := files.get(token); !ok {
		t.Fatal("get should succeed")
	}
	if _, ok := files.get(token); !ok {
		t.Fatal("get must not consume the token")
	}

	files.release(token)
	if _, ok := files.get(token); ok {
		t.Fatal("released token should be gone")
	}
	if _, ok := files.take(token); ok {
		t.Fatal("released token must not be takable")
	}
}

func TestValidatePickedFileRejectsChangedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	entry := localFileEntry{path: path, name: "a.txt", size: info.Size(), modTime: info.ModTime()}
	if err := validatePickedFile(entry); err != nil {
		t.Fatalf("unchanged file rejected: %v", err)
	}

	if err := os.WriteFile(path, []byte("hello world"), 0o600); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if err := validatePickedFile(entry); err == nil {
		t.Fatal("changed file should be rejected")
	}
}

func TestLocalFileHandlerServesRangesAndChecksOrigin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	adapter := &Adapter{opts: Options{Mode: runtime.RunModeLocal}, files: newLocalFiles()}
	token, err := adapter.files.put(localFileEntry{
		path:        path,
		name:        "a.bin",
		size:        info.Size(),
		contentType: "application/octet-stream",
		modTime:     info.ModTime(),
	})
	if err != nil {
		t.Fatalf("put: %v", err)
	}

	do := func(method, origin, rangeHeader string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, LocalBlobRoute+"/"+token, nil)
		req.Host = "wails.localhost"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		rr := httptest.NewRecorder()
		adapter.localFileHandler().ServeHTTP(rr, req)
		return rr
	}

	rr := do(http.MethodGet, "", "bytes=2-4")
	if rr.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", rr.Code)
	}
	if rr.Body.String() != "234" {
		t.Fatalf("range body = %q, want %q", rr.Body.String(), "234")
	}
	if got := rr.Header().Get("Content-Range"); got != "bytes 2-4/10" {
		t.Fatalf("Content-Range = %q", got)
	}

	if rr := do(http.MethodHead, "", ""); rr.Code != http.StatusOK {
		t.Fatalf("head status = %d, want 200", rr.Code)
	}
	if rr := do(http.MethodGet, "http://evil.example", ""); rr.Code != http.StatusForbidden {
		t.Fatalf("foreign origin status = %d, want 403", rr.Code)
	}
	if rr := do(http.MethodGet, "http://wails.localhost", ""); rr.Code != http.StatusOK {
		t.Fatalf("same origin status = %d, want 200", rr.Code)
	}

	adapter.files.release(token)
	if rr := do(http.MethodGet, "", ""); rr.Code != http.StatusGone {
		t.Fatalf("released token status = %d, want 410", rr.Code)
	}
}
