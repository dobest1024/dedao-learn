package main

import (
	"log"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"dedao-learn/frontend"
)

func main() {
	app := NewApp()
	apiHandler := app.Handler()

	wailsApp := application.New(application.Options{
		Name:        "DedaoSip",
		Description: "细品得到个人课程深度学习与知识内化工作台",
		Services: []application.Service{
			application.NewService(app),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontend.DistFS()),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						apiHandler.ServeHTTP(w, r)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{},
	})

	win := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "细品得到",
		Width:            1360,
		Height:           860,
		MinWidth:         1080,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(250, 249, 245),
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
		Windows: application.WindowsWindow{
			Theme: application.Light,
		},
	})
	app.SetApplication(wailsApp, win)

	if err := wailsApp.Run(); err != nil {
		log.Fatalf("运行 Wails 应用失败: %v", err)
	}
}
