//go:build desktop

package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{}
	err := wails.Run(&options.App{
		Title: "MQScope", Width: 1280, Height: 820, MinWidth: 960, MinHeight: 640,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: options.NewRGB(247, 248, 250),
		Bind:             []interface{}{app},
		OnShutdown:       func(_ context.Context) { app.Stop() },
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not start the desktop window:", err)
		os.Exit(1)
	}
}
