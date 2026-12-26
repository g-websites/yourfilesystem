package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// findFileInTree 要能在多层目录里找到 exe（远程包解压后常见 mpv-build\mpv.exe）
func TestFindFileInTree(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "mpv-build", "bin")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(deep, "mpv.exe")
	if err := os.WriteFile(want, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findFileInTree(root, "mpv.exe"); got != want {
		t.Fatalf("应在深层目录里找到 mpv.exe，得到 %q", got)
	}
	if got := findFileInTree(root, "ffmpeg.exe"); got != "" {
		t.Fatalf("没有的文件不该找到，得到 %q", got)
	}
}

func TestArchiveExt(t *testing.T) {
	cases := map[string]string{
		"https://a/b/mpv.7z":     ".7z",
		"https://a/b/ffmpeg.zip": ".zip",
		"https://a/b/x.tar.gz":   ".tar.gz",
	}
	for in, want := range cases {
		if got := archiveExt(in); got != want {
			t.Fatalf("archiveExt(%q) = %q，想要 %q", in, got, want)
		}
	}
}

// 插件从数据目录的 plugins 里被认出来，并且版本号能读到
func TestPluginDetectsMpvInPluginsDir(t *testing.T) {
	src := filepath.Join("dist", "plugins", "mpv")
	if _, err := os.Stat(filepath.Join(src, "mpv.exe")); err != nil {
		t.Skip("dist 里没有 mpv，跳过")
	}
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()
	// 插件应该装在数据目录下
	dst := filepath.Join(a.pluginsDir(), "mpv")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyPluginTree(src, dst); err != nil {
		t.Fatal(err)
	}

	var mpv *PluginStatus
	for _, st := range a.GetPlugins() {
		if st.ID == pluginMpv {
			s := st
			mpv = &s
		}
	}
	if mpv == nil {
		t.Fatal("GetPlugins 里应该有 mpv")
	}
	if !mpv.Installed || mpv.Path == "" || mpv.Version == "" {
		t.Fatalf("mpv 应算已安装且版本可读，实际 %+v", *mpv)
	}
	if want := filepath.Join(dst, "mpv.exe"); mpv.Path != want {
		t.Fatalf("路径应是 %q，实际 %q", want, mpv.Path)
	}
	if !strings.HasPrefix(mpv.Path, a.dataDir) {
		t.Fatalf("插件必须落在数据目录里，实际 %q", mpv.Path)
	}
	if mpv.SizeBytes <= 0 {
		t.Fatalf("应统计到体积，实际 %d", mpv.SizeBytes)
	}
	if mpv.Source != pluginFromBundled {
		t.Fatalf("装在 plugins 下的应标 bundled，实际 %q", mpv.Source)
	}
}

// 电脑上本来就装好、环境变量里也配了的，不该再催着装插件
func TestGetPluginsAcceptsSystemInstall(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	// 空的程序目录：一个插件都没装
	a.exeDirOverride = t.TempDir()
	sysFF := a.findFFmpeg()
	if sysFF == "" {
		t.Skip("这台电脑没有现成的 ffmpeg，跳过")
	}

	var ff *PluginStatus
	for _, st := range a.GetPlugins() {
		if st.ID == pluginFFmpeg {
			s := st
			ff = &s
		}
	}
	if ff == nil {
		t.Fatal("GetPlugins 里应该有 ffmpeg")
	}
	if !ff.Installed {
		t.Fatalf("系统里已有 ffmpeg（%s），不该算未安装", sysFF)
	}
	if ff.Source != pluginFromSystem {
		t.Fatalf("来源应标 system，实际 %q", ff.Source)
	}
	if ff.Path != sysFF {
		t.Fatalf("路径应为系统里那份 %q，实际 %q", sysFF, ff.Path)
	}
}

// 安装包里随带的插件要搬到数据目录，而不是一直躺在程序目录里
func TestAdoptBundledPluginsMovesToDataDir(t *testing.T) {
	src := filepath.Join("dist", "plugins", "mpv", "mpv.exe")
	if _, err := os.Stat(src); err != nil {
		t.Skip("dist 里没有 mpv，跳过")
	}
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()

	// 模拟「刚安装好的程序目录」：只有随包插件，数据目录里还没有
	bundled := filepath.Join(a.exeDirOverride, "plugins", "mpv")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mpv.exe", "input.conf"} {
		in, err := os.ReadFile(filepath.Join("dist", "plugins", "mpv", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundled, name), in, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a.adoptBundledPlugins()

	want := filepath.Join(a.dataDir, "plugins", "mpv", "mpv.exe")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("应该搬到 %q：%v", want, err)
	}
	if got := a.pluginExe(pluginMpv); got != want {
		t.Fatalf("搬完应该用数据目录那份 %q，实际 %q", want, got)
	}
	// 再跑一次不该重复搬 / 覆盖
	a.adoptBundledPlugins()
	if got := a.pluginExe(pluginMpv); got != want {
		t.Fatalf("第二次调用后路径不该变，实际 %q", got)
	}
}

// CheckPlugins 不填版本号 / 体积（面板才需要那些），但「能不能用」的判定和
// GetPlugins 是同一套：1.57.0 起都要真跑一次版本号，文件在但跑不起来不算装了。
func TestCheckPluginsOmitsVersionFields(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()
	for _, st := range a.CheckPlugins() {
		if st.Version != "" {
			t.Fatalf("CheckPlugins 不该去读版本号，%s 却读到了 %q", st.ID, st.Version)
		}
		if st.SizeBytes != 0 {
			t.Fatalf("CheckPlugins 不该统计体积，%s 却算了 %d", st.ID, st.SizeBytes)
		}
	}
	// 同一个 exe 的版本号只探测一次（缓存），重复打开面板不会反复起进程
	if ff := a.findFFmpeg(); ff != "" {
		v1 := a.pluginVersion(ff)
		v2 := a.pluginVersion(ff)
		if v1 == "" || v1 != v2 {
			t.Fatalf("版本号应命中缓存，得到 %q / %q", v1, v2)
		}
	}
}

// 本地导入：把本机现成的 ffmpeg 目录装进临时 plugins，验证「拷贝 + 文件完好」整条链路。
// 注意：不校验 --version 输出——有的构建在无控制台环境里跑 --version 会直接退出，
// 装没装好以 PE 文件结构和大小为准（这正是产品里的判定口径）。
func TestInstallPluginFromLocalDir(t *testing.T) {
	src := `D:\newsoft\ffmpeg\bin`
	if _, err := os.Stat(filepath.Join(src, "ffmpeg.exe")); err != nil {
		t.Skip("本机没有 D:\\newsoft\\ffmpeg，跳过")
	}
	a := newTestApp(t)
	defer a.db.Close()
	dir := t.TempDir()
	a.exeDirOverride = dir

	msg, err := a.installFromLocalDir(pluginSpecByID(pluginFFmpeg), src)
	if err != nil {
		t.Fatalf("本地导入失败：%v", err)
	}
	if !strings.Contains(msg, "已安装") && !strings.Contains(msg, "已装到数据目录") {
		t.Fatalf("提示文案不对：%q", msg)
	}
	p := a.pluginExe(pluginFFmpeg)
	if p == "" {
		t.Fatal("装完应该在 plugins\\ffmpeg 里找到 ffmpeg.exe")
	}
	if !strings.HasPrefix(p, a.pluginsDir()) {
		t.Fatalf("ffmpeg 必须落在数据目录的 plugins 下（%q），实际 %q", a.pluginsDir(), p)
	}
	if strings.HasPrefix(p, dir) {
		t.Fatalf("插件不该再装到程序目录里，实际 %q", p)
	}
	if err := verifyPE(p); err != nil {
		t.Fatalf("复制出来的 ffmpeg.exe 应该是个完好的 PE：%v", err)
	}
	srcSt, _ := os.Stat(filepath.Join(src, "ffmpeg.exe"))
	dstSt, _ := os.Stat(p)
	if srcSt == nil || dstSt == nil || srcSt.Size() != dstSt.Size() {
		t.Fatalf("复制前后大小要一致：源 %v / 目标 %v", srcSt, dstSt)
	}
	// 装完必须立刻能被缩略图流程拿去用；但如果这台机器上本来就配了 ffmpeg
	// （环境变量 / PATH），按新规则优先用系统那份，插件版留给找不到的时候。
	if a.systemToolPath(pluginFFmpeg) == "" {
		if ff := a.findFFmpeg(); ff != p {
			t.Fatalf("没有系统 ffmpeg 时应该用刚装好的（%q），实际 %q", p, ff)
		}
	} else if ff := a.findFFmpeg(); ff == "" {
		t.Fatal("系统里有 ffmpeg，findFFmpeg 不该为空")
	}
	if v, err := probePluginVersion(p); err != nil || !strings.Contains(v, "ffmpeg") {
		t.Fatalf("应该能读到 ffmpeg 版本，实际 %q / %v", v, err)
	}
}

// 1.57.0 的顺序：插件目录 → 环境变量 → PATH。
// 而且「文件在」不等于「能用」——这里用假探测模拟「都能跑」，只看优先级。
func TestPluginPrefersPluginsDirOverEnv(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()

	// 插件目录里放一份
	plug := filepath.Join(a.pluginsDir(), "mpv", "mpv.exe")
	if err := os.MkdirAll(filepath.Dir(plug), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plug, make([]byte, 100*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	// 环境变量指向另一份
	envMpv := filepath.Join(t.TempDir(), "env-mpv.exe")
	if err := os.WriteFile(envMpv, make([]byte, 100*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MPV_EXE", envMpv)

	// 假探测：文件在就算能跑，不真起进程
	old := probeToolFn
	probeToolFn = func(p string) (string, error) {
		if _, err := os.Stat(p); err != nil {
			return "", err
		}
		return "0.99.0", nil
	}
	defer func() { probeToolFn = old }()

	// 运行时用插件目录那份
	if got := a.findMpv(); got != plug {
		t.Fatalf("插件目录那份应优先，实际 %q", got)
	}
	// 面板显示的和实际用的一致
	var mpv *PluginStatus
	for _, st := range a.GetPlugins() {
		if st.ID == pluginMpv {
			s := st
			mpv = &s
		}
	}
	if mpv == nil || !mpv.Installed {
		t.Fatalf("插件目录里能跑，应算已安装：%+v", mpv)
	}
	if mpv.Source != pluginFromBundled {
		t.Fatalf("来源应标 bundled，实际 %q", mpv.Source)
	}
	if mpv.Path != plug {
		t.Fatalf("面板路径应与实际使用一致（%q），实际 %q", plug, mpv.Path)
	}
}

// 插件目录里的 exe 文件在、但一跑就退（缺 dll、被杀软拦、没下完整）：
// 这种必须判为不可用、跳过，继续往下找环境变量 / PATH 里那份。
func TestPluginSkipsBrokenExe(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()

	broken := filepath.Join(a.pluginsDir(), "mpv", "mpv.exe")
	if err := os.MkdirAll(filepath.Dir(broken), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, []byte("half downloaded"), 0o644); err != nil {
		t.Fatal(err)
	}

	envMpv := filepath.Join(t.TempDir(), "env-mpv.exe")
	if err := os.WriteFile(envMpv, make([]byte, 100*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MPV_EXE", envMpv)

	old := probeToolFn
	probeToolFn = func(p string) (string, error) {
		if p == broken {
			return "", errors.New("0xc0000135：找不到 dll")
		}
		if _, err := os.Stat(p); err != nil {
			return "", err
		}
		return "1.2.3", nil
	}
	defer func() { probeToolFn = old }()

	if got := a.findMpv(); got != envMpv {
		t.Fatalf("坏的那份应被跳过，改用环境变量里的 %q，实际 %q", envMpv, got)
	}
	// 坏文件进黑名单，不会每次调用都重试
	if !a.toolMarkedBad(broken) {
		t.Fatal("跑不起来的候选应该被记下来，避免反复起进程")
	}
	// 面板同样不能把它算成「已安装」
	for _, st := range a.GetPlugins() {
		if st.ID == pluginMpv && st.Path == broken {
			t.Fatalf("坏 exe 不该被报成可用：%+v", st)
		}
	}
}

// 目录里没有目标 exe 时要把话说清楚，而不是装个空目录
func TestInstallPluginFromLocalDirMissingExe(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir()
	empty := t.TempDir()
	_, err := a.installFromLocalDir(pluginSpecByID(pluginMpv), empty)
	if err == nil || !strings.Contains(err.Error(), "没找到 mpv.exe") {
		t.Fatalf("空目录应报「没找到 mpv.exe」，实际 %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(a.pluginDir(pluginMpv), "mpv.exe")); statErr == nil {
		t.Fatal("失败时不该留下半成品")
	}
}

// 「复制直链到迅雷」：ffmpeg 内置直链原样给；设置里的自定义直链优先；未知插件报错。
// （mpv 要现查 GitHub API，不在单测里打网络。）
func TestPluginCopyDownloadLink(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	spec := pluginSpecByID(pluginFFmpeg)
	url, err := a.PluginCopyDownloadLink(pluginFFmpeg)
	if err != nil {
		t.Fatalf("ffmpeg 直链应直接拿到：%v", err)
	}
	if url != spec.url {
		t.Fatalf("无自定义时应给内置直链 %q，实际 %q", spec.url, url)
	}

	custom := "https://mirror.example.com/ffmpeg-fast.zip"
	if err := a.setSetting("plugin_url_ffmpeg", custom); err != nil {
		t.Fatal(err)
	}
	url, err = a.PluginCopyDownloadLink(pluginFFmpeg)
	if err != nil || url != custom {
		t.Fatalf("自定义直链应优先，实际 %q / %v", url, err)
	}

	if _, err := a.PluginCopyDownloadLink("nope"); err == nil {
		t.Fatal("未知插件应报错")
	}
}

// 每个插件都要有官方下载页地址，且是 https 的公开页面
func TestPluginOfficialSite(t *testing.T) {
	for _, spec := range pluginSpecs {
		if !strings.HasPrefix(spec.home, "https://") {
			t.Fatalf("插件 %s 缺官方下载页地址：%q", spec.id, spec.home)
		}
	}
	a := newTestApp(t)
	defer a.db.Close()
	if _, err := a.PluginOpenOfficialSite("nope"); err == nil {
		t.Fatal("未知插件应报错")
	}
}

// GitHub 资产挑选：优先播放器正式包，跳过 mpv-dev 开发包；只有 dev 时才退回 dev
func TestFetchLatestGitHubAssetPrefersNonDev(t *testing.T) {
	cases := []struct {
		name  string
		assets string
		want  string
	}{
		{
			name:  "dev 排在前面也要挑正式包",
			assets: `[{"name":"mpv-dev-x86_64-20261210.7z","browser_download_url":"https://x/dev.7z"},{"name":"mpv-x86_64-20261210.7z","browser_download_url":"https://x/player.7z"}]`,
			want:  "https://x/player.7z",
		},
		{
			name:  "只有 dev 时退回 dev",
			assets: `[{"name":"mpv-dev-x86_64-20261210.7z","browser_download_url":"https://x/dev.7z"}]`,
			want:  "https://x/dev.7z",
		},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"assets":%s}`, c.assets)
		}))
		got, err := fetchLatestGitHubAsset(context.Background(), srv.URL)
		srv.Close()
		if err != nil || got != c.want {
			t.Fatalf("%s：想要 %q，实际 %q / %v", c.name, c.want, got, err)
		}
	}
}
