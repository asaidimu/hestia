package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	hestia "github.com/asaidimu/hestia/core"
	"github.com/asaidimu/hestia/examples/music-player/youtube"
	"github.com/asaidimu/hestia/utils/wails"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func resolveDataDir(projectName string) string {
	if d := os.Getenv("APP_DATA_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, projectName)
	}
	home, err := os.UserHomeDir()
	if err == nil {
		d := filepath.Join(home, ".local", "share", projectName)
		_ = os.MkdirAll(d, 0700)
		return d
	}
	return "./data"
}

func main() {
	const projectName = "music-player"
	dataDir := resolveDataDir(projectName)

	app, err := wails.Setup(wails.SetupConfig{
		Hestia: hestia.SetupConfig{
			ProjectName:       projectName,
			ForceBootstrapped: true,
			AdminEmail:        "admin@test.local",
			AdminPassword:     "password123",
			DataDir:           dataDir,
			// The importer is a Hestia module: its messages are dispatched
			// through the shared client exactly like the built-in features.
			Modules: []hestia.Module{youtube.NewModule()},
		},
		Desktop: application.Options{
			Name:        "Hestia Music Player",
			Description: "Hestia Wails v3 music player application",
			Mac: application.MacOptions{
				ApplicationShouldTerminateAfterLastWindowClosed: true,
			},
		},
		Assets: assets,
		Window: &application.WebviewWindowOptions{
			Title:            "Hestia Music Player",
			Width:            1200,
			Height:           800,
			BackgroundColour: application.NewRGB(27, 38, 50),
			URL:              "/",
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
