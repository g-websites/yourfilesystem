# 只为你管理 · 构建脚本
# 用法：powershell -ExecutionPolicy Bypass -File .\build.ps1
# 版本号：改仓库根目录的 VERSION 文件（例如 1.2.0），构建时自动注入到 exe 与文件属性
# 1.51.0 起：构建只产出主程序 exe，不再打包 mpv / ffmpeg 等插件。
# 插件由用户在程序的「插件…」面板里自行安装：远程下载 / 官网下载页 / 复制直链到迅雷 / 本地导入。
param([string]$Version = "", [switch]$WithGoPlayer)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

$go = "C:\Users\gzw\AppData\Local\Programs\Go\bin\go.exe"
if (-not (Test-Path $go)) {
    $go = (Get-Command go -ErrorAction SilentlyContinue).Source
}
if (-not $go) { throw "未找到 Go，请先安装 Go 1.21+" }

if (-not $Version) {
    $verFile = Join-Path $root "VERSION"
    if (Test-Path $verFile) { $Version = (Get-Content $verFile -Raw).Trim() }
}
if (-not $Version) { $Version = "0.0.0" }
Write-Host "==> 版本 $Version" -ForegroundColor Cyan
$exeName = "只为你管理-release-$Version.exe"

# 同步 Windows 资源版本号（资源管理器 → 属性 → 详细信息 → 文件版本）
$winres = Join-Path $env:USERPROFILE "go\bin\go-winres.exe"
if (Test-Path $winres) {
    $parts = @($Version.Split("."))
    while ($parts.Count -lt 4) { $parts += "0" }
    $num = ($parts[0..3] -join ".")
    Push-Location (Join-Path $root "build")
    & $winres simply --arch amd64 --manifest gui --icon appicon.png --product-name "只为你管理" --file-description "只为你管理 · 文件分类管理工具" `
        --original-filename $exeName --file-version $num --product-version $num | Out-Null
    Pop-Location
    $syso = Join-Path $root "build\rsrc_windows_amd64.syso"
    if (Test-Path $syso) { Move-Item $syso (Join-Path $root "rsrc_windows_amd64.syso") -Force }
} else {
    Write-Host "==> 未找到 go-winres，跳过资源版本更新" -ForegroundColor Yellow
}

$env:GOFLAGS = "-mod=mod"
$outDir = Join-Path $root "dist"
if (-not (Test-Path $outDir)) { New-Item -ItemType Directory -Path $outDir | Out-Null }

# 插件（mpv / ffmpeg）不再随构建打包：dist\plugins 原样保留、不新增也不删除，
# 装插件走程序里的「插件…」面板（远程下载 / 官网下载页 / 复制直链到迅雷 / 本地导入）。

Write-Host "==> go build (Wails desktop / production)" -ForegroundColor Cyan
# 打包时间：写进「关于」面板，方便用户报问题时报版本与时间
$buildTime = Get-Date -Format "yyyy-MM-dd HH:mm"
Write-Host "==> 打包时间 $buildTime" -ForegroundColor Cyan
& $go build -trimpath -tags "desktop,production" `
    -ldflags "-w -s -H windowsgui -X main.appVersion=$Version -X 'main.buildTime=$buildTime'" `
    -o (Join-Path $outDir $exeName) .

if ($LASTEXITCODE -ne 0) { throw "构建失败" }

# goPlayer（基于 mpv 内核 + 自绘控件的播放器）已暂停研发：
# 大文件播放时界面线程容易卡成「未响应」，稳定优先，桌面端改用 mpv 原生窗口。
# 源码保留在 player\ 目录，需要继续调试时加 -WithGoPlayer 才构建。
$gpDir = Join-Path $outDir "player"
if ($WithGoPlayer) {
    if (-not (Test-Path $gpDir)) { New-Item -ItemType Directory -Path $gpDir | Out-Null }
    if (Test-Path $winres) {
        $gpBuild = Join-Path $root "build\player"
        if (-not (Test-Path $gpBuild)) { New-Item -ItemType Directory -Path $gpBuild | Out-Null }
        Push-Location $gpBuild
        & $winres simply --arch amd64 --manifest gui --icon "..\appicon.png" --product-name "goPlayer" `
            --file-description "goPlayer · 轻量视频播放器" --original-filename "goPlayer.exe" `
            --file-version $num --product-version $num | Out-Null
        Pop-Location
        $gpSyso = Join-Path $gpBuild "rsrc_windows_amd64.syso"
        if (Test-Path $gpSyso) { Move-Item $gpSyso (Join-Path $root "player\rsrc_windows_amd64.syso") -Force }
    }
    Write-Host "==> go build goPlayer" -ForegroundColor Cyan
    & $go build -trimpath -tags "desktop,production" `
        -ldflags "-w -s -H windowsgui -X main.appVersion=$Version" `
        -o (Join-Path $gpDir "goPlayer.exe") ./player
    if ($LASTEXITCODE -ne 0) { throw "goPlayer 构建失败" }
} elseif (Test-Path $gpDir) {
    Remove-Item $gpDir -Recurse -Force
}

Write-Host "==> 完成: $outDir\$exeName (v$Version)" -ForegroundColor Green
if ($WithGoPlayer) { Write-Host "==> 完成: $gpDir\goPlayer.exe (v$Version)" -ForegroundColor Green }
