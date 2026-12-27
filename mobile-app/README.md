# 只为你管理 · 手机版（Android）

电脑端「只为你管理」的安卓客户端：连上同一 Wi-Fi 的电脑，就能**浏览电脑上受管的文件夹、把手机里的照片视频传进去、把电脑上的文件下载到手机**。

不是网页套壳，是原生 Android 应用（Java + Material 3），电脑端对应的是 `mobileapi.go` 提供的一套局域网 JSON 接口。

## 能做什么

- **连接**：填电脑地址（`192.168.1.8:18980`，只填 IP 会自动补端口）+ 6 位数字配对码；配对成功后电脑端会提示「手机连接成功」并原地刷新配对码与设备列表（不关闭连接页），配对码立即刷新（旧码作废）。手机端用换到的会话令牌继续访问并记住它，下次打开自动重连；电脑端重启后只要这台设备仍在有效期内（默认 7 天），同样能自动连上，不用重新配对。电脑端单独断开这台设备、或连接过期后，会提示「连接已失效…重新配对」。
- **浏览**：首页是电脑上的文件夹列表（文件数、总体积、真实路径）；进去以后是「子文件夹横排 + 文件网格」，面包屑每一段都能点回去，滑到底自动翻页。
- **看**：图片/视频显示电脑端生成的缩略图；图片点开全屏看大图（HEIC/TIFF 由电脑端转成 JPEG 再发），左右滑动可切换同一列表中的上一张 / 下一张，标题栏和底部信息同步显示页码。
- **看视频**：多大都能在线播，能拖进度条（电脑端 `/m/media` 支持 Range，不落地也能跳着看）。**没有体积上限，也没有任何「文件太大」的提示**——点开就是播放，标题下只写体积和扩展名。
- **听音频**：mp3 / m4a / aac / wav / flac / ogg 等点开就是「在线听」页，播放/暂停、拖动进度、显示当前与总时长，同样的流式取数据，也不用先下载。
- **顺着往下看/听**：当前文件夹里有多个视频（或多个音频）时，播放页带上整条队列——视频页顶部、音频页播放键两侧有「⏮ 上一个 / 下一个 ⏭」和「2 / 5」这样的位置，一个放完**自动接下一个**，到最后一个才停下。队列就是列表里看到的顺序（跟着当前排序走），左/右键在到头时会变淡。
- **看文档**：Word（docx）、Excel（xlsx）、PPT（pptx）、PDF，以及 txt / md / sql / csv / json / 各种代码，点开就能看，**不用先下载、手机不用装 Office**。Office 文档由电脑端解析成 HTML 发过来（标题、段落、表格、图片都在），PDF 由手机自己按页渲染（能上下翻页、看总页数），纯文本按等宽字体显示。旧版 `.doc/.xls/.ppt` 会明确提示「另存为 x 格式」并引导下载。
- **找**：按文件名搜索，范围是这个文件夹**整棵树**（深层文件也能搜到）；6 种排序：最新、最早、名称升降、大小升降。
- **传（断点续传）**：右下角「上传」→ 系统文件选择器多选 → 按 4 MB 分片传到电脑。中途断网、切后台、甚至把电脑端关掉重开，再传同一个文件会从断点接着传（弹窗会写「上次已经传到 36%，从这儿继续」）；电脑端仍按内容 MD5 去重。
- **存**：图片预览页、视频播放页或任意文件的详情里点「下载到手机」，落在系统「下载/只为你管理」，**不需要任何存储权限**（走 MediaStore）。
- **分类**：首页「按分类找」进入分类页，两级（一级分类 → 子分类）新建 / 改名 / 删除都支持；点分类看里面所有文件（一级分类自动含子分类），分类内还能按文件名搜；在文件长按菜单里「加入分类…」「移出分类」。分类口径和电脑端完全一致（同一份 `app.db`），手机上改的电脑上立刻能看见。

## 环境

- JDK 17 及以上（本机用的是 `D:\newsoft\jdk-21.0.12.1`）
- Android SDK：`platforms;android-34`、`build-tools;35.0.0`（`local.properties` 里的 `sdk.dir` 指向它）
- Gradle 8.13（`gradlew.bat` 会自动用，已随工程带 wrapper）
- AGP 8.11.0，`compileSdk 34` / `minSdk 29` / `targetSdk 34`

## 编译

```powershell
# 工程根目录（mobile-app）下
$env:JAVA_HOME = 'D:\newsoft\jdk-21.0.12.1'
.\gradlew.bat assembleDebug          # 产物：app\build\outputs\apk\debug\app-debug.apk
```

也可以直接用脚本：`tools\build-apk.ps1`（会设好 JAVA_HOME / SDK，编译完打印 APK 路径）。

### 打正式版（release）

```powershell
pwsh -File tools\build-apk.ps1 -Release   # 产物：dist\只为你管理-release-版本号.apk（版本号取 app\build.gradle 的 versionName）
```

- 正式包用 `keystore\ofy-release.jks` 签名，别名 `ofy`，配置在工程根目录的 `keystore.properties`（这两样都在 `.gitignore` 里，不进版本库）。
- **这个密钥就是 App 的身份，务必自己备份好**（连同 `keystore.properties` 里的密码）：以后升级安装必须用同一个密钥签名，丢了就只能卸载重装，手机里已填的电脑地址 / 配对信息也会跟着清掉。
- `release` 关了混淆和资源裁剪（`minifyEnabled false`），跟调试包行为一致，只是不带 debuggable 标记、体积小 3 MB 左右。
- 校验签名：`apksigner verify --print-certs app\build\outputs\apk\release\app-release.apk`；校验对齐：`zipalign -c -v 4 ...`。
- 正式包和调试包签名不同，装到已装过调试包的手机上要先 `adb uninstall com.ofy.mobile` 再 `adb install`（会清掉 App 里存的连接信息）。
- 正式包目前只签了 v2 方案（minSdk 29 足够，Android 7 以上都认）。

## 装到模拟器上调试

```powershell
# 1. 建一台 Android 14 的 AVD（只需一次；镜像用 android-34 google_apis x86_64）
& 'D:\Android\Sdk\cmdline-tools\latest\bin\avdmanager.bat' create avd -n ofy14 `
    -k "system-images;android-34;google_apis;x86_64" -d pixel_7 --force

# 2. 启动（WHPX 加速，本机可用）
Start-Process 'D:\Android\Sdk\emulator\emulator.exe' -ArgumentList '-avd','ofy14','-no-boot-anim'

# 3. 装应用
& 'D:\Android\Sdk\platform-tools\adb.exe' install -r app\build\outputs\apk\debug\app-debug.apk
```

模拟器里访问宿主机的地址是 **`10.0.2.2`**，所以 App 里填 `10.0.2.2:18980`。

## 联调一套完整流程

```powershell
# ① 造隔离数据：临时数据目录 + 一个装满示例图片/文本的「手机相册」文件夹
#    （不会碰你真实的 app.db / 目录）
pwsh -File tools\prepare-testdata.ps1

# ② 起电脑端的测试实例：数据指到临时目录，并让手机接口随启动自动开
$env:ONLYFORYOU_DATA_DIR = (Resolve-Path '.testdata\data').Path
$env:ONLYFORYOU_MOBILE_API = '1'
& '..\build\pc-test\ofy-test.exe'

# ③ 6 位数字配对码在电脑端随机生成，不落盘；正式使用时直接在
#    电脑窗口菜单「手机 APP」里看，配对成功后会立刻刷新并自动关掉弹窗。

# ④ App 里连 10.0.2.2:18980 + 当前 6 位数字配对码，然后就能浏览/上传/下载
```

> 正式使用时不需要这些环境变量：电脑端点窗口菜单「手机 APP」→「开启手机 App 连接」，弹窗里就是地址和 6 位数字配对码；退出程序或点「关闭连接」端口就释放。

## 接口约定（电脑端 `mobileapi.go` / `mobileupload.go` / `mobilemedia.go` / `mobileoffice.go` / `mobilecategory.go`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/m/ping` | 探活，**不需要配对码**，用来确认地址对不对 |
| POST | `/m/pair` | 用电脑上显示的 6 位数字配对码换会话令牌：`{ok, token, app, version}`；成功后电脑端立即刷新配对码，旧码作废。之后请求带 `X-Ofy-Token` 头或 `?token=`（当前配对码仍兼容） |
| GET | `/m/dirs` | 所有受管文件夹（id、名称、路径、文件数、总体积） |
| GET | `/m/subdirs?dirId=&sub=` | 某一层的子文件夹（空文件夹也列） |
| GET | `/m/files?dirId=&sub=&page=&size=&keyword=&sort=` | 某一层的文件；带 `keyword` 时跨整棵树 |
| GET | `/m/files?scope=category&catId=&keyword=&sort=` | 按分类取文件（含子分类），同样支持关键词与排序 |
| GET | `/m/files?scope=uncategorized` | 还没归类的文件 |
| GET | `/m/thumb/<id>` | 缩略图 JPEG（还没生成时返回 404，电脑端会自动排队去做） |
| GET | `/m/view/<id>` | 预览大图；HEIC/TIFF 由电脑端 ffmpeg 转 JPEG |
| GET | `/m/media/<id>` | 视频/音频流，`Accept-Ranges: bytes`，支持拖动（206 Partial Content） |
| GET | `/m/doc/<id>` | 文档预览内容：`{kind: html\|text\|pdf\|none, html, text, note, title, ext, size}`；Office 转 HTML、md 转 HTML、纯文本原样、PDF 只回 `kind` 让手机自己渲染 |
| GET | `/m/download/<id>` | 原文件下载，中文名走 `filename*` |
| POST | `/m/upload?dirId=&sub=` | 老的一次性 multipart 上传（小文件兜底） |
| POST | `/m/up/init` | 断点续传第一步：`{dirId,sub,name,size,token}` → `{uploadId,offset}`，`offset` 就是已经传到哪 |
| PUT | `/m/up/chunk?uploadId=&offset=` | 传一段原始字节（≤32 MB）；进度对不上时回 409 + 真实 `offset`，客户端据此重同步 |
| POST | `/m/up/done?uploadId=` | 收尾：校验总长度 → 算 MD5 → 去重 → 落盘入库；内容重复时回 `skipped` |
| DELETE | `/m/up/abort?uploadId=` | 放弃这次上传，删掉临时分片 |
| GET | `/m/cats` | 全部分类（`direct` 直属文件数、`count` 含子分类） |
| POST | `/m/cat/create` | `{name,parentId,color}` 新建；两级限制由电脑端校验 |
| POST | `/m/cat/rename` | `{id,name}` 改名 |
| POST | `/m/cat/delete` | `{id}` 删除（子分类一并删，文件不动） |
| POST | `/m/cat/assign` | `{fileIds,catIds,mode}`，`mode` = `add` / `remove` / `set` / `clear` |

鉴权：请求头 `X-Ofy-Pair: <8 位配对码>`，或查询参数 `?pair=`（缩略图、视频流这类交给系统播放器/图片库加载的 URL 用后者）。

断点续传的 `uploadId` 是 `sha256(dirId|sub|name|size|token)` 的前 24 位十六进制——`token` 由客户端取文件的「大小 + 修改时间」算，所以同一个文件重试会算出同一个 id，半成品存在电脑端 `数据目录/tmp/mobile-uploads/<id>.part`，7 天没人动会自动清掉。

## 目录结构

```
mobile-app/
├── app/src/main/
│   ├── java/com/ofy/mobile/
│   │   ├── MainActivity.java        # 连接页 + 文件夹列表 + 「按分类找」入口
│   │   ├── BrowserActivity.java     # 文件夹/分类两种视图：网格、搜索、排序、上传、下载、归类
│   │   ├── CategoryActivity.java    # 分类管理：两级新建/改名/删除，点进分类看文件
│   │   ├── ImageViewerActivity.java # 图片全屏预览
│   │   ├── VideoActivity.java       # 视频在线播放（Range 流 + 拖动）
│   │   ├── AudioActivity.java       # 音频在线播放（MediaPlayer + 拖动）
│   │   ├── DocActivity.java         # 文档预览（WebView 显示电脑端解析好的 HTML/文本）
│   │   ├── PdfActivity.java         # PDF 预览（下载到缓存后按页渲染）
│   │   ├── Api.java                 # 接口封装（含分片续传与进度）
│   │   ├── Downloader.java          # 存到系统「下载/只为你管理」
│   │   ├── Models.java              # 接口数据结构（Dir / Sub / Cat / FileItem）
│   │   ├── DirAdapter / SubAdapter / FileAdapter / CatAdapter.java
│   │   ├── BusyDialog.java          # 上传/下载进度弹窗
│   │   ├── Fmt.java / Prefs.java    # 体积时间格式化、媒体类型判断、记住地址与配对码
│   ├── res/                         # 布局、主题、图标（Material 3，品牌蓝 #4F6BF6）
│   └── AndroidManifest.xml
├── tools/
│   ├── prepare-testdata.ps1         # 造隔离测试数据
│   └── build-apk.ps1                # 一键编译
└── gradlew / gradlew.bat            # Gradle 8.13 wrapper
```

## 界面截图

联调时在模拟器（1080×2400）里截的，都在 `docs\` 下：

| 文件 | 内容 |
| --- | --- |
| `docs\screenshot-connect.png` | 连上电脑后的首页（文件夹卡片 + 已连接地址） |
| `docs\screenshot-browser.png` | 文件夹页：子文件夹横排 + 文件网格 + 缩略图 |
| `docs\screenshot-subdir.png` | 钻进子文件夹（面包屑、深层缩略图自动补齐） |
| `docs\screenshot-preview.png` | 图片全屏预览 + 「下载到手机」 |
| `docs\screenshot-detail.png` | 非图片文件的详情（类型/大小/时间/位置） |
| `docs\screenshot-upload-dedup.png` | 重复上传同一张时的去重提示 |
| `docs\screenshot-video-big.png` | 210 MB 的视频直接播放（标题下只有体积和扩展名） |
| `docs\screenshot-video-queue.png` | 视频队列：顶部「上一个 / 1 / 2 / 下一个」，放完自动接下一个 |
| `docs\screenshot-video-play.png` | 小视频在线播放（拖动条、下载入口） |
| `docs\screenshot-audio-play.png` | 「在线听」页：播放/暂停、进度拖动、下载到手机 |
| `docs\screenshot-audio-queue.png` | 音频队列：播放键两侧切上一首 / 下一首，显示「第 1 / 2 首」 |
| `docs\screenshot-doc-word.png` | Word（docx）预览：标题、正文、表格 |
| `docs\screenshot-doc-excel.png` | Excel（xlsx）预览：工作表名 + 完整表格 |
| `docs\screenshot-doc-ppt.png` | PPT（pptx）预览：按页列出每页文字 |
| `docs\screenshot-doc-pdf.png` | PDF 预览：按页渲染、显示总页数 |
| `docs\screenshot-doc-markdown.png` | Markdown 预览：标题、列表、表格、引用块 |
| `docs\screenshot-doc-text.png` | SQL 等纯文本预览：等宽字体、自动换行 |
| `docs\screenshot-upload-resume.png` | 断点续传：从上次的进度继续 |
| `docs\screenshot-categories.png` | 分类页（一级 / 子分类两级） |
| `docs\screenshot-category-files.png` | 按分类浏览文件 + 分类内搜索 |

## 已知边界

- 只在**同一局域网**内可用，走明文 HTTP（家里/办公室内网场景，没有做 TLS）。
- 单文件上限 8 GB（和电脑端扫码上传一致）；分片 4 MB，重试 3 次仍失败就报错，下次点上传会接着传。
- 视频/音频**不设体积上限**（电脑端本来就边读边发、不进内存、不转码）：能不能顺畅看取决于手机解码器和 Wi-Fi，拖动进度时要等电脑端补数据；网太差的话，下载到手机再看更稳。
- 视频能不能播还取决于手机自带解码器：`.rmvb`、部分 HEVC/H.265 或特殊封装的 `.mkv` 解不了，播放页会直接提示改用下载。
- 配对码是安装级、不是每台手机一个账号，电脑端关掉连接就等于全体下线。
- 分类只有两级（电脑端 1.46.0 起就是硬规则），手机端也按两级呈现，子分类下不能再建。
- 分类页里**不能上传**（上传要落到具体文件夹），也不显示子文件夹层级——分类是横向索引，不是目录树。
- 文档预览是「解析后重排」，不是原样还原：Word/PPT 的版式、字体、分栏、SmartArt 会简化成标题＋段落＋表格＋图片；Excel 只给单元格文字（不渲染图表、合并单元格按文字铺开）；文档超过 80 MB 或带加密密码的不解析，会提示下载或去电脑看。
- Office 文档里的图片走 base64 内嵌，超过 6 MB 就只发文字（会提示一句），避免手机内存吃紧。
- PDF 是「先收到手机缓存再逐页渲染」：几十 MB 的 PDF 要等下载完（有进度条），页数超过 60 页只渲染前 60 页；PDF 里的加密、表单、批注不处理。