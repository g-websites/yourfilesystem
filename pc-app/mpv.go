package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

// 内置播放器（mpv）。
//
// 视频/音频预览一律交给随包的 mpv.exe，不依赖系统默认播放器：
// Windows 自带播放器对 HEVC/AV1/部分封装经常直接报"不支持此格式"，
// 而 mpv 自带 ffmpeg 解码器，能放的格式基本都放得出来。

// 说明：缓存放 App 字段（mu/path/ver），避免多个实例（测试、多窗口）互相污染。

// openPathFn 把文件交给系统默认关联程序打开（没有 mpv 时的退路）。
// 抽成变量只为了单测能替换掉——否则跑测试会真的弹出播放器窗口。
var openPathFn = openPath

// findMpv 找一个**真能跑**的 mpv.exe（跑一次 --version 读出版本号才算），找到后缓存。
//
// 1.57.0 起的顺序（见 toolCandidates）：插件目录 → 设置/环境变量（MPV_HOME、MPV_EXE）
// → PATH → 常见安装位置。每一档都验证，跑不起来就继续往下找，绝不把一个
// 「文件在、一跑就退」的坏 exe 当成可用的。
func (a *App) findMpv() string {
	a.mpvMu.Lock()
	cached := a.mpvPath
	a.mpvMu.Unlock()
	if cached != "" {
		if st, err := os.Stat(cached); err == nil && !st.IsDir() {
			return cached
		}
		a.mpvMu.Lock()
		a.mpvPath, a.mpvVer = "", ""
		a.mpvMu.Unlock()
	}

	p := a.resolveTool(pluginMpv)
	a.mpvMu.Lock()
	a.mpvPath = p
	a.mpvMu.Unlock()
	return p
}

func (a *App) mpvVersion() string {
	p := a.findMpv()
	if p == "" {
		return ""
	}
	a.mpvMu.Lock()
	if a.mpvVer != "" {
		v := a.mpvVer
		a.mpvMu.Unlock()
		return v
	}
	a.mpvMu.Unlock()
	// 找 mpv 的时候已经真跑过一次 --version 了，这里直接吃缓存（通常不再起进程）
	v := a.pluginVersion(p)
	a.mpvMu.Lock()
	a.mpvVer = v
	a.mpvMu.Unlock()
	return v
}

// GetPlayerInfo 给前端显示"内置播放器是否就绪"。
func (a *App) GetPlayerInfo() map[string]interface{} {
	p := a.findMpv()
	return map[string]interface{}{
		"found":   p != "",
		"path":    p,
		"version": a.mpvVersion(),
		"player":  "mpv",
	}
}

// PlayVideo 播放视频/音频文件（独立播放窗口）。
//
// 优先用内置 mpv；这台机器上没有 mpv 时**直接交给系统默认播放器**，
// 不再弹「请先安装插件 / 请点这里用系统播放器」让用户再点一次——
// 能播就先播，格式兼容性差一点也好过点了没反应。
// 返回实际用的播放器："mpv" 或 "system"，界面据此说清到底是哪个在放。
//
// 预览时会自动调用它，所以用 mpv 时必须保证「一次只留一个播放器窗口」：
// 同一个文件重复请求（翻页回到同一个、双击又点一次）直接忽略；
// 换成另一个文件时先把上一个我们起的窗口关掉，再开新的，避免越点越多。
func (a *App) PlayVideo(id int64) (string, error) {
	var p, name string
	if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&p, &name); err != nil {
		return "", errors.New("文件记录不存在")
	}
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("磁盘上的文件已不存在")
	}

	mpv := a.findMpv()
	if mpv == "" {
		// 没有插件：走系统默认关联程序（等同在资源管理器里双击这个文件）。
		// 系统播放器不是我们起的子进程，所以不记 playerCmd —— StopVideo 不该去杀别人的进程。
		if err := openPathFn(p); err != nil {
			return "", fmt.Errorf("没找到 mpv 播放器，也没能用系统播放器打开（%v）；可以在文件上右键用「打开方式」指定一个播放器", err)
		}
		log.Printf("mpv: id=%d 没装 mpv 插件，改用系统默认播放器打开 %s", id, p)
		a.playerMu.Lock()
		a.playerCmd, a.playerID = nil, 0
		a.playerMu.Unlock()
		return "system", nil
	}

	// 整段放在锁里：双击时前端可能连发两次请求，检查 + 启动必须原子，
	// 否则两个请求都看到「还没在播」，就会各开一个窗口。
	a.playerMu.Lock()
	defer a.playerMu.Unlock()
	if a.playerCmd != nil {
		if a.playerID == id {
			// 这个文件已经在这个窗口里播了，别再开一个
			return "mpv", nil
		}
		// 关掉上一个我们起的播放器（用户可能已经自己关了，杀掉失败无所谓）
		_ = a.playerCmd.Process.Kill()
		a.playerCmd = nil
		a.playerID = 0
	}

	// 直接交给随包的内置 mpv（自带 OSC 控件条）。
	// goPlayer（自绘控件版）已暂停研发：大文件播放时界面线程容易被 WebView2
	// 的 GPU 合成拖住而「未响应」，这里退回 mpv 原生窗口，稳定优先。
	args := []string{
		"--force-window=yes",
		"--keep-open=yes",
		"--osc=yes",
		"--hwdec=auto-safe",
		// 音量：默认上限只有 130%，放宽到 150%；OSD 提示留久一点，滚轮/快捷键调音量时看得清
		"--volume-max=150",
		"--osd-duration=2000",
		// 控制条按窗口大小略微放大，右下角的音量喇叭更好点、滑杆更好拖
		"--script-opts=osc-scalewindowed=1.15,osc-scalefullscreen=1.2",
		// 起播时用两秒 OSD 讲一下怎么调音量（滚轮），比让用户自己猜省事
		"--osd-playing-msg=滚轮上下调音量 · 空格暂停 · Shift+滚轮快进",
	}
	// 随包的按键补充：把鼠标滚轮改成调音量（详见 runtime\mpv\input.conf）
	if _, err := os.Stat(filepath.Join(filepath.Dir(mpv), "input.conf")); err == nil {
		args = append(args, "--input-conf="+filepath.Join(filepath.Dir(mpv), "input.conf"))
	}
	args = append(args,
		"--title="+name,
		"--",
		p,
	)
	cmd := exec.Command(mpv, args...)
	cmd.Dir = filepath.Dir(mpv)
	if err := cmd.Start(); err != nil {
		log.Printf("mpv: id=%d 启动失败 %v", id, err)
		// 插件在但起不来（缺 dll、被杀软拦），别再让用户干瞪眼：退回系统播放器
		if err2 := openPathFn(p); err2 == nil {
			log.Printf("mpv: id=%d 内置播放器起不来，已改用系统默认播放器", id)
			a.playerCmd, a.playerID = nil, 0
			return "system", nil
		}
		return "", fmt.Errorf("启动内置播放器失败：%v", err)
	}
	a.playerCmd, a.playerID = cmd, id
	log.Printf("mpv: id=%d 用内置播放器播放 %s", id, p)
	go func() {
		_ = cmd.Wait()
		a.playerMu.Lock()
		if a.playerCmd == cmd {
			a.playerCmd, a.playerID = nil, 0
		}
		a.playerMu.Unlock()
	}()
	return "mpv", nil
}

// StopVideo 关闭由本程序启动的内置播放器窗口（用户在预览里点「停止播放」时用）。
func (a *App) StopVideo() {
	a.playerMu.Lock()
	cmd := a.playerCmd
	a.playerCmd, a.playerID = nil, 0
	a.playerMu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
