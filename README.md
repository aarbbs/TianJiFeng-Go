# 天极风 Go · TianJiFeng-Go

天极风 Go 是承影 4 英寸水冷屏的开源控制软件，适用于 Windows x64。**无需安装原厂软件，双击免安装版就能显示硬件负载、时钟和本地图片。** 本项目与硬件厂商无隶属关系。

**[下载 v1.0.0 安装版](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v1.0.0/TianJiFeng-Go_1.0.0_x64-setup.exe)** · **[下载免安装版](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v1.0.0/TianJiFeng-Go_1.0.0_x64.exe)** · [使用与迁移](docs/使用说明.md) · [版本记录](CHANGELOG.md) · [参与开发](CONTRIBUTING.md) · [MIT](LICENSE)

## 原厂驱动和 Go 版怎么选？

**Go 版安装包为 5.21 MiB，比原厂小约 97.3%。** 使用承影 4 英寸屏时，可直接下载免安装版试用。播放视频需另装 [FFmpeg](#可选组件)。

| 对比项 | [原厂 IPS 屏幕控制软件 1.0.57](https://www.tianjifeng.com/download.html) | [TianJiFeng-Go v1.0.0](https://github.com/aarbbs/TianJiFeng-Go/releases/tag/v1.0.0) |
| --- | --- | --- |
| 适用设备 | 云影 360、月影 360、承影 360 | 承影 4 英寸屏，固件 3.2，480 × 480 |
| 安装包 | 193.76 MiB | **5.21 MiB** |
| 程序文件 | 安装目录共 590 个文件，合计 569.85 MiB | 免安装版为 **1 个 EXE**，16.03 MiB |
| 界面 | Electron，包含浏览器、渲染和 GPU 进程 | Go + MyGo 原生控件，无需 WebView |
| 硬件监控 | 支持显示[系统状态](https://www.tianjifeng.com/re-men-chan-pin/cheng-ying360)，随附 `SystemInfos.exe` | Windows 读取负载和内存占用，CPU 温度可选 PawnIO 或 Argus |
| 画面与媒体 | 自带 FFmpeg，提供[承影 360 视频预设素材](https://www.tianjifeng.com/3-download.html) | 内置表盘，支持图片、GIF 和视频，可叠加时钟或负载并保存多套方案 |

### 运行时资源实测

原厂数据沿用此前的真机测试。**Go v1.0.0 安装版待测**，暂不计算本版相对原厂的资源降幅。

| 指标 | 原厂 1.0.57 | Go v1.0.0 安装版 |
| --- | ---: | ---: |
| 进程数 | 7（含 `SystemInfos.exe`） | 待测 |
| 专用工作集 | 497.9 MiB | 待测 |
| 总工作集 | 1,095.2 MiB | 待测 |
| 提交大小 | 724.1 MiB | 待测 |
| 专用 GPU 内存 | 39.3 MiB | 待测 |

复测条件为在同一台电脑上轮流推送 PNG 图片，叠加 CPU 和 GPU 温度。Go 版开启「[以管理员身份启动](docs/startup.png)」，由主程序直接读取 PawnIO。使用 Argus 每 5 秒采样一次，汇总主进程和子进程的读数，取 7 次平均值。总工作集可能重复计入进程间共享的内存。

**切换程序前，请先从托盘退出正在推屏的软件。** 两者不能同时占用同一串口。直接关闭 Go 版窗口仍会继续推屏。

## 界面预览

以下截图展示当前源码的界面，使用示例传感器数据。页首的 v1.0.0 下载仍对应已发布版本。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/preview-dark.png">
  <img alt="表盘编辑与正向预览，示例传感器数据" src="docs/preview.png">
</picture>

[浅色](docs/preview.png) · [深色](docs/preview-dark.png) · [我的方案](docs/profiles.png) · [性能方格](docs/overview.png) · [图层编辑](docs/canvas.png) · [系统设置](docs/settings.png) · [English UI](docs/english.png)

## 安装与运行

从[最新正式版](https://github.com/aarbbs/TianJiFeng-Go/releases/latest)下载一个 EXE 即可。安装版可在「系统 → 软件更新」检查更新。手动升级时，请先从托盘退出程序，再安装或替换 EXE。原有配置和方案会保留。

| Windows x64 | 发布文件 | 使用方式 |
| --- | --- | --- |
| 安装版 | [TianJiFeng-Go_1.0.0_x64-setup.exe](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v1.0.0/TianJiFeng-Go_1.0.0_x64-setup.exe) | 当前用户安装，提供开始菜单、卸载入口和应用内更新 |
| 免安装版 | [TianJiFeng-Go_1.0.0_x64.exe](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v1.0.0/TianJiFeng-Go_1.0.0_x64.exe) | 单文件，放在固定位置后双击运行 |
| 完整性校验 | [SHA256SUMS](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v1.0.0/SHA256SUMS) | 两个 EXE、更新清单与签名归档的 SHA-256 摘要 |

**启动后会自动推屏。** 先退出其他占用串口的程序。只支持 USB `VID_33C3&PID_7796`、型号 `TXW818-ST7701S-4.0inch`、固件 3.2、480 × 480。握手校验通过后才会发送画面。发现多块屏幕时需要选定一块。

## 常用功能

- 双环仪表、数字时钟、性能方格和负载条。预览保持正向，设备支持四个旋转方向。
- 当前源码中，在「表盘」左侧切换内置表盘、媒体、图层和我的方案。预览下方可直接调整输出方向和亮度。在编辑页按 `Ctrl+S` 可将当前画面另存为方案。
- 支持图片、GIF 和静音视频，按屏幕实际尺寸裁切、留边或拉伸。媒体可叠加温度、时钟或负载。首次完整播放视频后自动保存小屏副本，重播优先使用缓存。单个视频缓存上限 128 MiB，总容量上限 512 MiB。
- 界面语言可选自动、中文或 English，外观可选跟随 Windows、浅色或深色，自动恢复上次的窗口大小和位置。登录自启动按需开启，登录启动时自动收起至托盘。
- 正式发布的安装版支持后台下载、确认后验签更新。免安装版提示前往发布页。支持稳定版和含测试版两种通道。签名安装版可选直连、自动或指定加速代理下载。
- 日志只保留今天及前两天，每天最多 256 KiB。

## 可选组件

| 来源 | 可用能力 |
| --- | --- |
| Windows 与 WDDM、NVIDIA NVML | CPU 负载和频率、物理内存、运行时长，可选择集显和独显，读取驱动支持的温度、频率、功耗和风扇 |
| [PawnIO](https://pawnio.eu/) + Windows（默认） | 可读取部分 AMD、Intel CPU 的封装温度和功耗。首次启动可在传感器页授权，也可稍后设置。参见[运行权限与后台占用](docs/使用说明.md#运行权限与后台占用) |
| [Argus](https://github.com/Ray-lea/Argus) | 本机 CPU 封装温度、频率、功耗、显卡与内存监测，取决于硬件支持 |
| [FFmpeg](https://ffmpeg.org/download.html) | 视频、大型 GIF 和超大图片。普通图片和受限大小的 GIF 可直接使用 |

默认无需 Argus 或 AI 客户端。没有可用的 CPU 温度时，双环仪表和数字时钟自动显示负载百分比。程序不捆绑驱动、外部监测工具和 FFmpeg。

## 开发与打包

应用使用 Go 和 MyGo 原生控件，构建时关闭 cgo，详见[项目架构](docs/architecture.md)。使用 Windows x64 和 Go 1.27.3 或更高版本。双击根目录下的 [build.cmd](build.cmd)，或在 PowerShell 中运行 `.\build.cmd`。输入编号并回车，直接回车选择快速编译。输入 `0` 退出。

| 选项 | 跳过菜单直接运行 | 功能 |
| --- | --- | --- |
| 1 快速编译 | `.\build.cmd portable` | 免安装版，带 Star 提醒和版本检查，无需 NSIS |
| 2 常规打包 | `.\build.cmd standard` | 免安装版和安装包，带 Star 提醒和版本检查 |
| 3 签名打包 | `.\build.cmd signed` | 两个 EXE、签名更新包及清单，安装版支持应用内更新。需要[签名密钥](CONTRIBUTING.md#应用更新) |
| 4 本地打包 | `.\build.cmd offline` | 两个 EXE，不绑定更新仓库，关闭版本检查和 Star 提醒 |
| 5 项目检查 | `.\build.cmd check` | 验证依赖，运行 `go vet` 和全量测试 |

构建结果和 `SHA256SUMS` 保存在各自的目录中，例如 `dist\portable` 和 `dist\standard`。脚本只在本机打包。选项 1 至 3 默认绑定 `aarbbs/TianJiFeng-Go`，可用 `.\build.cmd standard -repo OWNER/REPO` 切换仓库。

MyGo CLI 由 `go.mod` 固定版本。制作安装包需要 NSIS，MyGo 在本机缺少时尝试下载并校验。原命令 `go run ./tools/release` 仍默认不绑定仓库，直接输出到 `dist`。更多选项见[打包说明](CONTRIBUTING.md#打包)。

本版已通过视频播放与缓存测试，真机推屏和断线重连待复测。
