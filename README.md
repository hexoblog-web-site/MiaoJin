<div align="center">

<img src="docs/logo.png" width="88" alt="MiaoJin">

# 描金 · MiaoJin

**给民间故事描一道金边**

一张背景　·　一个人物　·　两行大字　——　三十秒，一张 1920×1080 的封面

[![Release](https://img.shields.io/badge/release-0.1.0-C8A046?style=flat-square)](https://github.com/hexoblog-web-site/MiaoJin/releases)
[![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4?style=flat-square&logo=windows&logoColor=white)]()
[![Size](https://img.shields.io/badge/exe-7.8%20MB-C8A046?style=flat-square)]()
[![License](https://img.shields.io/badge/license-MIT-3DA639?style=flat-square)](LICENSE)

[下载](#下载)　·　[快速开始](#快速开始)　·　[界面](#界面)　·　[功能](#功能)　·　[构建](#从源码构建)　·　[版本记录](#版本记录)

</div>

![封面示例](docs/screenshot.jpg)

---

## 这是什么

描金是一门老手艺——用金粉在器物上勾描纹样，一描就是几百年。

这个小工具做的是同一件事：把金黄的标题字，描上墨黑的边，压到一张山水画上。

它是给民间故事类短视频配封面用的。这类封面其实只有三个元素：一张古意背景、一个站在画里的人、两行大字。用 PS 做，换一次标题就要重描一次边；用描金，改完字直接导出。

全程在本地跑：双击 exe，浏览器自动打开操作界面，图片不出本机、不联网、不登录。

## 下载

到 [**Releases**](https://github.com/hexoblog-web-site/MiaoJin/releases) 下载 `miaojin.exe`（约 7.8 MB，单文件，无需安装）。

> exe 没有代码签名，首次运行时 Windows SmartScreen 可能拦一下，点「更多信息 → 仍要运行」即可。

## 快速开始

**1.** 把 `miaojin.exe` 放到一个空文件夹

**2.** 在同级建三个文件夹：

```
my-covers/
├── miaojin.exe
├── background/      背景图  jpg / png / webp
├── characters/      人物图  透明背景 png
├── fonts/           字体    ttf / otf
└── covers/          导出的封面（首次导出时自动创建）
```

**3.** 往里面丢素材，双击 `miaojin.exe`

**4.** 左栏悬停选图 → 中间直接拖字 → 顶栏导出

> 没有素材时界面是空的，这是正常的——放几张图进 `background/` 刷新一下就行。

## 界面

整个窗口分三块，从左到右是「找素材 → 看效果 → 调样式」：

| 区域 | 作用 |
|---|---|
| **左栏** | 背景 / 人物两个分类，缩略图悬停出现「选择」，点一下进画布；选完自动收起，把地方让给画布 |
| **中栏** | 画布按 16:9 自适应铺满，下面是一条文字输入，直接改分类和标题 |
| **右栏** | 只显示当前选中对象的属性，分类、标题各一个 tab |

文字在画布上可以直接拖着走，靠近中线会自动吸附对齐。

## 功能

**排版**

| 项目 | 说明 |
|---|---|
| 自动折行 | 标题太长会自动缩字号；折行时行与行长度均衡，不会出现末行只剩一个字 |
| 竖排 | 一个字一列，自右向左 |
| 字间距 / 行高 / 对齐 | 左、中、右、两端对齐，末行不撑开 |
| 横竖混排 | 分类竖排、标题横排这种组合可以直接做 |

**样式**

| 项目 | 说明 |
|---|---|
| 描边 | 用距离场精确计算，16 px 和 60 px 一样粗细均匀；可选外侧 / 居中 / 内侧 |
| 渐变填充 | 双色 + 角度 |
| 投影 / 外发光 | 模糊半径可调，发光只虚化不外扩，不会把字糊成方块 |
| 旋转 / 倾斜 | 单独或叠加 |
| 样式预设 | 一套调好存下来，下次一键套用 |

**工作流**

| 项目 | 说明 |
|---|---|
| 撤销 / 重做 | 60 步快照 |
| 文字吸附 | 画布中线、两行文字中心互相吸附 |
| 微调 | 方向键 1 px，Shift + 方向键 10 px |
| 导出 | 1920×1080 JPEG，自动二分搜索质量，稳定压在 200 KB 内 |

## 快捷键

| 操作 | 按键 |
|---|---|
| 撤销 | <kbd>Ctrl</kbd> + <kbd>Z</kbd> |
| 重做 | <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>Z</kbd> |
| 导出 | <kbd>Ctrl</kbd> + <kbd>S</kbd> |
| 微调位置 | <kbd>↑</kbd> <kbd>↓</kbd> <kbd>←</kbd> <kbd>→</kbd> |
| 快速微调 | <kbd>Shift</kbd> + 方向键 |
| 缩放人物 | 鼠标滚轮 |

## 从源码构建

需要 Go 1.21 以上：

```bash
cd source
go build -ldflags="-H windowsgui -s -w" -o ../miaojin.exe .
```

Windows 上也可以直接双击根目录的 `build.bat`，产物是 `miaojin.exe`。

`-H windowsgui` 隐藏控制台窗口，`-s -w` 去掉符号表，最终约 7.8 MB。

## 代码结构

```
source/
├── main.go      本地 HTTP 服务、素材列表、缩略图、导出
├── render.go    合成流程、默认版面、JPEG 大小控制
├── text.go      排版引擎：折行、竖排、描边、投影、发光、仿射变换
└── index.html   整个操作界面（单文件，无框架，无构建步骤）
```

<details>
<summary><b>技术笔记（点开看）</b></summary>

**描边为什么快**

最开始用逐像素邻域膨胀，311 px 的字要跑约 3.5 亿次运算，单次预览 1.55 秒。改成 Felzenszwalb 精确欧氏距离变换后是 O(n)，结果与圆形膨胀在数学上等价，预览降到 0.28 秒。内描边则是先反相再腐蚀。

**为什么不会糊**

外发光如果先按半径膨胀再模糊，字间距小的时候会连成一片。实际做法是先小幅膨胀（半径的三分之一）再模糊，光晕有了，字形还在。

**导出怎么压在 200 KB 内**

按体积反推质量，二分搜索最多 7 次，先试 85，超了就往 28–85 中间收，能出多大就多大，但绝不越线。

**缩略图**

素材原图 1.4–1.8 MB 一张，首屏十几张就是 11.9 MB。加了 `/thumb/` 接口按需缩放并缓存，首屏降到 170 KB。

</details>

## 素材与字体

仓库**不包含**背景、人物和成品封面——体积大，且版权各自归属原作者，请自行准备素材放进对应目录。

随仓库分发一个默认字体：[思源宋体 Black](fonts/NotoSerifSC-Black.ttf)，SIL Open Font License 1.1，可自由使用、修改与再分发，许可证见 [OFL-NotoSerifSC.txt](fonts/OFL-NotoSerifSC.txt)。为控制体积，已裁切到 GB2312 常用字集（7728 个字符，含 ASCII 与中文标点），极生僻的字可能缺字。

**想用自己的字体**：把 ttf/otf 放进 `fonts/`，再新建 `fonts/default.txt`，里面写一行字体文件名，例如：

```
MyFont.ttf
```

程序启动时会优先用它作为默认字体，字号与位置会按字体自动匹配一套合适的值。

> 字体只从本地 `fonts/` 目录读取，程序不会内置、上传或下载任何字体。

## 版本记录

### 0.1.0 — 2026-11-29

首个公开版本。

- 默认版面即常用版面：金黄 `#FFDE01` + 16 px 墨边，分类紧排贴左上、标题居中贴底
- 排版引擎：均衡折行、竖排、精确描边、投影、发光、旋转倾斜
- 导出 1920×1080 JPEG，自动压在 200 KB 内（细节多的图也能压住）
- 撤销 / 重做、样式预设、文字吸附与微调
- 字体可替换：`fonts/default.txt` 指定默认字体，字号位置随字体自动适配

## 许可

代码部分 [MIT](LICENSE)。随仓库分发的字体为 SIL OFL 1.1，示例素材遵循各自原授权。
