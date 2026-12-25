# 准备一套隔离的测试数据：临时数据目录 + 一个装满示例文件的「手机相册」文件夹。
# 这样联调时手机的读写都落在这套临时目录里，不会碰到真实数据。
#
# 用法：pwsh -File tools\prepare-testdata.ps1
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

$root = Resolve-Path (Join-Path $PSScriptRoot '..')
$projRoot = Resolve-Path (Join-Path $root '..')
$data = Join-Path $root '.testdata\data'
$lib = Join-Path $root '.testdata\手机相册'
$db = Join-Path $data 'app.db'

if (Test-Path (Join-Path $root '.testdata')) {
    Remove-Item (Join-Path $root '.testdata') -Recurse -Force -ErrorAction SilentlyContinue
}
New-Item -ItemType Directory -Force -Path $data, (Join-Path $lib '2026旅行') | Out-Null

function New-Jpeg([string]$path, [int]$w, [int]$h, [string]$c1, [string]$c2) {
    $bmp = New-Object System.Drawing.Bitmap $w, $h
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $rect = New-Object System.Drawing.Rectangle 0, 0, $w, $h
    $brush = New-Object System.Drawing.Drawing2D.LinearGradientBrush $rect, ([System.Drawing.ColorTranslator]::FromHtml($c1)), ([System.Drawing.ColorTranslator]::FromHtml($c2)), 45
    $g.FillRectangle($brush, $rect)
    $font = New-Object System.Drawing.Font 'Microsoft YaHei', ([Math]::Max(18, [int]($w / 14))), ([System.Drawing.FontStyle]::Bold)
    $white = New-Object System.Drawing.SolidBrush ([System.Drawing.Color]::White)
    $label = [System.IO.Path]::GetFileNameWithoutExtension($path)
    $g.DrawString($label, $font, $white, 40, 40)
    $g.Dispose()
    $bmp.Save($path, [System.Drawing.Imaging.ImageFormat]::Jpeg)
    $bmp.Dispose()
}

New-Jpeg (Join-Path $lib '海边日落.jpg') 1400 900 '#F7A25C' '#8A3FB0'
New-Jpeg (Join-Path $lib '城市夜景.jpg') 900 1300 '#26346E' '#7B4FE0'
New-Jpeg (Join-Path $lib '2026旅行\山间清晨.jpg') 1200 800 '#3AAE7A' '#14507A'
New-Jpeg (Join-Path $lib '2026旅行\古镇夜色.jpg') 1000 1000 '#C2703A' '#3B2A52'

$png = New-Object System.Drawing.Bitmap 640, 400
$g = [System.Drawing.Graphics]::FromImage($png)
$g.Clear([System.Drawing.Color]::FromArgb(79, 107, 246))
$g.Dispose()
$png.Save((Join-Path $lib '截图.png'), [System.Drawing.Imaging.ImageFormat]::Png)
$png.Dispose()

Set-Content -LiteralPath (Join-Path $lib '说明.txt') -Value "这是给手机端联调用的示例文件。`r`n可以试试上传、下载、搜索。" -Encoding UTF8
Set-Content -LiteralPath (Join-Path $lib '2026旅行\行程.txt') -Value "第一天：古镇`r`n第二天：山间" -Encoding UTF8

# ---------------- 文档预览用的样例（Word / Excel / PPT / Markdown / SQL / PDF） ----------------

function New-Ooxml([string]$path, [hashtable]$entries) {
    if (Test-Path $path) { Remove-Item $path -Force }
    $fs = [System.IO.File]::Open($path, 'Create')
    $zip = [System.IO.Compression.ZipArchive]::new($fs, [System.IO.Compression.ZipArchiveMode]::Create)
    $enc = [System.Text.UTF8Encoding]::new($false)
    foreach ($k in $entries.Keys) {
        $e = $zip.CreateEntry($k, [System.IO.Compression.CompressionLevel]::Optimal)
        $s = $e.Open()
        $bytes = $enc.GetBytes($entries[$k])
        $s.Write($bytes, 0, $bytes.Length)
        $s.Dispose()
    }
    $zip.Dispose()
    $fs.Dispose()
}

$docLib = Join-Path $lib '工作文档'
New-Item -ItemType Directory -Force -Path $docLib | Out-Null

Set-Content -LiteralPath (Join-Path $docLib '周报.md') -Encoding UTF8 -Value @'
# 本周进展

手机端现在能直接看文档了，不用先下载。

## 做了什么

- Word / Excel / PPT 由电脑端解析成 HTML
- Markdown、SQL、CSV 这类纯文本直接显示
- PDF 用手机系统自带的 PdfRenderer 按页渲染

## 待办

| 事项 | 状态 |
| --- | --- |
| 文档预览 | 完成 |
| 分类检索 | 完成 |
| 断点续传 | 完成 |

> 引用块也能正常显示。
'@

Set-Content -LiteralPath (Join-Path $docLib '本月销量.sql') -Encoding UTF8 -Value @'
-- 按分类统计文件占用
SELECT c.name AS 分类, COUNT(*) AS 文件数, SUM(f.size) / 1048576 AS MB
FROM files f
JOIN file_categories fc ON fc.file_id = f.id
JOIN categories c ON c.id = fc.cat_id
WHERE f.missing = 0
GROUP BY c.name
ORDER BY MB DESC;
'@

Set-Content -LiteralPath (Join-Path $docLib '导入名单.csv') -Encoding UTF8 -Value "姓名,部门,工号`r`n张三,设计,1001`r`n李四,研发,1002`r`n王五,运营,1003`r`n"

New-Ooxml (Join-Path $docLib '季度报告.docx') @{
    'word/document.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
 <w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>2026 年第四季度总结</w:t></w:r></w:p>
  <w:p><w:r><w:t>这一季最大的变化是：手机端不再只是看图看视频，文档也能直接打开。</w:t></w:r></w:p>
  <w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>关键数据</w:t></w:r></w:p>
  <w:tbl>
   <w:tr><w:tc><w:p><w:r><w:t>指标</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>数值</w:t></w:r></w:p></w:tc></w:tr>
   <w:tr><w:tc><w:p><w:r><w:t>新增文件</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>1,286</w:t></w:r></w:p></w:tc></w:tr>
   <w:tr><w:tc><w:p><w:r><w:t>手机上传</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>412</w:t></w:r></w:p></w:tc></w:tr>
  </w:tbl>
  <w:p><w:r><w:t>下一季计划：支持把手机里的文档直接传回电脑指定目录。</w:t></w:r></w:p>
 </w:body>
</w:document>
'@
}

New-Ooxml (Join-Path $docLib '销售统计.xlsx') @{
    'xl/workbook.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <sheets><sheet name="上半年" sheetId="1" r:id="rId1"/></sheets>
</workbook>
'@
    'xl/_rels/workbook.xml.rels' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>
'@
    'xl/sharedStrings.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="7" uniqueCount="7">
 <si><t>月份</t></si>
 <si><t>销售额</t></si>
 <si><t>订单数</t></si>
 <si><t>一月</t></si>
 <si><t>二月</t></si>
 <si><t>三月</t></si>
 <si><t>合计</t></si>
</sst>
'@
    'xl/worksheets/sheet1.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
 <sheetData>
  <row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c></row>
  <row r="2"><c r="A2" t="s"><v>3</v></c><c r="B2"><v>12800</v></c><c r="C2"><v>86</v></c></row>
  <row r="3"><c r="A3" t="s"><v>4</v></c><c r="B3"><v>15600</v></c><c r="C3"><v>102</v></c></row>
  <row r="4"><c r="A4" t="s"><v>5</v></c><c r="B4"><v>9800</v></c><c r="C4"><v>64</v></c></row>
  <row r="5"><c r="A5" t="s"><v>6</v></c><c r="B5"><v>38200</v></c><c r="C5"><v>252</v></c></row>
 </sheetData>
</worksheet>
'@
}

New-Ooxml (Join-Path $docLib '产品介绍.pptx') @{
    'ppt/presentation.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst>
</p:presentation>
'@
    'ppt/_rels/presentation.xml.rels' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
 <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide2.xml"/>
</Relationships>
'@
    'ppt/slides/slide1.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
 <p:cSld><p:spTree>
  <p:sp><p:txBody><a:p><a:r><a:t>只为你管理</a:t></a:r></a:p></p:txBody></p:sp>
  <p:sp><p:txBody><a:p><a:r><a:t>把电脑上的文件，装进手机的口袋</a:t></a:r></a:p></p:txBody></p:sp>
 </p:spTree></p:cSld>
</p:sld>
'@
    'ppt/slides/slide2.xml' = @'
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
 <p:cSld><p:spTree>
  <p:sp><p:txBody><a:p><a:r><a:t>手机端能做什么</a:t></a:r></a:p>
   <a:p><a:r><a:t>浏览、搜索、分类、上传、下载</a:t></a:r></a:p>
   <a:p><a:r><a:t>看图片、看视频、听音频、看文档</a:t></a:r></a:p>
  </p:txBody></p:sp>
 </p:spTree></p:cSld>
</p:sld>
'@
}

# PDF：借 Edge 的无头模式把一张 HTML 打印成两页 PDF（不用额外装东西）
$edge = 'C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe'
if (Test-Path $edge) {
    $htmlFile = Join-Path $docLib '_手册.html'
    Set-Content -LiteralPath $htmlFile -Encoding UTF8 -Value @'
<!doctype html><html><head><meta charset="utf-8"><style>
body{font:16px/1.8 "Microsoft YaHei",sans-serif;margin:40px}
h1{font-size:26px;color:#4F6BF6} h2{font-size:19px;margin-top:24px}
table{border-collapse:collapse;width:100%;margin-top:8px}
td,th{border:1px solid #ccc;padding:6px 10px;font-size:14px}
</style></head><body>
<h1>只为你管理 · 使用手册</h1>
<p>这是一份用来验证手机端 PDF 预览的样张：手机把 PDF 收到缓存里，再用系统自带的 PdfRenderer 一页页画出来。</p>
<h2>手机端能力</h2>
<table>
<tr><th>能力</th><th>说明</th></tr>
<tr><td>浏览</td><td>按文件夹逐层下钻，整棵树搜文件名</td></tr>
<tr><td>上传</td><td>4 MB 分片，断了接着传</td></tr>
<tr><td>播放</td><td>视频音频不设体积上限，能拖进度条</td></tr>
<tr><td>文档</td><td>Word / Excel / PPT / PDF / 文本都能直接看</td></tr>
</table>
<h2>说明</h2>
<p>下面这一页是为了让 PDF 至少两页，方便验证翻页渲染。</p>
<div style="page-break-before:always"></div>
<h2>第二页</h2>
<p>如果你在手机上看到这一页，说明多页 PDF 渲染没问题。</p>
<p style="color:#888">—— 只为你管理</p>
</body></html>
'@
    $pdfOut = Join-Path $docLib '使用手册.pdf'
    & $edge --headless=new --disable-gpu --no-pdf-header-footer --print-to-pdf="$pdfOut" ("file:///" + ($htmlFile -replace '\\', '/')) 2>&1 | Out-Null
    Start-Sleep -Milliseconds 800
    Remove-Item $htmlFile -Force -ErrorAction SilentlyContinue
    if (-not (Test-Path $pdfOut)) { Write-Host "跳过 PDF：Edge 没打印出来" }
} else {
    Write-Host "跳过 PDF：没找到 Edge"
}

# 视频：一个能真播的小片段 + 一个超过 200 MB 的「大文件」用来验证手机端照样能在线播放
$ffmpeg = 'D:\newsoft\ffmpeg\bin\ffmpeg.exe'
if (Test-Path $ffmpeg) {
    & $ffmpeg -y -loglevel error -f lavfi -i "testsrc=size=960x540:rate=25:duration=6" -f lavfi -i "sine=frequency=440:duration=6" `
        -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest (Join-Path $lib '2026旅行\海边小视频.mp4')
    if ($LASTEXITCODE -ne 0) { throw "生成测试视频失败" }
    & $ffmpeg -y -loglevel error -f lavfi -i "testsrc=size=960x540:rate=25:duration=6" -f lavfi -i "sine=frequency=660:duration=6" `
        -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest (Join-Path $lib '再拍一段.mp4')
    if ($LASTEXITCODE -ne 0) { throw "生成第二个小视频失败" }
    & $ffmpeg -y -loglevel error -f lavfi -i "testsrc=size=1280x720:rate=25:duration=4" `
        -c:v libx264 -pix_fmt yuv420p -b:v 1M (Join-Path $lib '大视频-超200M.mp4')
    if ($LASTEXITCODE -ne 0) { throw "生成第二个测试视频失败" }
    # 把第二个视频补到 210 MB：验证「不设上限」——手机端应当照样能边取流边播
    $big = Join-Path $lib '大视频-超200M.mp4'
    $target = 210MB
    $fs = [System.IO.File]::Open($big, 'Append')
    $zero = New-Object byte[] (1MB)
    while ($fs.Length -lt $target) { $fs.Write($zero, 0, $zero.Length) }
    $fs.Close()

    # 音频：mp3 / m4a / flac 各一个，验证手机端「在线听」
    & $ffmpeg -y -loglevel error -f lavfi -i "sine=frequency=523:duration=45" -c:a libmp3lame -b:a 128k `
        -metadata title="测试音频" (Join-Path $lib '一段人声.mp3')
    if ($LASTEXITCODE -ne 0) { throw "生成测试音频失败" }
    & $ffmpeg -y -loglevel error -f lavfi -i "sine=frequency=330:duration=30" -c:a aac -b:a 128k `
        (Join-Path $lib '2026旅行\路上听.m4a')
    if ($LASTEXITCODE -ne 0) { throw "生成 m4a 失败" }
    & $ffmpeg -y -loglevel error -f lavfi -i "sine=frequency=660:duration=20" -c:a flac `
        (Join-Path $lib '无损.flac')
    if ($LASTEXITCODE -ne 0) { throw "生成 flac 失败" }
} else {
    Write-Host "跳过视频/音频：没找到 ffmpeg"
}

# 用一份干净库：先让程序自己建表最稳，这里直接拷贝 dist 里的库再清空业务数据
$srcDb = Join-Path $projRoot 'dist\app.db'
if (Test-Path $srcDb) {
    Copy-Item $srcDb $db -Force
} else {
    throw "找不到 dist\app.db，请先运行一次程序生成数据库"
}

$sqlite = 'D:\Android\Sdk\platform-tools\sqlite3.exe'
if (-not (Test-Path $sqlite)) { throw "找不到 sqlite3：$sqlite" }

$dirPath = (Resolve-Path $lib).Path
$key = $dirPath.ToLower().Replace('/', '\')
$sql = New-Object System.Text.StringBuilder
[void]$sql.AppendLine("DELETE FROM files;")
[void]$sql.AppendLine("DELETE FROM file_categories;")
[void]$sql.AppendLine("DELETE FROM managed_dirs;")
[void]$sql.AppendLine("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES('$($dirPath.Replace("'", "''"))', '$($key.Replace("'", "''"))', '手机相册', 'linked', 0, 0);")

$dirID = 1
$files = Get-ChildItem -LiteralPath $lib -Recurse -File
foreach ($f in $files) {
    $rel = $f.FullName.Substring($dirPath.Length + 1).Replace('\', '/')
    $abs = $f.FullName.Replace("'", "''")
    $absKey = $f.FullName.ToLower().Replace("'", "''")
    $ext = $f.Extension.TrimStart('.').ToLower()
    $kind = switch ($ext) {
        'jpg' { 'image' } 'jpeg' { 'image' } 'png' { 'image' }
        'mp4' { 'video' } 'mov' { 'video' }
        'mp3' { 'audio' } 'm4a' { 'audio' } 'flac' { 'audio' } 'wav' { 'audio' }
        'docx' { 'doc' } 'xlsx' { 'doc' } 'pptx' { 'doc' } 'doc' { 'doc' } 'xls' { 'doc' } 'ppt' { 'doc' }
        'md' { 'doc' } 'sql' { 'doc' } 'csv' { 'doc' } 'json' { 'doc' } 'xml' { 'doc' }
        'txt' { 'doc' } 'pdf' { 'doc' }
        default { 'other' }
    }
    $mtime = [int64]([DateTimeOffset]$f.LastWriteTimeUtc).ToUnixTimeSeconds()
    [void]$sql.AppendLine("INSERT INTO files(source, dir_id, abs_path, path_key, rel_path, name, ext, kind, size, mtime, thumb_status, created_at, missing, md5) VALUES('dir', (SELECT id FROM managed_dirs WHERE name='手机相册' ORDER BY id DESC LIMIT 1), '$abs', '$absKey', '$($rel.Replace("'", "''"))', '$($f.Name.Replace("'", "''"))', '$ext', '$kind', $($f.Length), $mtime, 'none', 0, 0, '');")
}

$sqlFile = Join-Path $root '.testdata\seed.sql'
[System.IO.File]::WriteAllText($sqlFile, $sql.ToString(), (New-Object System.Text.UTF8Encoding $false))
& $sqlite $db ".read `"$($sqlFile.Replace('\', '/'))`""
if ($LASTEXITCODE -ne 0) { throw "写测试数据失败" }

$count = & $sqlite $db "SELECT count(*) FROM files;"
"OK 数据目录: $data"
"OK 示例文件夹: $dirPath"
"OK 文件条数: $count"