// Command gui is the macOS window of notif-audit.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/alain2sf/notif-audit/gui/internal/service"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/prune"
)

//go:embed all:frontend/dist
var dist embed.FS

// Version is set at build time with -ldflags (see the Makefile).
var Version = "dev"

const (
	appName  = "Notif Audit"
	bundleID = "io.github.alain2sf.notif-audit"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "notif-audit:", err)
		os.Exit(1)
	}
}

func run() error {
	var stores prune.Stores
	flag.StringVar(&stores.Preferences, "ncprefs", "", "a property list `file` instead of the live preferences")
	flag.StringVar(&stores.Database, "db", "", "another copy of the usernoted database, a `file`")
	flag.StringVar(&stores.BackupDir, "backup-dir", "", "the `directory` for backups")
	flag.Parse()
	// The window is for changes too, so it never mixes a copy and a live store.
	if err := stores.CheckChange(); err != nil {
		return err
	}
	if err := checkMode(stores); err != nil {
		return err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	build, err := prune.MacOSBuild(context.Background())
	if err != nil {
		return err
	}
	locator := locate.New(locate.Exec, home)
	system, err := prune.NewSystem(prune.Host{
		Home: home, Build: build, Version: Version, Locator: locator,
		Restart: prune.RestartServices, Settle: 10 * time.Second,
	}, stores)
	if err != nil {
		return err
	}
	assets, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		return err
	}

	var app *application.App
	svc := service.New(system, !stores.Live(), locator.Icons, func(step service.Step) {
		app.Event.Emit(eventStep, step)
	})
	// A change must not be cut off: it finishes or puts everything back.
	mayClose := func() bool {
		if !service.Busy(svc) {
			return true
		}
		app.Event.Emit(eventStillBusy)
		return false
	}
	app = application.New(application.Options{
		Name:           appName,
		Services:       []application.Service{application.NewService(svc)},
		ShouldQuit:     mayClose,
		Assets:         application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: singleInstance(stores),
		Mac:            application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Menu.SetApplicationMenu(newMenu(app))
	title := appName
	if !stores.Live() {
		title += " — test copies"
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                      title,
		Width:                      1120,
		Height:                     720,
		MinWidth:                   900,
		MinHeight:                  520,
		URL:                        "/",
		DefaultContextMenuDisabled: true,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBarHiddenInset,
		},
	})
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !mayClose() {
			e.Cancel()
		}
	})
	return app.Run()
}

// singleInstance keeps a second window away from the same stores. A window on
// test copies can run next to the real one.
func singleInstance(stores prune.Stores) *application.SingleInstanceOptions {
	id := bundleID
	if !stores.Live() {
		id += ".copies"
	}
	return &application.SingleInstanceOptions{UniqueID: id}
}
