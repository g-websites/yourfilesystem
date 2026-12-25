# 一键编译 APK：设好 JAVA_HOME / SDK，跑 gradlew，打印产物路径。
# 用法：pwsh -File tools\build-apk.ps1 [-Clean] [-Release]
#   不带 -Release 编调试包（app-debug.apk）；带 -Release 编正式包（app-release.apk，需要 keystore.properties）。
param(
    [switch]$Clean,
    [switch]$Release
)

$ErrorActionPreference = 'Stop'
$root = Resolve-Path (Join-Path $PSScriptRoot '..')
Set-Location $root

$env:JAVA_HOME = 'D:\newsoft\jdk-21.0.12.1'
$env:ANDROID_HOME = 'D:\newsoft\Android\sdk'
$env:ANDROID_SDK_ROOT = $env:ANDROID_HOME

# 优先用 Android Studio 那份已经下好依赖的 Gradle 缓存，没网也能编
if (Test-Path 'D:\newsoft\Android\.gradle') {
    $env:GRADLE_USER_HOME = 'D:\newsoft\Android\.gradle'
}

if ($Release -and -not (Test-Path (Join-Path $root 'keystore.properties'))) {
    throw '缺少 keystore.properties（正式版签名配置），编出来的包装不上。先放好签名文件再编。'
}
$task = if ($Release) { 'assembleRelease' } else { 'assembleDebug' }
$args = @($task, '--console=plain')
if ($Clean) { $args = @('clean') + $args }

& (Join-Path $root 'gradlew.bat') @args
if ($LASTEXITCODE -ne 0) { throw "编译失败（exit $LASTEXITCODE）" }

$apk = if ($Release) {
    Join-Path $root 'app\build\outputs\apk\release\app-release.apk'
} else {
    Join-Path $root 'app\build\outputs\apk\debug\app-debug.apk'
}

# 正式包按发版规范另存一份：dist\只为你管理-release-版本号.apk
if ($Release) {
    $gradleFile = Join-Path $root 'app\build.gradle'
    $ver = ''
    if ((Get-Content $gradleFile -Raw) -match "versionName\s+'([^']+)'") { $ver = $Matches[1] }
    if (-not $ver) { throw '读不到 app\build.gradle 里的 versionName' }
    $distDir = Join-Path $root 'dist'
    if (-not (Test-Path $distDir)) { New-Item -ItemType Directory -Path $distDir | Out-Null }
    $namedApk = Join-Path $distDir "只为你管理-release-$ver.apk"
    Copy-Item $apk $namedApk -Force
    $apk = $namedApk
}
$item = Get-Item $apk
"`nAPK: $($item.FullName)"
"大小: {0:N1} MB" -f ($item.Length / 1MB)
"安装: adb install -r `"$($item.FullName)`""