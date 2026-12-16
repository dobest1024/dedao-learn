package main

import (
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"dedao-learn/frontend"
)

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "细品得到",
		Width:            1360,
		Height:           860,
		MinWidth:         1080,
		MinHeight:        700,
		BackgroundColour: &options.RGBA{R: 250, G: 249, B: 245, A: 255},
		AssetServer: &assetserver.Options{
			Assets:  frontend.DistFS(),
			Handler: app.Handler(),
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
			About: &mac.AboutInfo{
				Title:   "细品得到 (DedaoSip)",
				Message: "把买过的得到课程真正学进去、划下来、再遇见。",
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Light,
		},
	})
	if err != nil {
		log.Fatalf("运行 Wails 应用失败: %v", err)
	}
}
