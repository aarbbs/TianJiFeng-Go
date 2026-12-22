# 天极风 Go · TianJiFeng-Go

天极风 Go 是承影 4 英寸水冷屏的开源控制软件，适用于 Windows x64。**无需安装原厂软件，双击免安装版就能显示硬件负载、时钟和本地图片。** 本项目与硬件厂商无隶属关系。

**[下载 v0.7.0 安装版](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v0.7.0/TianJiFeng-Go_0.7.0_x64-setup.exe)** · **[下载免安装版](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v0.7.0/TianJiFeng-Go_0.7.0_x64.exe)** · [使用与迁移](docs/使用说明.md) · [版本记录](CHANGELOG.md) · [参与开发](CONTRIBUTING.md) · [MIT](LICENSE)

**v0.7.0** 支持在[启动设置](docs/startup.png)中选择以管理员身份运行。普通表盘优先用 Windows 获取显卡读数，收起窗口后释放预览图。使用 PawnIO 的用户可以选择让主程序直接采集，省去独立助手。

## 原厂驱动和 Go 版怎么选？

**Go 版安装包比原厂小约 97.3%。** 如果只看硬件负载、时钟或播放小型 GIF，也可以直接用免安装版。原厂软件自带 FFmpeg，Go 版播放视频时需另行配置。

| 对比项 | [原厂 IPS 屏幕控制软件 1.0.57](https://www.tianjifeng.com/download.html) | [TianJiFeng-Go v0.7.0](https://github.com/aarbbs/TianJiFeng-Go/releases/tag/v0.7.0) |
| --- | --- | --- |
| 安装包 | 193.76 MiB | **5.18 MiB** |
| 程序文件 | 安装目录共 590 个文件，合计 569.85 MiB | 免安装版为 **1 个 EXE**，15.90 MiB |
| 界面 | Electron，包含浏览器、渲染和 GPU 进程 | Go + MyGo 原生控件，无需 WebView |
| 适用设备 | 云影 360、月影 360、承影 360 | 仅承影 4 英寸屏，固件 3.2，480 × 480 |
| 硬件监控 | 支持显示[系统状态](https://www.tianjifeng.com/re-men-chan-pin/cheng-ying360)，随附 `SystemInfos.exe` | 通过 Windows 读取负载和内存占用，可选集显或独显。需要 CPU 温度时可启用 PawnIO 或 Argus |
| 画面设置 | 厂商提供[承影 360 视频预设素材](https://www.tianjifeng.com/3-download.html) | 可将负载表盘和叠加时钟的 GIF 存为两套方案，切换时保留屏幕方向和传感器设置 |

文件大小取自本机原厂 1.0.57 安装包及安装目录和 Go v0.7.0 发布文件（1 MiB = 1,048,576 字节）。Go 版不含[可选组件](#可选组件)。

**试用 Go 版无需卸载原厂软件。** 两者不能同时占用同一串口。先彻底退出原厂软件，再启动 Go 版。要切回原厂，请右击 Go 版托盘图标选择「退出」，直接关闭窗口仍会继续推屏。

### v0.7.0 如何减少后台占用

| 使用场景 | 程序行为 |
| --- | --- |
| 双环仪表、数字时钟、负载条 | 优先用 WDDM 获取温度和负载。只有基础读数缺失、查看传感器详情或使用性能方格时，才按需加载 NVIDIA NVML |
| 使用 PawnIO 读取 CPU 温度和功耗 | 默认由普通权限主程序和采集助手配合，助手按采样间隔唤醒。开启「系统 → 启动与屏幕 → 以管理员身份启动」后，重启并确认 UAC，主程序直接采集 |
| 收起窗口或最小化 | 释放桌面预览图。未推屏、仅播放媒体或只叠加时钟时暂停硬件采样，带温度或负载的画面继续刷新 |

在 RTX 5070 Ti 上用 Argus 单独测量显卡采集测试进程，只用 WDDM 时提交大小为 **47.7 MiB**，加载 NVML 后为 **68.4 MiB**。这两个数值仅覆盖采集测试进程。该驱动在停止采样后仍保留了已加载的模块。若不需要显存、频率、功耗等读数，可在「传感器 → 监测显卡」关闭 NVML 后重启程序。

### 原厂与 Go v0.6.1 的历史采样

同一台电脑上，原厂 7 个进程的专用工作集合计 568.5 MB，Go 版 2 个进程合计 55.4 MB。**按这两次采样计算，Go 版的专用工作集小了 513.1 MB（约 90.3%）。**

原厂采样时 GPU 正在解码视频，Go 版显示的是 3D 引擎。两次采样未确认使用相同的画面和帧率，以下差距仅供参考。播放视频或启用独立采集进程时，Go 版的进程数和资源占用也会变化。

| 进程组指标 | 原厂 1.0.57 | Go v0.6.1 免安装版 |
| --- | ---: | ---: |
| 专用工作集 | 568.5 MB | **55.4 MB** |
| 总工作集 | 1.18 GB | 138.9 MB |
| 提交大小 | 963.1 MB | 199.8 MB |
| CPU（内核 + 用户） | 1.2% | 0% |
| GPU | 3.7%（视频解码） | 0%（3D） |
| 专用 GPU 内存 | 293.2 MB | 25.5 MB |
| 进程 / 线程 | 7 / 266 | **2 / 58** |
| 电源使用情况 | 中 | 非常低 |

<details>
<summary>查看其他资源读数和采样说明</summary>

| 指标 | 原厂 1.0.57 | Go v0.6.1 免安装版 |
| --- | ---: | ---: |
| 共享工作集 | 638.2 MB | 83.5 MB |
| 共享 GPU 内存 | 158.6 MB | 2.4 MB |
| 分页池 / 非分页池 | 6.3 MB / 356 KB | 1.4 MB / 56 KB |
| 句柄 | 6,670 | 1,072 |
| 上下文切换 | 3,062 次/秒 | 97 次/秒 |
| 缺页（其中硬缺页） | 18,265 次/秒（0 次/秒） | 0 次/秒（0 次/秒） |
| I/O 总速率 | 2.4 MB/s | 1 KB/s |
| I/O 读取 / 写入 | 152 KB/s / 2.0 MB/s | 1 KB/s / 0 KB/s |
| 其他 I/O | 333 KB/s | 0 KB/s |
| 磁盘读取 / 写入 | 0 KB/s / 0 KB/s | 0 KB/s / 0 KB/s |

资源读数沿用监测工具的显示单位和精度。专用工作集只统计各进程独占的物理内存。CPU 为内核与用户两项读数之和，0% 也可能有低于显示精度的活动。I/O 包含磁盘以外的操作。两款程序启动时间不同，因此省略累计 CPU 时间和累计读写量。

如需复测，请在同一台电脑上轮流连接同一块屏幕，使用相同的素材、帧率和窗口状态。待推屏稳定后，分别记录相同时长内各进程组的平均值和峰值，并注明是否启用了额外的传感器或解码器。

</details>

## 界面预览

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/preview-dark.png">
  <img alt="表盘编辑与正向预览，示例传感器数据" src="docs/preview.png">
</picture>

[浅色](docs/preview.png) · [深色](docs/preview-dark.png) · [我的方案](docs/profiles.png) · [性能方格](docs/overview.png) · [系统设置](docs/settings.png) · [English UI](docs/english.png)

## 安装与运行

从[最新正式版](https://github.com/aarbbs/TianJiFeng-Go/releases/latest)下载一个 EXE 即可。已启用签名更新的安装版可在「系统 → 软件更新」检查更新。免安装版或从 v0.5 及更早版本升级的用户，请先从托盘退出旧版，再安装或替换 EXE。原有配置和方案会保留。

| Windows x64 | 发布文件 | 使用方式 |
| --- | --- | --- |
| 安装版 | [TianJiFeng-Go_0.7.0_x64-setup.exe](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v0.7.0/TianJiFeng-Go_0.7.0_x64-setup.exe) | 当前用户安装，提供开始菜单、卸载入口和应用内更新 |
| 免安装版 | [TianJiFeng-Go_0.7.0_x64.exe](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v0.7.0/TianJiFeng-Go_0.7.0_x64.exe) | 单文件，放在固定位置后双击运行 |
| 完整性校验 | [SHA256SUMS](https://github.com/aarbbs/TianJiFeng-Go/releases/download/v0.7.0/SHA256SUMS) | 两个 EXE、更新清单与签名归档的 SHA-256 摘要 |

**启动后会自动推屏。** 先退出其他占用串口的程序。只支持 USB `VID_33C3&PID_7796`、型号 `TXW818-ST7701S-4.0inch`、固件 3.2、480 × 480。握手校验通过后才会发送画面。发现多块屏幕时需要选定一块。

## 常用功能

- 双环仪表、数字时钟、性能方格和负载条。预览保持正向，设备支持四个旋转方向。
- 在「表盘」顶部切换内置表盘、媒体和我的方案。可按名称保存、应用、更新和删除多套本机配置。
- 支持图片、GIF 和静音视频，按屏幕实际尺寸裁切、留边或拉伸。媒体可叠加温度、时钟或负载。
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

原型已在上述屏幕成功推送。本版保留原有帧协议，真机推屏、视频和断线重连仍需回归验证。
