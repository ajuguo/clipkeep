package main

import (
	"embed"
	"log"
	"os"

	appcfg "clipkeeper/internal/app"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed frontend/src/index.html frontend/src/main.js frontend/src/styles.css frontend/src/assets/PressStart2P.ttf
var assets embed.FS

func main() {
	logger := log.New(os.Stdout, "[clipkeeper] ", log.LstdFlags|log.Lmsgprefix)

	cfg, err := appcfg.LoadConfig()
	if err != nil {
		logger.Fatalf("load config: %v", err)
	}

	app, err := NewDesktopApp(cfg, logger)
	if err != nil {
		logger.Fatalf("create desktop app: %v", err)
	}
	registerTray(app)

	err = wails.Run(&options.App{
		Title:            "ClipKeeper",
		Width:            1120,
		Height:           760,
		MinWidth:         960,
		MinHeight:        680,
		DisableResize:    false,
		WindowStartState: options.Normal,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 18, G: 22, B: 14, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		logger.Fatalf("run wails app: %v", err)
	}
}
