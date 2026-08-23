// Command SephiriaSaveManager is a WebView2 window (Wails v2 + Svelte)
// over the backend in internal/: snapshot, restore and edit Sephiria save
// data, with global hotkeys and a tray icon so it works while the game
// is fullscreen.
package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

const windowTitle = "Sephiria Save Manager"

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     windowTitle,
		Width:     1280,
		Height:    860,
		MinWidth:  980,
		MinHeight: 640,
		Frameless: true,
		// Closing the window hides it: hotkeys and the tray stay live.
		// Quitting is a deliberate act via the tray menu or Settings.
		HideWindowOnClose: true,
		BackgroundColour:  &options.RGBA{R: 16, G: 22, B: 15, A: 1},
		AssetServer: &assetserver.Options{
			Assets: assets,
			// Falls back to the runtime-imported assets directory (icon
			// PNGs) for any GET request the embedded frontend bundle
			// doesn't have, e.g. /assets/items/1234.png.
			Handler: assetsFileHandler(),
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "SephiriaSaveManager-8c4e1f52",
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
