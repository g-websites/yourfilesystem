# auth · 构建两个桌面工具：授权码生成工具、软件授权工具（都是 Wails 桌面程序）。
# 用法：pwsh -File build.ps1
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

$go = "C:\Users\gzw\AppData\Local\Programs\Go\bin\go.exe"
if (-not (Test-Path $go)) {
    $go = (Get-Command go -ErrorAction SilentlyContinue).Source
}
if (-not $go) { throw "未找到 Go，请先安装 Go 1.21+" }

$out = Join-Path $root "dist"
if (-not (Test-Path $out)) { New-Item -ItemType Directory -Path $out | Out-Null }

function Build-App([string]$name, [string]$pkg) {
    Write-Host "==> go build $name" -ForegroundColor Cyan
    & $go build -trimpath -tags "desktop,production" `
        -ldflags "-w -s -H windowsgui" `
        -o (Join-Path $out "$name.exe") $pkg
    if ($LASTEXITCODE -ne 0) { throw "$name 构建失败" }
}

# 注意：「授权码生成工具」里编了私钥，只留给自己用，别发给用户；
# 「软件授权工具」里只有公钥，可以随便发。
Build-App "授权码生成工具" "./licensegen"
Build-App "软件授权工具" "./licenseclient"

Write-Host "==> 完成: $out\授权码生成工具.exe" -ForegroundColor Green
Write-Host "==> 完成: $out\软件授权工具.exe" -ForegroundColor Green