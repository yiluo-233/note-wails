package main

import (
	"embed"
	"log"

	"note-wails/internal"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatalf("初始化应用失败: %v", err)
	}

	windowState := internal.LoadWindowState(app.dataDir)
	startState := options.Normal
	if windowState.Maximized {
		startState = options.Maximised
	}

	err = wails.Run(&options.App{
		Title:            "note",
		Width:            windowState.Width,
		Height:           windowState.Height,
		MinWidth:         400,
		MinHeight:        300,
		WindowStartState: startState,
		Frameless:        true,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: app.covers.Handler(),
		},
		BackgroundColour: &options.RGBA{R: 32, G: 35, B: 42, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		Bind: []any{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.SystemDefault,
		},
	})
	if err != nil {
		log.Fatalf("启动窗口失败: %v", err)
	}
}
