package main

// 插件：音视频预览用的 mpv、缩略图/转码用的 ffmpeg。
//
// 两个都放在「程序目录\plugins」下面：
//
//	plugins\mpv\mpv.exe
//	plugins\ffmpeg\ffmpeg.exe
//
// 缺哪个就提示安装。装法：本地导入（选文件夹 / 选压缩包，zip / 7z 解压借 Windows 自带的 tar.exe）。
// 面板提供「官网下载页」链接和「复制直链到迅雷」，用户自行到官网下载构建包后导入即可，
// 程序本身不在应用内下载。安装进度通过 plugin:progress 事件推给界面。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	pluginMpv    = "mpv"
	pluginFFmpeg = "ffmpeg"

	// 插件从哪来：装在程序目录 plugins 下，还是电脑上本来就有（PATH / 常见安装位置）
	pluginFromBundled = "bundled"
	pluginFromSystem  = "system"
)

// pluginSpec 一个插件的静态描述。
type pluginSpec struct {
	id   string
	name string
	desc string
	exe  string // 关键可执行文件名
	url  string // 下载直链（复制给迅雷等工具用）：直链，或 mpv 那种「GitHub 最新发布」接口
	api  bool   // url 是 GitHub Release API 时要现查资产再下
	home string // 官方下载页（浏览器打开，用户自己挑高速通道下载后再本地导入）
}

var pluginSpecs = []pluginSpec{
	{
		id:   pluginMpv,
		name: "mpv 播放器",
		desc: "音视频预览用的内置播放器，自带解码器，HEVC / AV1 / 特殊封装也能放。装在数据目录 plugins 下这份会优先于电脑上已有的版本。",
		exe:  "mpv.exe",
		url:  "https://api.github.com/repos/shinchiro/mpv-winbuild-cmake/releases/latest",
		api:  true,
		home: "https://github.com/shinchiro/mpv-winbuild-cmake/releases/latest",
	},
	{
		id:   pluginFFmpeg,
		name: "ffmpeg 工具",
		desc: "视频缩略图抽帧、HEIC / TIFF 照片转码用的命令行工具。装在数据目录 plugins 下这份会优先于电脑上已有的版本。",
		exe:  "ffmpeg.exe",
		url:  "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip",
		home: "https://github.com/BtbN/FFmpeg-Builds/releases/latest",
	},
}

func pluginSpecByID(id string) *pluginSpec {
	for i := range pluginSpecs {
		if pluginSpecs[i].id == id {
			return &pluginSpecs[i]
		}
	}
	return nil
}

// PluginStatus 给界面用的状态快照。
type PluginStatus struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Desc      string `json:"desc"`
	Dir       string `json:"dir"`
	Installed bool   `json:"installed"`
	Source    string `json:"source"` // bundled = 装在 plugins 下；system = 电脑上本来就装好了
	Path      string `json:"path"`
	Version   string `json:"version"`
	SizeBytes int64  `json:"sizeBytes"`
	Busy      bool   `json:"busy"`
	Percent   int    `json:"percent"`
	Phase     string `json:"phase"`
	Message   string `json:"message"`
	Error     string `json:"error"`
}

// pluginProgress 安装过程中的进度（只在内存里，重启即清）。
type pluginProgress struct {
	Busy    bool
	Percent int
	Phase   string
	Message string
	Error   string
}

// pluginsDir 插件根目录：放在**数据目录**下（和 app.db、thumbs 同一个地方），
// 这样插件跟着数据走，换数据目录时一起迁移，不会散落在程序安装目录里。
func (a *App) pluginsDir() string {
	if a.dataDir != "" {
		return filepath.Join(a.dataDir, "plugins")
	}
	// 数据目录还没准备好（极早期调用）时先退回程序目录
	return filepath.Join(a.exeDir(), "plugins")
}

// bundledPluginsDir 是安装包里随程序带的插件源（dist\plugins）。
// 首次启动会把它复制到数据目录，之后只认数据目录那一份。
func (a *App) bundledPluginsDir() string {
	return filepath.Join(a.exeDir(), "plugins")
}

func (a *App) pluginDir(id string) string {
	return filepath.Join(a.pluginsDir(), id)
}

// pluginExe 找插件里那个关键可执行文件。
// 顺序：数据目录的 plugins（正常安装位置）→ 程序目录的 plugins（随包源 / 还没搬过去时）
// → 老版本放在程序目录的 mpv\ 位置。
func (a *App) pluginExe(id string) string {
	spec := pluginSpecByID(id)
	if spec == nil {
		return ""
	}
	var cands []string
	for _, root := range []string{a.pluginsDir(), a.bundledPluginsDir()} {
		cands = append(cands,
			filepath.Join(root, id, spec.exe),
			filepath.Join(root, id, "bin", spec.exe),
			filepath.Join(root, spec.exe),
		)
	}
	if id == pluginMpv {
		exe := a.exeDir()
		cands = append(cands,
			filepath.Join(exe, "mpv", "mpv.exe"),
			filepath.Join(exe, "mpv.exe"),
		)
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// adoptBundledPlugins 把安装包里随带的 mpv / ffmpeg 搬到数据目录的 plugins 下，
// 只搬缺的那几个，已经有的不动（用户自己装过的优先）。
// 体积大（mpv 一百多 MB），所以放后台跑，搬完再通知界面刷新。
func (a *App) adoptBundledPlugins() {
	src0, dst0 := a.bundledPluginsDir(), a.pluginsDir()
	if samePath(src0, dst0) {
		return // 便携模式：数据目录就在程序目录里，无需搬
	}
	for _, spec := range pluginSpecs {
		src := filepath.Join(src0, spec.id)
		if st, err := os.Stat(src); err != nil || !st.IsDir() {
			continue
		}
		// 数据目录里已经有可用的就别覆盖
		if p := filepath.Join(dst0, spec.id, spec.exe); fileExists(p) {
			continue
		}
		if p := filepath.Join(dst0, spec.id, "bin", spec.exe); fileExists(p) {
			continue
		}
		dst := filepath.Join(dst0, spec.id)
		log.Printf("插件 %s：把随包的 %s 搬到数据目录 %s", spec.id, src, dst)
		// 先复制到旁边的临时目录，校验通过再改名过去 —— 中途断电/被杀也不会留下
		// 一份"看起来装了、其实缺文件"的插件。
		tmp := dst + ".ofy-adopt"
		_ = os.RemoveAll(tmp)
		if err := copyPluginTree(src, tmp); err != nil {
			log.Printf("插件 %s：搬运失败（不影响使用，仍可手动导入）%v", spec.id, err)
			_ = os.RemoveAll(tmp)
			continue
		}
		exeInTmp := findFileInTree(tmp, spec.exe)
		if exeInTmp == "" || verifyPE(exeInTmp) != nil {
			log.Printf("插件 %s：搬过来的文件不完整，放弃（下启动再试）", spec.id)
			_ = os.RemoveAll(tmp)
			continue
		}
		_ = os.RemoveAll(dst)
		if err := os.Rename(tmp, dst); err != nil {
			log.Printf("插件 %s：改名到 %s 失败：%v", spec.id, dst, err)
			_ = os.RemoveAll(tmp)
			continue
		}
		a.resetPluginCaches(spec.id)
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "plugin:changed", map[string]interface{}{"id": spec.id})
		}
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func (a *App) pluginVersion(path string) string {
	if path == "" {
		return ""
	}
	// 探测过程要起一次子进程，结果缓存下来：同一份 exe 只问一次，重装时会清缓存
	a.pluginMu.Lock()
	v, ok := a.pluginVer[path]
	a.pluginMu.Unlock()
	if ok {
		return v
	}
	v, _ = probePluginVersion(path)
	if v != "" {
		a.pluginMu.Lock()
		if a.pluginVer == nil {
			a.pluginVer = map[string]string{}
		}
		a.pluginVer[path] = v
		a.pluginMu.Unlock()
	}
	return v
}

// probePluginVersion 跑 `<exe> --version`（不行再试 `-version`，ffmpeg 只认单横线），
// 成功返回版本号第一行（已裁掉版权尾巴）。
func probePluginVersion(path string) (string, error) {
	if path == "" {
		return "", errors.New("路径为空")
	}
	var lastErr error
	// ffmpeg 只认单横线 -version，mpv 认 --version；按文件名决定先试哪个，
	// 免得每次都要先失败一次（多起一个进程）。
	argOrder := []string{"--version", "-version"}
	if strings.EqualFold(filepath.Base(path), "ffmpeg.exe") {
		argOrder = []string{"-version", "--version"}
	}
	for _, arg := range argOrder {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, path, arg)
		// 版本探测是控制台程序，不加这个启动时会闪一下黑框
		hideWindow(cmd)
		out, err := cmd.Output()
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		line := strings.SplitN(string(out), "\n", 2)[0]
		// 各家第一行后面都拖着一长串版权声明，只留版本号那一段
		if i := strings.Index(line, " Copyright"); i > 0 {
			line = line[:i]
		}
		// ffmpeg 的第一行是「ffmpeg version xxxx-full_build-www.gyan.dev」，
		// 后面那串构建信息对用户没意义，只留版本号本身
		if strings.HasPrefix(line, "ffmpeg version ") {
			rest := strings.TrimPrefix(line, "ffmpeg version ")
			if i := strings.Index(rest, " "); i > 0 {
				rest = rest[:i]
			}
			line = "ffmpeg " + strings.TrimSpace(rest)
		}
		line = strings.TrimPrefix(line, "mpv ")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 60 {
			line = line[:60] + "…"
		}
		return line, nil
	}
	if lastErr == nil {
		lastErr = errors.New("没读到版本号")
	}
	return "", lastErr
}

// pluginSize 统计插件目录占用。
func (a *App) pluginSize(id string) int64 {
	var total int64
	_ = filepath.Walk(a.pluginDir(id), func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

/* ---------------- 「真能跑」的 mpv / ffmpeg ---------------- */

// toolCandidates 按固定顺序列出候选路径，**顺序就是优先级**（1.57.0 起）：
//
//	① 我们自己的插件目录：数据目录\plugins → 程序目录\plugins → 老的 exe\mpv
//	② 设置里手动指定的 + 环境变量：
//	     mpv    → MPV_HOME（目录）/ MPV_EXE（文件）
//	     ffmpeg → FFMPEG_HOME（目录）/ FFMPEG_EXE / FFMPEG_PATH（文件）
//	③ PATH
//	④ 常见安装位置（D:\newsoft、Program Files、WinGet、scoop …）
//
// ① 排在环境变量之前：插件面板里装的那份优先于系统里已有的那份。
// 这只是「候选」，能不能用由 resolveTool 真跑一次版本来裁决。
func (a *App) toolCandidates(id string) []string {
	spec := pluginSpecByID(id)
	if spec == nil {
		return nil
	}
	out := make([]string, 0, 20)
	add := func(p string) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	addDir := func(dir string, names ...string) {
		if dir = strings.TrimSpace(dir); dir == "" {
			return
		}
		for _, n := range names {
			add(filepath.Join(dir, n))
		}
	}

	// ① 插件目录（自己装的、随包的、老版本放的位置）
	for _, root := range []string{a.pluginsDir(), a.bundledPluginsDir()} {
		add(filepath.Join(root, id, spec.exe))
		add(filepath.Join(root, id, "bin", spec.exe))
		add(filepath.Join(root, spec.exe))
	}
	if id == pluginMpv {
		exe := a.exeDir()
		add(filepath.Join(exe, "mpv", "mpv.exe"))
		add(filepath.Join(exe, "mpv.exe"))
	}

	// ② 设置里指定的 + 环境变量
	switch id {
	case pluginMpv:
		if a.db != nil {
			add(a.getSetting("mpvPath", ""))
		}
		// MPV_HOME 在 mpv 里是「配置目录」，不是 exe 路径：
		// 用便携版的人常把 mpv.exe 摆在它下面或它的 bin 下面，这两处都看一眼。
		addDir(os.Getenv("MPV_HOME"), "mpv.exe", filepath.Join("bin", "mpv.exe"))
		add(os.Getenv("MPV_EXE"))
	case pluginFFmpeg:
		if a.db != nil {
			add(a.getSetting("ffmpeg_path", ""))
		}
		addDir(os.Getenv("FFMPEG_HOME"), spec.exe, filepath.Join("bin", spec.exe))
		add(os.Getenv("FFMPEG_EXE"))
		add(os.Getenv("FFMPEG_PATH"))
	}

	// ③ PATH
	for _, name := range []string{spec.exe, strings.TrimSuffix(spec.exe, ".exe")} {
		if p, err := exec.LookPath(name); err == nil {
			add(p)
		}
	}

	// ④ 常见安装位置（装机脚本、WinGet、scoop 经常不往 PATH 里放）
	switch id {
	case pluginMpv:
		add(`D:\newsoft\mpv\mpv.exe`)
		add(`C:\Program Files\mpv\mpv.exe`)
		add(`C:\Program Files (x86)\mpv\mpv.exe`)
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			add(filepath.Join(la, "Programs", "mpv", "mpv.exe"))
		}
	case pluginFFmpeg:
		add(`D:\newsoft\ffmpeg\bin\ffmpeg.exe`)
		add(`C:\ffmpeg\bin\ffmpeg.exe`)
		add(`C:\Program Files\ffmpeg\bin\ffmpeg.exe`)
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			add(filepath.Join(la, `Microsoft\WinGet\Links\ffmpeg.exe`))
		}
		if up := os.Getenv("USERPROFILE"); up != "" {
			add(filepath.Join(up, `scoop\shims\ffmpeg.exe`))
		}
	}
	return out
}

// probeToolFn 抽成变量：单测里换成假实现，免得为了验证一个路径去真起子进程。
var probeToolFn = probePluginVersion

// resolveTool 顺着 toolCandidates 的顺序，找第一个**真的能跑起来**的：
// 每个候选都要执行一次 `--version` / `-version` 并读出版本号才算有效。
//
// 只判断「文件存在」是不够的：缺 dll、被杀软拦、下载不完整、位宽不匹配，
// 文件明明在那儿，一跑就退——这种必须当作不可用，继续往下找。
// 跑不起来的路径记进 toolBad，避免每次都重试同一个坏文件（装了新插件会清空）。
func (a *App) resolveTool(id string) string {
	for _, c := range a.toolCandidates(id) {
		st, err := os.Stat(c)
		if err != nil || st.IsDir() {
			continue
		}
		if a.toolMarkedBad(c) {
			continue
		}
		ver, perr := probeToolFn(c)
		if perr != nil || ver == "" {
			log.Printf("插件 %s：%s 跑不起来（%v），继续往下找", id, c, perr)
			a.markToolBad(c)
			continue
		}
		a.cacheToolVersion(c, ver)
		log.Printf("插件 %s 采用：%s（%s）", id, c, ver)
		return c
	}
	return ""
}

// pluginSourceOf 判断这份可执行文件是「我们插件目录里的」还是「电脑上本来就有的」。
func (a *App) pluginSourceOf(path string) string {
	clean := filepath.Clean(path)
	for _, root := range []string{a.pluginsDir(), a.bundledPluginsDir()} {
		r := filepath.Clean(root)
		if clean == r || strings.HasPrefix(strings.ToLower(clean), strings.ToLower(r)+string(os.PathSeparator)) {
			return pluginFromBundled
		}
	}
	return pluginFromSystem
}

func (a *App) toolMarkedBad(p string) bool {
	a.toolMu.Lock()
	defer a.toolMu.Unlock()
	return a.toolBad[p]
}

func (a *App) markToolBad(p string) {
	a.toolMu.Lock()
	if a.toolBad == nil {
		a.toolBad = map[string]bool{}
	}
	a.toolBad[p] = true
	a.toolMu.Unlock()
}

// cacheToolVersion 把刚探测到的版本号存进 pluginVer，省得面板再跑一次子进程。
func (a *App) cacheToolVersion(path, ver string) {
	if path == "" || ver == "" {
		return
	}
	a.pluginMu.Lock()
	if a.pluginVer == nil {
		a.pluginVer = map[string]string{}
	}
	a.pluginVer[path] = ver
	a.pluginMu.Unlock()
}

// systemToolPath 找「电脑上本来就装好的那份」：设置里指定的 → 环境变量 → PATH
// → 常见安装位置。**不碰程序自己的插件目录**，也不跑子进程，
// 所以它回答的只是「这台机器上有没有这个文件」，能不能跑由 resolveTool 判定。
func (a *App) systemToolPath(id string) string {
	var cands []string
	setting := func(key string) {
		if a.db == nil {
			return
		}
		if v := strings.TrimSpace(a.getSetting(key, "")); v != "" {
			cands = append(cands, v)
		}
	}
	switch id {
	case pluginMpv:
		setting("mpvPath")
		cands = append(cands, strings.TrimSpace(os.Getenv("MPV_EXE")))
		for _, name := range []string{"mpv.exe", "mpv"} {
			if p, err := exec.LookPath(name); err == nil {
				cands = append(cands, p)
			}
		}
		cands = append(cands,
			`D:\newsoft\mpv\mpv.exe`,
			`C:\Program Files\mpv\mpv.exe`,
			`C:\Program Files (x86)\mpv\mpv.exe`,
		)
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			cands = append(cands, filepath.Join(la, "Programs", "mpv", "mpv.exe"))
		}
	case pluginFFmpeg:
		setting("ffmpeg_path")
		cands = append(cands,
			strings.TrimSpace(os.Getenv("FFMPEG_EXE")),
			strings.TrimSpace(os.Getenv("FFMPEG_PATH")),
		)
		for _, name := range []string{"ffmpeg.exe", "ffmpeg"} {
			if p, err := exec.LookPath(name); err == nil {
				cands = append(cands, p)
			}
		}
		cands = append(cands,
			`D:\newsoft\ffmpeg\bin\ffmpeg.exe`,
			`C:\ffmpeg\bin\ffmpeg.exe`,
			`C:\Program Files\ffmpeg\bin\ffmpeg.exe`,
		)
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			cands = append(cands, filepath.Join(la, `Microsoft\WinGet\Links\ffmpeg.exe`))
		}
		if up := os.Getenv("USERPROFILE"); up != "" {
			cands = append(cands, filepath.Join(up, `scoop\shims\ffmpeg.exe`))
		}
	}
	for _, c := range cands {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// GetPlugins 返回所有插件的状态（含正在安装的进度）。会给每个已装的读一次版本号
// （各起一次子进程），所以只在用户真的打开插件面板时调。
func (a *App) GetPlugins() []PluginStatus {
	return a.pluginsStatus(true)
}

// CheckPlugins 只判断「有没有」、不跑任何子进程。启动时用它，
// 免得为了看一眼装没装，去起 mpv / ffmpeg 两个进程（会闪、也拖慢启动）。
func (a *App) CheckPlugins() []PluginStatus {
	return a.pluginsStatus(false)
}

// 判定「算不算已安装」的唯一口径：resolveTool 真跑一次版本号，跑得起来才算装了。
// 顺序也和实际使用完全一致（插件目录 → 环境变量 → PATH → 常见位置），
// 所以面板显示的那份，就是播放 / 抽帧真正会用的那份。
func (a *App) pluginsStatus(probeVersion bool) []PluginStatus {
	out := make([]PluginStatus, 0, len(pluginSpecs))
	for _, spec := range pluginSpecs {
		st := PluginStatus{
			ID:   spec.id,
			Name: spec.name,
			Desc: spec.desc,
			Dir:  a.pluginDir(spec.id),
		}
		if p := a.resolveTool(spec.id); p != "" {
			st.Installed = true
			st.Source = a.pluginSourceOf(p)
			st.Path = p
			if probeVersion {
				st.Version = a.pluginVersion(p) // 探测时已缓存，通常不再起进程
				if st.Source == pluginFromBundled {
					st.SizeBytes = a.pluginSize(spec.id)
				}
			}
		}
		a.pluginMu.Lock()
		if pr := a.pluginProg[spec.id]; pr != nil {
			st.Busy, st.Percent, st.Phase = pr.Busy, pr.Percent, pr.Phase
			st.Message, st.Error = pr.Message, pr.Error
		}
		a.pluginMu.Unlock()
		out = append(out, st)
	}
	return out
}

/* ---------------- 进度 ---------------- */

func (a *App) pluginState(id string) *pluginProgress {
	a.pluginMu.Lock()
	defer a.pluginMu.Unlock()
	if a.pluginProg == nil {
		a.pluginProg = map[string]*pluginProgress{}
	}
	pr := a.pluginProg[id]
	if pr == nil {
		pr = &pluginProgress{}
		a.pluginProg[id] = pr
	}
	return pr
}

func (a *App) emitPlugin(id, phase, message string, percent int) {
	a.pluginMu.Lock()
	if a.pluginProg == nil {
		a.pluginProg = map[string]*pluginProgress{}
	}
	pr := a.pluginProg[id]
	if pr == nil {
		pr = &pluginProgress{}
		a.pluginProg[id] = pr
	}
	pr.Busy, pr.Phase, pr.Message, pr.Percent, pr.Error = true, phase, message, percent, ""
	snap := *pr
	a.pluginMu.Unlock()

	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, "plugin:progress", map[string]interface{}{
			"id":      id,
			"busy":    snap.Busy,
			"phase":   snap.Phase,
			"message": snap.Message,
			"percent": snap.Percent,
		})
	}
}

func (a *App) finishPlugin(id string, err error) {
	a.pluginMu.Lock()
	if a.pluginProg == nil {
		a.pluginProg = map[string]*pluginProgress{}
	}
	pr := a.pluginProg[id]
	if pr == nil {
		pr = &pluginProgress{}
		a.pluginProg[id] = pr
	}
	pr.Busy = false
	if err != nil {
		pr.Phase, pr.Error, pr.Message = "安装失败", err.Error(), err.Error()
	} else {
		pr.Phase, pr.Error, pr.Message = "已安装", "", ""
		pr.Percent = 100
	}
	snap := *pr
	a.pluginMu.Unlock()

	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, "plugin:progress", map[string]interface{}{
			"id":      id,
			"busy":    false,
			"phase":   snap.Phase,
			"message": snap.Message,
			"percent": snap.Percent,
			"error":   snap.Error,
		})
		wailsruntime.EventsEmit(a.ctx, "plugin:changed", map[string]interface{}{"id": id})
	}
}

func (a *App) pluginBusy(id string) bool {
	a.pluginMu.Lock()
	defer a.pluginMu.Unlock()
	pr := a.pluginProg[id]
	return pr != nil && pr.Busy
}

/* ---------------- 安装：本地 ---------------- */

// InstallPluginLocalDir 本地导入：选一个装有 mpv.exe / ffmpeg.exe 的文件夹。
func (a *App) InstallPluginLocalDir(id string) (string, error) {
	spec := pluginSpecByID(id)
	if spec == nil {
		return "", errors.New("未知插件")
	}
	if a.ctx == nil {
		return "", errors.New("界面还没准备好")
	}
	if a.pluginBusy(id) {
		return "", errors.New("这个插件正在安装，请等它装完")
	}
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "选择 " + spec.name + " 所在文件夹（里面要有 " + spec.exe + "）",
		DefaultDirectory: a.defaultBrowseDir(),
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("没有选择文件夹")
	}
	a.emitPlugin(id, "安装", "正在查找 "+spec.exe, 0)
	msg, err := a.installFromLocalDir(spec, dir)
	a.finishPlugin(id, err)
	return msg, err
}

// InstallPluginArchive 本地导入：选一个 .zip / .7z 压缩包（官方构建包直接丢进来就行）。
func (a *App) InstallPluginArchive(id string) (string, error) {
	spec := pluginSpecByID(id)
	if spec == nil {
		return "", errors.New("未知插件")
	}
	if a.ctx == nil {
		return "", errors.New("界面还没准备好")
	}
	if a.pluginBusy(id) {
		return "", errors.New("这个插件正在安装，请等它装完")
	}
	f, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "选择 " + spec.name + " 的压缩包（.zip / .7z）",
		DefaultDirectory: a.defaultBrowseDir(),
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "压缩包 (*.zip;*.7z)", Pattern: "*.zip;*.7z"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(f) == "" {
		return "", errors.New("没有选择文件")
	}
	a.emitPlugin(id, "解压", "正在解压压缩包", 0)
	msg, err := a.installFromArchive(spec, f)
	a.finishPlugin(id, err)
	return msg, err
}

/* ---------------- 官方下载链接 ---------------- */

// PluginOpenOfficialSite 在浏览器里打开这个插件的官方下载页。
// 用户可以自己挑高速通道（官网镜像、加速站）下载压缩包，回来用「本地导入压缩包」装上。
func (a *App) PluginOpenOfficialSite(id string) (string, error) {
	spec := pluginSpecByID(id)
	if spec == nil {
		return "", errors.New("未知插件")
	}
	if spec.home == "" {
		return "", errors.New("这个插件没有官方下载页")
	}
	if !shellOpen(spec.home) {
		return "", errors.New("打不开浏览器，官方下载页是：" + spec.home)
	}
	return "已在浏览器打开官方下载页。下载好 zip / 7z 后，回来点「本地导入压缩包」就能装上", nil
}

// PluginCopyDownloadLink 把下载直链复制到剪贴板，方便粘到迅雷等下载工具里走高速通道。
// 设置里的 plugin_url_<id> 优先，mpv 会现查 GitHub 最新资产。
// 复制成功后返回直链本身（界面顺带展示，方便手动抄）。
func (a *App) PluginCopyDownloadLink(id string) (string, error) {
	spec := pluginSpecByID(id)
	if spec == nil {
		return "", errors.New("未知插件")
	}
	url, err := a.pluginDownloadURL(context.Background(), spec)
	if err != nil {
		return "", err
	}
	if a.ctx != nil {
		if err := wailsruntime.ClipboardSetText(a.ctx, url); err != nil {
			return url, fmt.Errorf("直链拿到了但复制失败（%v），请手动复制：%s", err, url)
		}
	}
	return url, nil
}

// pluginDownloadURL 支持两种：设置里自定义直链；或者内置地址（mpv 走 GitHub API 现查资产）。
func (a *App) pluginDownloadURL(ctx context.Context, spec *pluginSpec) (string, error) {
	if v := strings.TrimSpace(a.getSetting("plugin_url_"+spec.id, "")); v != "" {
		return v, nil
	}
	if !spec.api {
		return spec.url, nil
	}
	return fetchLatestGitHubAsset(ctx, spec.url)
}

// fetchLatestGitHubAsset 从 GitHub Release API 里挑一个适合 Windows 的压缩包。
func fetchLatestGitHubAsset(ctx context.Context, apiURL string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "OnlyForYouManage-PluginInstaller")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("查最新版本失败（网络不通或被墙）：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("查最新版本失败：HTTP %d", resp.StatusCode)
	}
	var rel struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", fmt.Errorf("解析版本信息失败：%v", err)
	}
	// 先挑播放器正式包（mpv-x86_64-…），跳过 mpv-dev 这类开发包；实在没有再退回任意匹配
	pick := func(skipDev bool) string {
		for _, as := range rel.Assets {
			n := strings.ToLower(as.Name)
			if !strings.HasPrefix(n, "mpv-") {
				continue
			}
			if skipDev && strings.Contains(n, "-dev") {
				continue
			}
			if !strings.Contains(n, "x86_64") && !strings.Contains(n, "amd64") && !strings.Contains(n, "win64") {
				continue
			}
			if strings.HasSuffix(n, ".7z") || strings.HasSuffix(n, ".zip") {
				return as.URL
			}
		}
		return ""
	}
	if u := pick(true); u != "" {
		return u, nil
	}
	if u := pick(false); u != "" {
		return u, nil
	}
	return "", errors.New("最新版本里没找到 Windows x64 的压缩包，可以在设置里填 plugin_url_mpv 指定下载地址")
}

/* ---------------- 安装实现 ---------------- */

func (a *App) installFromLocalDir(spec *pluginSpec, dir string) (string, error) {
	exePath := findFileInTree(dir, spec.exe)
	if exePath == "" {
		return "", fmt.Errorf("这个文件夹里没找到 %s，请选装有它的那一层（或直接选上级目录）", spec.exe)
	}
	if err := a.installFromExeDir(spec, filepath.Dir(exePath)); err != nil {
		return "", err
	}
	return a.finishInstallMessage(spec, "本地导入")
}

func (a *App) installFromArchive(spec *pluginSpec, archive string) (string, error) {
	dir, err := extractArchiveToTemp(archive, a.pluginsDir())
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	return a.installFromExtractedTree(spec, dir, "压缩包导入")
}

func (a *App) installFromExtractedTree(spec *pluginSpec, root, how string) (string, error) {
	exePath := findFileInTree(root, spec.exe)
	if exePath == "" {
		return "", fmt.Errorf("压缩包里没找到 %s，确认下是不是 %s 的 Windows 构建包", spec.exe, spec.name)
	}
	a.emitPlugin(spec.id, "安装", "正在把文件放到 "+a.pluginDir(spec.id), 100)
	if err := a.installFromExeDir(spec, filepath.Dir(exePath)); err != nil {
		return "", err
	}
	return a.finishInstallMessage(spec, how)
}

// installFromExeDir 把「装了可执行文件的那一层目录」整个搬到 plugins\<id>。
func (a *App) installFromExeDir(spec *pluginSpec, srcDir string) error {
	dst := a.pluginDir(spec.id)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("建目录失败：%v", err)
	}
	// 重装：先清掉旧的，避免半新半旧混在一起
	entries, err := os.ReadDir(dst)
	if err != nil {
		return fmt.Errorf("读目录失败：%v", err)
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dst, e.Name()))
	}
	if err := copyPluginTree(srcDir, dst); err != nil {
		return fmt.Errorf("复制文件失败：%v", err)
	}
	// 校验：文件得是个正常的 Windows 可执行文件（有的 exe 在无控制台环境里
	// 跑 --version 会直接退出，不能拿这个当「装没装好」的唯一标准）。
	exe := a.pluginExe(spec.id)
	if exe == "" {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("复制完没找到 %s，安装取消", spec.exe)
	}
	if err := verifyPE(exe); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("%s 不像是个完整的 exe（%v），安装取消", spec.exe, err)
	}
	if _, probeErr := probePluginVersion(exe); probeErr != nil {
		log.Printf("插件 %s：装好了但读不到版本（%v），按已安装处理", spec.id, probeErr)
	}
	return nil
}

// verifyPE 只要确认是 PE 文件（Windows 可执行），不强求它能跑起来。
func verifyPE(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() < 64*1024 {
		return fmt.Errorf("文件只有 %d 字节，太小了", st.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 2)
	if _, err := f.Read(head); err != nil {
		return err
	}
	if string(head) != "MZ" {
		return errors.New("文件头不是 MZ")
	}
	return nil
}

func (a *App) finishInstallMessage(spec *pluginSpec, how string) (string, error) {
	a.resetPluginCaches(spec.id)
	exe := a.pluginExe(spec.id)
	if exe == "" {
		return "", fmt.Errorf("%s 装好了但没找到 %s", spec.name, spec.exe)
	}
	// 机器上本来就有的那份优先级更高，装完得把这件事说清楚，
	// 免得用户以为"装了却没生效"。
	if sys := a.systemToolPath(spec.id); sys != "" {
		return fmt.Sprintf("%s 已装到数据目录（%s）；这台电脑上也有 %s，程序会优先用它，插件版留作备用", spec.name, how, sys), nil
	}
	if v := a.pluginVersion(exe); v != "" {
		return fmt.Sprintf("%s 已安装（%s）：%s", spec.name, how, v), nil
	}
	return fmt.Sprintf("%s 已安装（%s）", spec.name, how), nil
}

// RemovePlugin 卸载（= 删掉 plugins\<id> 整个目录）。
func (a *App) RemovePlugin(id string) error {
	spec := pluginSpecByID(id)
	if spec == nil {
		return errors.New("未知插件")
	}
	if a.pluginBusy(id) {
		return errors.New("这个插件正在安装，请等它装完再卸")
	}
	if err := os.RemoveAll(a.pluginDir(id)); err != nil {
		return fmt.Errorf("删除失败：%v", err)
	}
	a.resetPluginCaches(id)
	a.finishPlugin(id, nil)
	return nil
}

func (a *App) resetPluginCaches(id string) {
	// 路径可能变了（刚装 / 刚卸），版本缓存一并作废
	a.pluginMu.Lock()
	a.pluginVer = nil
	a.pluginMu.Unlock()
	// 「跑不起来」的黑名单也一起作废：刚装完的那份可能正是之前被记过的路径
	a.toolMu.Lock()
	a.toolBad = nil
	a.toolMu.Unlock()
	switch id {
	case pluginMpv:
		a.mpvMu.Lock()
		a.mpvPath, a.mpvVer = "", ""
		a.mpvMu.Unlock()
	case pluginFFmpeg:
		a.ffMu.Lock()
		a.ffPath = ""
		a.ffMu.Unlock()
	}
}

/* ---------------- 文件小工具 ---------------- */

// findFileInTree 在目录树里找指定文件名，先浅后深（最多 5 层）。
func findFileInTree(root, name string) string {
	type item struct {
		dir   string
		depth int
	}
	queue := []item{{root, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(cur.dir, e.Name())
			if e.IsDir() {
				if cur.depth < 4 && !strings.HasPrefix(e.Name(), ".") {
					queue = append(queue, item{p, cur.depth + 1})
				}
				continue
			}
			if strings.EqualFold(e.Name(), name) {
				return p
			}
		}
	}
	return ""
}

// copyTree 把 src 里的文件和子目录原样复制到 dst。
func copyPluginTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		rel, rerr := filepath.Rel(src, p)
		if rerr != nil || rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, oerr := os.Open(p)
		if oerr != nil {
			return nil
		}
		defer in.Close()
		out, cerr := os.Create(target)
		if cerr != nil {
			return cerr
		}
		_, werr := io.Copy(out, in)
		out.Close()
		return werr
	})
}

func archiveExt(url string) string {
	low := strings.ToLower(url)
	if strings.HasSuffix(low, ".tar.gz") {
		return ".tar.gz"
	}
	if strings.Contains(low, ".7z") {
		return ".7z"
	}
	return ".zip"
}

// extractArchiveToTemp 用 Windows 自带的 tar.exe（bsdtar）解 zip / 7z。
func extractArchiveToTemp(archive, near string) (string, error) {
	tarExe, err := exec.LookPath("tar")
	if err != nil {
		return "", errors.New("这台电脑没有解压用的 tar.exe，请改用本地导入（先自己解压再选文件夹）")
	}
	_ = os.MkdirAll(near, 0o755)
	tmp, err := os.MkdirTemp(near, ".ofy-extract-")
	if err != nil {
		return "", fmt.Errorf("建临时目录失败：%v", err)
	}
	cmd := exec.Command(tarExe, "-xf", archive, "-C", tmp)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("解压失败：%v %s", err, strings.TrimSpace(string(out)))
	}
	return tmp, nil
}


