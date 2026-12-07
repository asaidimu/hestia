package youtube

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartImportRejectsNonYouTubeURL(t *testing.T) {
	s := New(nil, nil, t.TempDir(), nil)
	if _, err := s.StartImport("https://example.com/playlist"); err == nil {
		t.Fatal("StartImport accepted a non-YouTube URL")
	}
}

// StartImport must return a job immediately, even when yt-dlp cannot be
// prepared. Treating readiness as part of the request used to freeze the
// dialog on "Starting…" while the binary downloaded; the job now owns that
// work and surfaces the failure through its status.
func TestStartImportReturnsBeforeToolReadiness(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	// dataDir/tools cannot be created under a regular file, so EnsureBinary
	// fails fast without touching the network.
	s := New(nil, nil, filepath.Join(blocker, "data"), nil)

	job, err := s.StartImport("https://www.youtube.com/playlist?list=abc")
	if err != nil {
		t.Fatalf("StartImport should not wait for yt-dlp: %v", err)
	}
	if job.ID == "" {
		t.Fatal("StartImport returned a job without an id")
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		current, err := s.GetJob(job.ID)
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		if current.Status == "error" {
			if !strings.Contains(current.Error, "yt-dlp") {
				t.Fatalf("job error = %q, want it to mention yt-dlp", current.Error)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job never reported the missing downloader")
}
