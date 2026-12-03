package main

import (
	"embed"
	"log"

	hestia "github.com/asaidimu/hestia/core"
	hestiasqlite "github.com/asaidimu/hestia/core/persistence/sqlite"
	"github.com/asaidimu/hestia/core/runtime"
	"github.com/asaidimu/hestia/utils/wails"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Boot Hestia before constructing the adapter: anansi's document factory and
	// the dispatcher chain are configured during Setup.
	app, err := hestia.Setup(hestia.SetupConfig{
		ProjectName:        "hestia-wails-test",
		PersistenceFactory: hestiasqlite.Default(""),
		// Desktop apps are single-user and loopback-only: opt out of the
		// server-only authorization/rate-limit links explicitly.
		Mode:              runtime.RunModeLocal,
		ForceBootstrapped: true,
		AdminEmail:        "admin@test.local",
		AdminPassword:     "password123",
	})
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	mod := app.SystemModule()
	adapter := wails.New(wails.Options{
		Dispatcher:    mod.DispatcherChain(app.Dispatcher()),
		Internal:      app.Dispatcher(),
		CredProvider:  mod.CredentialsProvider(),
		Registrations: app.Registrations(),
		Mode:          runtime.RunModeLocal,
	})

	desktop := application.New(application.Options{
		Name:        "Hestia Wails Test",
		Description: "Hestia Wails v3 test application",
		Services: []application.Service{
			application.NewService(wails.NewV3Service(adapter)),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: wails.V3RouteMiddleware(adapter),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Hestia Wails Test",
		Width:            1200,
		Height:           800,
		BackgroundColour: application.NewRGB(27, 38, 50),
		URL:              "/",
	})

	// Native blob transfer (file dialogs + progress/cancel stream) is
	// local-mode only; remote deployments keep bytes on HTTP.
	wails.RegisterBlobStream(desktop, adapter)

	if err := desktop.Run(); err != nil {
		log.Fatal(err)
	}
}
