package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"

	hestia "github.com/asaidimu/hestia/core"
	"github.com/asaidimu/hestia/core/abstract"
	hestiasqlite "github.com/asaidimu/hestia/core/persistence/sqlite"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/examples/music-player/youtube"
)

// TestYouTubeModuleRegisters boots a real Hestia application with the importer
// module and asserts its messages made it into the dispatcher. The module can
// only be booted once per process, and nothing else in this package boots the
// app, so this test is safe to run normally.
func TestYouTubeModuleRegisters(t *testing.T) {
	dir := t.TempDir()
	app, err := hestia.Setup(hestia.SetupConfig{
		ProjectName:        "music-player-module-test",
		SessionSecret:      "test-session-secret",
		DataDir:            dir,
		DBPath:             filepath.Join(dir, "test.db"),
		BlobsDir:           filepath.Join(dir, "blobs"),
		LogPath:            filepath.Join(dir, "test.log"),
		ForceBootstrapped:  true,
		AdminEmail:         "admin@test.local",
		AdminPassword:      "password123",
		PersistenceFactory: hestiasqlite.Default(""),
		Modules:            []hestia.Module{youtube.NewModule()},
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	defer app.Close()

	registered := make(map[string]bool)
	for _, reg := range app.Registrations() {
		registered[reg.Name] = true
	}
	for _, name := range []string{
		"youtube:import:job:create",
		"youtube:import:job:get",
		"youtube:import:job:list",
		"youtube:import:job:cancel",
	} {
		if !registered[name] {
			t.Errorf("message %q was not registered", name)
		}
	}

	// Dispatch a real message through the same local dispatcher the Wails
	// adapter uses. This exercises the input binding, the handler, the module's
	// service resolution, and the document result — not just registration.
	ctx := context.Background()
	msg := dispatch.NewMessage(
		"youtube:import:job:list",
		ctx,
		data.MustNewDocument(map[string]any{}, ctx),
	)
	type outcome struct {
		result *abstract.Result
		err    error
	}
	done := make(chan outcome, 1)
	if err := app.Dispatcher().Send(ctx, msg, func(_ context.Context, result *abstract.Result, err error) {
		done <- outcome{result: result, err: err}
	}); err != nil {
		t.Fatalf("send list: %v", err)
	}

	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("dispatch list: %v", got.err)
		}
		if got.result == nil {
			t.Fatal("dispatch list returned no result")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dispatch list timed out")
	}

	// A job-scoped message binds `arguments.job_id`. A missing job must reach
	// the service and come back with its stable error code, proving the path
	// argument and not just the payload binds correctly.
	getDone := make(chan outcome, 1)
	getMsg := dispatch.NewMessage(
		"youtube:import:job:get",
		ctx,
		data.MustNewDocument(map[string]any{
			"arguments": map[string]any{"job_id": "does-not-exist"},
		}, ctx),
	)
	if err := app.Dispatcher().Send(ctx, getMsg, func(_ context.Context, result *abstract.Result, err error) {
		getDone <- outcome{result: result, err: err}
	}); err != nil {
		t.Fatalf("send get: %v", err)
	}

	select {
	case got := <-getDone:
		if got.err == nil {
			t.Fatal("dispatch get for a missing job should fail")
		}
		if code := common.SystemErrorFrom(got.err).Code; code != "YOUTUBE_JOB_NOT_FOUND" {
			t.Fatalf("dispatch get error code = %q, want YOUTUBE_JOB_NOT_FOUND (%v)", code, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dispatch get timed out")
	}
}
