//go:build windows

package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"syscall"
	"time"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 在窗口左上角那个图标点开的系统菜单里，最上面加一项「设置…」。
// 点击后向界面发 menu:openSettings 事件，由前端打开设置面板。

const (
	wmSysCommand = 0x0112
	wmSetIcon    = 0x0080
	iconSmall    = 0
	iconBig      = 1
	gwOwner      = 4

	mfString     = 0x0000
	mfByPosition = 0x0400
	mfSeparator  = 0x0800

	menuIDSettings = 0x1010 // 自定义命令，避开 0xF000+ 的系统项
	// WM_SYSCOMMAND 会屏蔽 wParam 低 4 位，所以两个命令号必须隔开 16 以上
	menuIDAbout    = 0x1020
	menuIDFollow   = 0x1030 // 关注我（公众号 / 小红书 / 抖音 合并页）
	menuIDPlugins  = 0x1060
	menuIDMobile   = 0x1070 // 手机 App（Android）连接
	menuIDLicense  = 0x1080 // 离线授权
	menuIDDownload = 0x1090 // 下载器
	menuIDJunk     = 0x10A0 // 垃圾清理
)

// GWLP_WNDPROC = -4，用补码表示，避免常量溢出
var gwlpWndProc = ^uintptr(3)

var (
	user32dll  = syscall.NewLazyDLL("user32.dll")
	shell32dll = syscall.NewLazyDLL("shell32.dll")

	procEnumWindows              = user32dll.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32dll.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32dll.NewProc("IsWindowVisible")
	procGetWindow                = user32dll.NewProc("GetWindow")
	procGetWindowTextLengthW     = user32dll.NewProc("GetWindowTextLengthW")
	procGetSystemMenu            = user32dll.NewProc("GetSystemMenu")
	procInsertMenuW              = user32dll.NewProc("InsertMenuW")
	procSetWindowLongPtrW        = user32dll.NewProc("SetWindowLongPtrW")
	procCallWindowProcW          = user32dll.NewProc("CallWindowProcW")
	procExtractIconExW           = shell32dll.NewProc("ExtractIconExW")
	procSendMessageW             = user32dll.NewProc("SendMessageW")
	procPostMessageW             = user32dll.NewProc("PostMessageW")
	procIsWindow                 = user32dll.NewProc("IsWindow")
	procSetWindowTextW           = user32dll.NewProc("SetWindowTextW")

	// 窗口图标句柄：交给窗口持有，进程退出前一概不释放（提前 DestroyIcon 会让标题栏图标变空白）
	winIconBig   uintptr
	winIconSmall uintptr

	enumCallback  uintptr // 保活，避免回调被回收
	enumFound     uintptr // 回调写这里：每次查找前清零
	enumPID       uint32  // 回调读这里：要匹配的进程
	oldWndProc    uintptr
	wndProcCB     uintptr
	menuApp       *App
	menuInstalled bool
	mainHwnd      uintptr // 主窗口句柄，首次找到后一直复用
)

// 找出本进程的主窗口：可见、无 owner、有标题。
// 标题栏文字会被清空（1.43.0 起不再重复显示软件名），所以第一次找到后把它记下来，
// 之后直接复用——否则清空标题就再也认不出主窗口了。
func findMainWindow() uintptr {
	if mainHwnd != 0 {
		if ok, _, _ := procIsWindow.Call(mainHwnd); ok != 0 {
			return mainHwnd
		}
		mainHwnd = 0
	}
	enumFound = 0
	enumPID = uint32(os.Getpid())
	if enumCallback == 0 {
		// 回调只创建一次（Go 的回调槽不回收），所以它只能读写包级变量，
		// 不能捕获某一次调用的局部变量——否则第二次以后拿到的永远是旧值。
		enumCallback = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
			var wpid uint32
			procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
			if wpid != enumPID {
				return 1
			}
			if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
				return 1
			}
			if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner != 0 {
				return 1
			}
			if n, _, _ := procGetWindowTextLengthW.Call(hwnd); n == 0 {
				return 1
			}
			enumFound = hwnd
			return 0
		})
	}
	procEnumWindows.Call(enumCallback, 0)
	if enumFound != 0 {
		mainHwnd = enumFound
	}
	return enumFound
}

// 窗口过程：拦下「设置…」等自定义命令，其余原样交回
func appWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmSysCommand {
		switch wParam & 0xFFF0 {
		case menuIDSettings:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openSettings")
			}
			return 0
		case menuIDAbout:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openAbout")
			}
			return 0
		case menuIDPlugins:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openPlugins")
			}
			return 0
		case menuIDMobile:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openMobile")
			}
			return 0
		case menuIDLicense:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openLicense")
			}
			return 0
		case menuIDDownload:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openDownload")
			}
			return 0
		case menuIDJunk:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openJunk")
			}
			return 0
		case menuIDFollow:
			if menuApp != nil && menuApp.ctx != nil {
				wailsruntime.EventsEmit(menuApp.ctx, "menu:openFollow")
			}
			return 0
		}
	}
	r, _, _ := procCallWindowProcW.Call(oldWndProc, hwnd, msg, wParam, lParam)
	return r
}

// installAppMenu 成功返回 true（窗口还没建好时返回 false，调用方稍后重试）
func installAppMenu(a *App) bool {
	if menuInstalled {
		return true
	}
	hwnd := findMainWindow()
	if hwnd == 0 {
		return false
	}
	// 标题栏 / 任务栏图标：Wails 不一定跟着 exe 资源走，这里直接取 exe 自己的图标设上去
	applyWindowIcon(hwnd)

	hmenu, _, _ := procGetSystemMenu.Call(hwnd, 0)
	if hmenu == 0 {
		return false
	}

	label, err := syscall.UTF16PtrFromString("设置")
	if err != nil {
		return false
	}
	licenseLabel, err := syscall.UTF16PtrFromString("授权")
	if err != nil {
		return false
	}
	mobileLabel, err := syscall.UTF16PtrFromString("手机APP")
	if err != nil {
		return false
	}
	pluginsLabel, err := syscall.UTF16PtrFromString("插件")
	if err != nil {
		return false
	}
	downloadLabel, err := syscall.UTF16PtrFromString("下载器")
	if err != nil {
		return false
	}
	junkLabel, err := syscall.UTF16PtrFromString("垃圾清理")
	if err != nil {
		return false
	}
	aboutLabel, err := syscall.UTF16PtrFromString("关于")
	if err != nil {
		return false
	}
	followLabel, err := syscall.UTF16PtrFromString("关注我")
	if err != nil {
		return false
	}
	// 顺序（和右键菜单一致，不带省略号）：设置 / 授权 / 手机APP / 插件 / 下载器 / 垃圾清理 / 关于 / 关注我 / ── / 系统原有项
	// （还原 / 移动 / 大小 / 最小化 / 最大化 / ── / 关闭，一律保留不动）
	procInsertMenuW.Call(hmenu, 0, uintptr(mfByPosition|mfString), menuIDSettings, uintptr(unsafe.Pointer(label)))
	procInsertMenuW.Call(hmenu, 1, uintptr(mfByPosition|mfString), menuIDLicense, uintptr(unsafe.Pointer(licenseLabel)))
	procInsertMenuW.Call(hmenu, 2, uintptr(mfByPosition|mfString), menuIDMobile, uintptr(unsafe.Pointer(mobileLabel)))
	procInsertMenuW.Call(hmenu, 3, uintptr(mfByPosition|mfString), menuIDPlugins, uintptr(unsafe.Pointer(pluginsLabel)))
	procInsertMenuW.Call(hmenu, 4, uintptr(mfByPosition|mfString), menuIDDownload, uintptr(unsafe.Pointer(downloadLabel)))
	procInsertMenuW.Call(hmenu, 5, uintptr(mfByPosition|mfString), menuIDJunk, uintptr(unsafe.Pointer(junkLabel)))
	procInsertMenuW.Call(hmenu, 6, uintptr(mfByPosition|mfString), menuIDAbout, uintptr(unsafe.Pointer(aboutLabel)))
	procInsertMenuW.Call(hmenu, 7, uintptr(mfByPosition|mfString), menuIDFollow, uintptr(unsafe.Pointer(followLabel)))
	procInsertMenuW.Call(hmenu, 8, uintptr(mfByPosition|mfSeparator), 0, 0)

	menuApp = a
	if wndProcCB == 0 {
		wndProcCB = syscall.NewCallback(appWndProc)
	}
	prev, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, wndProcCB)
	if prev == 0 {
		log.Printf("系统菜单：窗口过程替换失败（菜单项已加，点它可能没有反应）")
		return true
	}
	oldWndProc = prev
	menuInstalled = true
	return true
}

// 窗口原生菜单里那几项（还原 / 移动 / 大小 / 最小化 / 最大化 / 关闭），
// 界面的右键菜单也要能用同一套，所以走同一个入口：直接给窗口投 WM_SYSCOMMAND。
const (
	scSize     = 0xF000
	scMove     = 0xF010
	scMinimize = 0xF020
	scMaximize = 0xF030
	scClose    = 0xF060
	scRestore  = 0xF120
)

// WindowCommand 供前端菜单调用：restore / move / size / minimize / maximize / close
func (a *App) WindowCommand(action string) error {
	hwnd := findMainWindow()
	if hwnd == 0 {
		return errors.New("还没找到主窗口")
	}
	var cmd uintptr
	switch action {
	case "restore":
		cmd = scRestore
	case "move":
		cmd = scMove
	case "size":
		cmd = scSize
	case "minimize":
		cmd = scMinimize
	case "maximize":
		cmd = scMaximize
	case "close":
		cmd = scClose
	default:
		return fmt.Errorf("不支持的窗口操作：%s", action)
	}
	// 用 PostMessage 而不是 SendMessage：SC_MOVE / SC_SIZE 会让处理方进入系统的
	// 移动 / 缩放循环，SendMessage 会把我们的调用线程一起卡在里面。
	procPostMessageW.Call(hwnd, wmSysCommand, cmd, 0)
	return nil
}

// applyWindowIcon 把 exe 文件里的第一个图标设成窗口图标（标题栏左上角 + 任务栏）。
// 这样界面看到的图标和资源管理器里看到的图标必定是同一张。
func applyWindowIcon(hwnd uintptr) {
	// LazyProc.Call 在找不到导出函数时会直接 panic，先探一下，缺了就当没这回事
	if err := procExtractIconExW.Find(); err != nil {
		log.Printf("标题栏图标：ExtractIconExW 不可用（%v）", err)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	p, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return
	}
	var big, small uintptr
	n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&big)), uintptr(unsafe.Pointer(&small)), 1)
	if n == 0 {
		return
	}
	if big != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconBig, big)
		winIconBig = big
	}
	// 小图标（ICON_SMALL）就是标题栏左上角那个：1.43.0 起故意不设，
	// 因为左侧栏顶部已经有 logo + 软件名，标题栏再来一份是冗余。
	// 任务栏 / Alt+Tab 用的大图标照旧设置，所以任务栏看起来没变化。
	_ = small
}

// clearWindowTitle 清掉标题栏上的软件名和图标——左侧栏顶部已经有 logo + 名字 + 版本，
// 标题栏再写一遍是重复。任务栏按钮文字会退回用 exe 文件名（也还是「只为你管理」）。
func clearWindowTitle(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	empty, err := syscall.UTF16PtrFromString("")
	if err != nil {
		return
	}
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(empty)))
	// 图标：标题栏画的是 ICON_SMALL，清成 0 之后 Windows 会回退到 ICON_BIG；
	// 两个都清掉，标题栏就不画图标了（任务栏用的是 exe 自己的图标，不受影响）。
	procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, 0)
	procSendMessageW.Call(hwnd, wmSetIcon, iconBig, 0)
}

// setupSystemMenu 界面加载完（domReady）时窗口一定已经建好，这时挂菜单最稳；
// 万一拿到窗口慢，就在后台重试几次。
func (a *App) setupSystemMenu() {
	go func() {
		// 这里全是 Win32 直接调用，出任何意外都不该把主程序带崩
		defer func() {
			if r := recover(); r != nil {
				log.Printf("系统菜单：安装失败 %v", r)
			}
		}()
		for i := 0; i < 30; i++ {
			if installAppMenu(a) {
				// 菜单装好之后再清标题：findMainWindow 靠标题找窗口，
				// 先清会找不到（现在有 mainHwnd 缓存兜底，但顺序清楚点更稳）
				clearWindowTitle(findMainWindow())
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		log.Printf("系统菜单：没找到主窗口，设置菜单项未添加")
	}()
}
