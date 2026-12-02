# PudMusic · 布丁音乐

一款面向 macOS 和 Windows 的桌面音乐播放器。

PudMusic 使用 Go 和 [MyGo](https://github.com/egoist/mygo) 原生 UI 构建，在 [Biu](https://github.com/wood3n/biu) 的基础上重新实现并扩展。界面不依赖 WebView，音频播放链路使用 Go 解码器和操作系统音频能力，播放、下载与解码均为应用内实现，不依赖系统 ffmpeg 或其他外部解码组件。

> 项目仍在持续开发中。功能、平台支持和安装包状态会随版本变化。

[下载 Releases](https://github.com/ShellMonster/PudMusic/releases) · [报告问题](https://github.com/ShellMonster/PudMusic/issues)

## 界面预览

### 首页与播放条（浅色 / 深色）

<p align="center">
  <img src="docs/screenshots/readme/home-light.png" alt="布丁音乐浅色主题首页、侧栏与播放条" width="900">
</p>

<p align="center">
  <img src="docs/screenshots/readme/home-dark.png" alt="布丁音乐深色主题首页、侧栏与播放条" width="900">
</p>

### 迷你播放器

<p align="center">
  <img src="docs/screenshots/readme/mini-player.png" alt="布丁音乐迷你播放器" width="380">
</p>

截图来自当前版本的实际应用界面。展示内容仅用于说明界面，不代表推荐或授权任何具体音乐内容。

## 功能

### 播放与音频

- 播放 B 站音乐内容，支持登录后获取可用的在线音质档位。
- 支持 Hi-Res 无损和 AAC 等在线音质；切换音质后会重新取流并从原播放位置继续。
- 支持本地 FLAC、MP3、WAV、AIFF/AIFC、AAC、M4A 和 OGG Vorbis。
- 支持播放速度调整、音量均衡和睡眠定时。
- 重启后恢复播放队列、当前歌曲和播放位置，恢复后保持暂停。
- 缓存网络封面，减少重复下载。

### 音乐库与内容发现

- 探索首页：快速续播与常听快捷卡、精选音乐推荐、本周最热榜单与新歌速递，支持漫游连播和播放全部。
- 统一搜索：提供综合、歌曲、视频、UP 主、本地与收藏五档筛选；综合页汇总最佳匹配、相关单曲、UP 主预览与离线本地命中。
- UP 主空间、关注动态与我的关注：UP 主空间分动态、投稿、收藏夹、合集四档浏览；我的关注按分组筛选，关注动态支持按 UP 主浏览。
- 收藏夹、合集与系列：统一响应式曲目表，支持排序、歌单内筛选、多选与浮动批量操作；点赞同步到指定收藏夹，收藏可多选加入多个歌单。
- 本地音乐库与下载管理：提供全部歌曲、专辑墙、艺人、文件夹与下载管理五档视图，支持拖放导入与目录监控；下载可选音频或视频格式，并按全部 / 进行中 / 已完成 / 失败筛选。
- 稍后再看与历史记录：支持关键词与日期范围筛选；历史记录显示播放进度并可开关记录上报，稍后再看支持清除已看完条目。
- 听歌统计：支持近 7 天、近 30 天、今年与全部四档周期，展示收听时长、趋势柱图、Top 歌曲与 Top 艺人。
- 扫码登录：本地生成 B 站登录二维码，区分待扫码、已扫待确认与失效刷新状态。

### 队列与播放器

- 4+1 主工作区：可折叠与拖拽调宽的分组侧栏（探索、我的音乐、我的歌单及固定底栏）、极简顶栏（含统一搜索与 `⌘K` 命令面板），以及默认收起的可停靠右侧上下文工作栏（宽窗内联停靠，窄窗退回浮层），统一承载播放队列、同步歌词、歌曲评论与多 P 分集。
- 底部播放坞：顶部通栏进度条，集成音质与十段均衡器（EQ）弹层、倍速与睡眠定时、分集、下载、歌词及队列入口。
- 播放队列：顺序、循环、随机、单曲四档模式，支持拖动排序、立即播放、下一首播放和添加到队列；B 站合集可展开收起并连播，支持整体或单个限成「仅播第一首」。
- 三态全屏播放器：顶栏切换「歌词舞台」「MV 影院」「频谱与 EQ」三种舞台，另可切换播放队列封面墙；歌词舞台在窄窗下自动切为紧凑曲目头与通栏同步歌词，MV 影院支持清晰度切换与弹幕，频谱与 EQ 提供实时多柱频谱和十段均衡器（支持预设与自定义保存）。
- 桌面悬浮歌词：独立透明置顶浮窗，支持逐字卡拉 OK 高亮、单行 / 双行切换、悬停播控与锁定点击穿透（默认快捷键 `D` 开关、`L` 锁定/解锁）。
- 双形态迷你播放器：支持卡片态（含可展开歌词卷帘）与极简条一键切换，自动记忆窗口位置。
- macOS 刘海播放器：配色与声学工作台主题对齐；收起时在刘海两翼显示封面与频谱，展开为完整播放卡。
- 列表加载时显示与内容同形的骨架屏，不再是空白等待。

### 桌面集成

- 系统托盘或菜单栏入口。
- 单实例运行和开机自启。
- 系统媒体控制。
- 双击音频文件，或将文件拖到程序坞图标上打开。
- 支持 `biu://` 链接和常见音频文件关联。
- 自动更新。
- 设置中心：支持设置项搜索，涵盖常规、外观（浅/深色与四套点缀色预设）、菜单、快捷键、代理与关于六档配置。

## 支持平台

| 平台 | 架构 | 状态 |
|---|---|---|
| macOS | arm64 / amd64 | 支持 |
| Windows | amd64 / arm64 | 支持 |
| Linux | amd64 / arm64 | 最小可发行 |

macOS 当前提供 DMG 安装包，首次打开未公证的应用时可能需要在系统提示中确认打开。Windows 当前提供 amd64 和 arm64 安装包，安装包未进行代码签名，系统可能显示 SmartScreen 提示。Linux 提供 Debian/Ubuntu 的 `.deb` 包与通用 `.tar.gz` 自装包（含 `install.sh`，装入 `~/.local`），Arch 用户可用随包 `PKGBUILD` 自行 `makepkg -si`。

## 当前边界

- 当前只支持 B 站扫码登录。
- `internal/ui/router.go` 登记的 14 条路由里已经有 13 条有自己的画法
  （`builtPage`）并接上真数据；剩下 `/empty`（空状态落地页）按设计该空，
  走的是这一页自己的空状态。
- 本地暂不支持 WMA。
- AIFF/AIFC 目前只支持未压缩 PCM，压缩编码无法播放。
- MP4、M4A 或 MP4 相关容器中的 ALAC 音轨暂不支持。
- B 站音乐 MV 支持边放边看和影院模式，但播放器仍以音频为主。
- 杜比音轨不能手动选择；不同平台的系统解码能力也不同。
- Windows 的 AAC/有损在线音频路径依赖 Media Foundation，部分场景的实际播放表现可能与 macOS 不同。
- Linux 首发是**最小可发行**：登录态（扫码登录）、AAC/M4A 解码、视频播放和 MPRIS 媒体控制还没接（各留后续票）。托盘图标走 AppIndicator——桌面不带 `libayatana-appindicator3` 的发行版上它建不出来（应用照跑，记一行日志），这一档没有系统级回归覆盖（见 `.github/workflows/linux.yml` 的 E2E 注释）。
- macOS 和 Windows 的系统媒体控件能力不同，例如 Windows 媒体浮窗当前不显示封面。
- 当前不提供 Mac App Store 版本。

## 技术栈

| 领域 | 技术 |
|---|---|
| 主要语言 | Go |
| 桌面 UI | [MyGo](https://github.com/egoist/mygo) 原生即时模式 UI |
| 应用打包 | MyGo CLI、macOS DMG、Windows NSIS 安装包、Linux tar.gz/deb/PKGBUILD |
| 音频链路 | Go 解码器、macOS AudioToolbox、Windows Media Foundation |
| 平台集成 | 文件关联、URL Scheme、单实例、托盘/菜单栏、开机自启、系统媒体会话 |
| 在线内容 | B 站公开内容与扫码登录后的可用接口 |

主要开源依赖包括：

- `github.com/egoist/mygo`：原生 UI、应用生命周期和打包。
- `github.com/ebitengine/purego`：调用部分 macOS 系统 API。
- `github.com/mewkiz/flac`：FLAC 处理。
- `github.com/tphakala/go-m4a`：M4A/MP4 容器处理。
- `github.com/Eyevinn/mp4ff`：MP4/DASH 相关处理。
- Ogg Vorbis 相关库：OGG Vorbis 音频处理。
- 仓库内 vendor 的 `tphakala/go-mp3`：MP3 解码。

完整依赖和许可证信息见 [`NOTICE`](NOTICE)、[`LICENSE`](LICENSE) 和 [`resources/licenses/THIRD-PARTY-NOTICES.txt`](resources/licenses/THIRD-PARTY-NOTICES.txt)。

## 安装与运行

### 下载发行版

从 [Releases](https://github.com/ShellMonster/PudMusic/releases) 下载对应平台的安装包：

- macOS：DMG
- Windows：amd64 或 arm64 安装包
- Linux：Debian/Ubuntu 用 `.deb`；其余发行版用 `.tar.gz`（`sh install.sh` 装入 `~/.local`）；Arch 用 `PKGBUILD`（`makepkg -si`）。

### 从源码运行

需要 Go 1.27 或更新版本：

```sh
go run .
```

### 构建与测试

```sh
go build ./...
go vet ./...
go test ./...
```

构建安装包：

```sh
scripts/build.sh
```

构建 Windows 安装包需要安装 NSIS。应用使用 MyGo CLI 进行跨平台打包。Linux 目标在 Linux 上直接打，在任何宿主上交叉打也可以（MyGo 不用 cgo）：

```sh
scripts/build.sh linux/amd64 linux/arm64
```

## 项目来源与致谢

PudMusic 是对 [Biu](https://github.com/wood3n/biu) 的 Go 原生 UI 重构与扩展。项目保留了 Biu 作为音乐播放器的产品方向，并根据 MyGo 的原生桌面能力重新实现界面、播放链路和平台集成。

感谢以下项目和社区提供的基础能力与参考：

- [MyGo](https://github.com/egoist/mygo)：Go 原生桌面 UI 框架与应用打包工具。
- [Biu](https://github.com/wood3n/biu)：项目参考和重构来源。
- [mewkiz/flac](https://github.com/mewkiz/flac)：FLAC 处理。
- [tphakala/go-m4a](https://github.com/tphakala/go-m4a)：M4A/MP4 容器处理。
- [Eyevinn/mp4ff](https://github.com/Eyevinn/mp4ff)：MP4 相关处理。
- [ebitengine/purego](https://github.com/ebitengine/purego)：Go 与系统 API 的互操作支持。

使用、修改和分发本项目及其依赖时，请遵守各自的许可证要求。

## 许可证

本项目使用 PolyForm Noncommercial 1.0.0 发布。项目基于 Biu 的公开项目进行重构，Biu 的版权和许可证要求见 [`LICENSE`](LICENSE)。商业化使用需要另行取得原作者授权。

第三方依赖的许可证原文随项目和安装包提供，详见 [`NOTICE`](NOTICE) 与 [`resources/licenses/THIRD-PARTY-NOTICES.txt`](resources/licenses/THIRD-PARTY-NOTICES.txt)。
