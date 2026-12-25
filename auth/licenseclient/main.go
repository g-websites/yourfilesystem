// 软件授权工具（桌面版，Wails）——模拟「一个需要授权的软件」这一侧。
//
// 输入软件标识 → 自动算出本机机器码（主板序列号 + 硬盘序列号 + 软件标识）→
// 粘贴用户拿到的授权码 → 用内置公钥验证，通过后显示授权开始时间与有效期截止时间。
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
		Title:            "软件授权工具",
		Width:            820,
		Height:           940,
		MinWidth:         680,
		MinHeight:        680,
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
		os.WriteFile("软件授权工具-startup-error.log", []byte(err.Error()), 0o644)
		panic(err)
	}
}
