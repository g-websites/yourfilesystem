//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

// hideWindow 起控制台子进程时既隐藏窗口、也不要它自己建控制台。
// 主程序是 GUI 进程，没有控制台；不这么设的话，控制台类工具（ffmpeg / tar / netsh）
// 会自己弹一个黑框闪一下。
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	// CREATE_NO_WINDOW：控制台程序也根本不创建控制台窗口
	cmd.SysProcAttr.CreationFlags |= 0x08000000
}

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	shell32        = syscall.NewLazyDLL("shell32.dll")
	procShellExec  = shell32.NewProc("ShellExecuteW")
	procMultiByteT = kernel32.NewProc("MultiByteToWideChar")
)

const cpACP = 0 // 系统 ANSI 代码页（简体中文 Windows 上就是 GBK）

// decodeANSI 把非 UTF-8 文本按系统本地编码解码（中文 Windows 下即 GBK/GB18030）。
func decodeANSI(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	n, _, _ := procMultiByteT.Call(cpACP, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if n == 0 || n > 1<<22 {
		return string(b)
	}
	buf := make([]uint16, n)
	procMultiByteT.Call(cpACP, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

// decodeOutput 解码外部命令的输出：本身是合法 UTF-8 就原样用
// （新版 Windows 上 netsh 等工具已经改用 UTF-8 输出），否则按系统 ANSI 代码页解。
func decodeOutput(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return decodeANSI(b)
}

// shellOpen 用系统 shell 打开文件或文件夹（等同双击），会激活目标窗口。
// 返回 false 表示 shell 拒绝（例如没有关联程序）。
func shellOpen(target string) bool {
	if target == "" {
		return false
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return false
	}
	file, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return false
	}
	ret, _, _ := procShellExec.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
	return ret > 32 // ShellExecute 约定：>32 表示成功
}

func openPath(p string) error {
	if shellOpen(p) {
		return nil
	}
	// 退回 cmd start（老机器上偶发 shell 调用失败时用）
	cmd := exec.Command("cmd", "/c", "start", "", p)
	hideWindow(cmd)
	return cmd.Start()
}

// shellOpenAs 用 shell 的 "openas" 动词，弹出 Windows 的「打开方式」选择框，
// 由用户自己挑一个已安装的程序来打开这个文件（不再走默认关联）。
func shellOpenAs(target string) bool {
	if target == "" {
		return false
	}
	verb, err := syscall.UTF16PtrFromString("openas")
	if err != nil {
		return false
	}
	file, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return false
	}
	ret, _, _ := procShellExec.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
	return ret > 32
}

// shellStart 通过 shell 启动一个带参数的程序（等同于在资源管理器里双击它再传参）。
//
// 不能用 exec.Command 启动 OpenWith.exe / rundll32：那样拿到的 STARTUPINFO 会让
// 它把对话框创建在屏幕外（窗口 rect = -32000,-32000），用户看到的就是"点了没反应"。
// 走 ShellExecuteW 交给 shell 决定显示方式，窗口才会正常出现在屏幕中央。
func shellStart(exe, params string) bool {
	if exe == "" {
		return false
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return false
	}
	f, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return false
	}
	var p uintptr
	if params != "" {
		pp, err := syscall.UTF16PtrFromString(params)
		if err != nil {
			return false
		}
		p = uintptr(unsafe.Pointer(pp))
	}
	ret, _, _ := procShellExec.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(f)),
		p,
		0,
		1, // SW_SHOWNORMAL
	)
	return ret > 32
}

// openWithDialog 弹「打开方式」窗口让用户选程序。
//
// 只用 shell 的 openas 不够：部分文件上它会直接失败（SE_ERR_NOASSOC=31，
// 典型是默认程序为 UWP 应用、或扩展名只有 ProgID 没有普通关联），此时什么都不弹。
// 所以按 OpenWith.exe → openas → rundll32 依次兜底，且都必须以正常窗口启动，
// 否则对话框会被隐藏或放到屏幕外，用户看到的就是"点了没反应"。
func openWithDialog(p string) error {
	if p == "" {
		return errors.New("路径无效")
	}
	if _, err := os.Stat(p); err != nil {
		return errors.New("磁盘上的文件已不存在")
	}
	quoted := `"` + p + `"`
	// Windows 自带的「打开方式」程序，最稳，任何扩展名都能弹出来
	if exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenWith.exe"); exe != "" {
		if _, err := os.Stat(exe); err == nil {
			if shellStart(exe, quoted) {
				return nil
			}
		}
	}
	if shellOpenAs(p) {
		return nil
	}
	if shellStart("rundll32.exe", "shell32.dll,OpenAs_RunDLL "+quoted) {
		return nil
	}
	return errors.New("没能打开「打开方式」窗口")
}

// shellRunAs 用「以管理员身份运行」启动一个程序（会弹 UAC 授权窗）。
// 用来执行需要提权的操作，比如给自己加防火墙放行规则。
func shellRunAs(file, params string) error {
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	f, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	p, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	ret, _, _ := procShellExec.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(p)),
		0,
		0, // SW_HIDE：cmd 窗口不闪
	)
	if ret <= 32 {
		// 5 = 用户点了「否」，其它值多为系统限制
		return errors.New("用户取消了授权，或系统不允许提权")
	}
	return nil
}

// dirCommandLine 拼出"用资源管理器打开某个文件夹"的原始命令行。
//
// explorer.exe 不按标准 argv 规则切分参数：交给 exec.Command 自动转义时，
// 含空格的路径会被包成 "/select,C:\a b" 这种形式而静默失效；这里直接给出
// 带引号的完整路径，中文、空格、逗号都能正常打开。
func dirCommandLine(dir string) string {
	clean := strings.ReplaceAll(filepath.Clean(dir), `"`, "")
	return `explorer.exe "` + clean + `"`
}

// revealPath 打开文件所在的文件夹（跳到那一层，文件就在里面）。
// 传目录时直接打开该目录。优先走系统 shell，失败再用 explorer 命令行兜底。
func revealPath(p string) error {
	clean := filepath.Clean(p)
	if clean == "" || clean == "." {
		return errors.New("路径无效")
	}
	dir := filepath.Dir(clean)
	if st, err := os.Stat(clean); err == nil && st.IsDir() {
		dir = clean
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return errors.New("所在文件夹不存在，可能已被移动或删除")
	}
	if shellOpen(dir) {
		return nil
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:    dirCommandLine(dir),
		HideWindow: true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}
