// 授权码生成工具（桌面版，Wails）。
//
// 给内部发授权的人用：选软件 → 选有效期 → 填用户发来的机器码 → 用私钥签出授权码。
package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "授权码生成工具",
		Width:            800,
		Height:           880,
		MinWidth:         680,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 244, G: 245, B: 247, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind:      []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			IsZoomControlEnabled: false,
			ZoomFactor:           1.0,
			DisablePinchZoom:     true,
		},
	})
	if err != nil {
		os.WriteFile("授权码生成工具-startup-error.log", []byte(err.Error()), 0o644)
		panic(err)
	}
}
