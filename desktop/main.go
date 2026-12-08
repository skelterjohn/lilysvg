package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// This is a thin GUI shell, not a reimplementation: it spawns the existing
// lilysvg server binary as a child process, points a native window's
// AssetServer.Handler at it via reverse proxy, and binds one extra Go
// method (App.SelectLyFile) that a plain browser tab could never have -
// a real native file dialog, since the browser File API never exposes a
// selected/dropped file's absolute disk path. Everything else (the actual
// UI, the open/close/build logic) is unchanged and still served by the
// same server the browser-based workflow uses.
//
// The actual server-spawning happens in server_launch.go, gated out under
// the "bindings" build tag (see that file for why).
func main() {
	cmd, handler, err := setupServer()
	if err != nil {
		log.Fatal(err)
	}

	app := NewApp()

	err = wails.Run(&options.App{
		Title:  "lilysvg",
		Width:  1100,
		Height: 850,
		AssetServer: &assetserver.Options{
			Handler: handler,
		},
		OnStartup: app.startup,
		OnShutdown: func(ctx context.Context) {
			if cmd != nil && cmd.Process != nil {
				cmd.Process.Kill()
			}
		},
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
