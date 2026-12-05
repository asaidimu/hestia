package main

import (
	"embed"
	"log"

	hestia "github.com/asaidimu/hestia/core"
	"github.com/asaidimu/hestia/utils/wails"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Setup boots Hestia (local mode + SQLite by default), wires the Wails
	// adapter and API middleware, and installs the native blob route/stream.
	app, err := wails.Setup(wails.SetupConfig{
		Hestia: hestia.SetupConfig{
			ProjectName:       "music-player",
			ForceBootstrapped: true,
			AdminEmail:        "admin@test.local",
			AdminPassword:     "password123",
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
