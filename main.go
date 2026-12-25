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
	// 数据默认放在软件所在目录；老版本存在 %APPDATA% 里的数据，升级后第一次启动搬过来
	adoptLegacyData()
	app := NewApp(assets)

	// 启动窗口尺寸：有上次保存的窗口记录就沿用上次的宽高；没有则按逻辑屏幕的 80% × 80%
	winW, winH, minW, minH := app.prepareWindowOptions()
	err := wails.Run(&options.App{
		Title:            "只为你管理",
		Width:            winW,
		Height:           winH,
		MinWidth:         minW,
		MinHeight:        minH,
		DisableResize:    false,
		Frameless:        false,
		BackgroundColour: &options.RGBA{R: 244, G: 245, B: 247, A: 255},
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: &assetHandler{app: app},
		},
		OnStartup:     app.startup,
		OnDomReady:    app.domReady,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.onBeforeClose,
		Bind:          []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			// 标题栏不再重复放图标和软件名（左侧栏顶部已经有了），
			// 图标由 sysmenu_windows.go 只往「大图标 / 任务栏」那份上设
			DisableWindowIcon:   true,
			WebviewUserDataPath: app.webviewDir(),

			// 界面按 100% 排的，一旦被缩放过就再也对不齐：
			// 关掉 WebView2 的缩放控制（Ctrl+滚轮 / 菜单缩放）与捏合缩放（触控板、触屏双指）。
			// 前端还有一层 wheel / touchmove / Ctrl+± 兜底拦截。
			IsZoomControlEnabled: false,
			ZoomFactor:           1.0,
			DisablePinchZoom:     true,
		},
	})
	if err != nil {
		os.WriteFile("只为你管理-startup-error.log", []byte(err.Error()), 0o644)
		panic(err)
	}
}
