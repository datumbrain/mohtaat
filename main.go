package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

// appIcon is shown in the native About dialog.
//
//go:embed build/appicon.png
var appIcon []byte

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title: "Mohtaat",
		// The report reads best at about 1100px of content. Below the minimum
		// the overview's two panels and a finding's details no longer fit side
		// by side; above the maximum the content would only gain empty margins.
		Width:     1180,
		Height:    780,
		MinWidth:  900,
		MinHeight: 620,
		MaxWidth:  1720,
		MaxHeight: 1400,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// The paper colour from style.css, so the window never flashes white
		// before the frontend paints.
		BackgroundColour: &options.RGBA{R: 242, G: 235, B: 228, A: 1},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
		// The window draws its own top bar (frontend/src/lib/TopBar.svelte), so
		// the titlebar is hidden and the content runs full-height under it.
		// macOS still owns the traffic lights and insets them itself; the top
		// bar reserves the room they land in (--traffic in style.css) and
		// carries --wails-draggable so the window still drags by its chrome.
		Mac: &mac.Options{
			TitleBar:            mac.TitleBarHiddenInset(),
			WindowIsTranslucent: false,
			About: &mac.AboutInfo{
				Title: "Mohtaat",
				Message: version + "\n" +
					"Read-only macOS security audit. Changes nothing, sends nothing.\n\n" +
					"Powered by Datum Brain\ndatumbrain.com",
				Icon: appIcon,
			},
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
