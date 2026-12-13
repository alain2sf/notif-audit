// Command gui is the macOS window of notif-audit.
//
// For now it only proves the technical base: the window style, the bindings,
// the shared packages and Full Disk Access.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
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
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	assets, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name:           appName,
		Services:       []application.Service{application.NewService(&Service{home: home})},
		Assets:         application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: bundleID},
		Mac:            application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     appName,
		Width:     1080,
		Height:    680,
		MinWidth:  860,
		MinHeight: 480,
		URL:       "/",
		Mac: application.MacWindow{
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 50,
		},
	})
	return app.Run()
}
