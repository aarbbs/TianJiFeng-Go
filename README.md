# 天极风 Go · TianJiFeng-Go

在 Windows x64 上为承影 4 英寸水冷屏显示硬件数据、时钟和本地媒体。应用使用 Go 和 MyGo 原生控件，关闭 cgo，无需安装原厂软件。项目与硬件厂商无隶属关系。

[使用与迁移](docs/使用说明.md) · [架构](docs/architecture.md) · [参与开发](CONTRIBUTING.md) · [版本记录](CHANGELOG.md) · [MIT](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/preview-dark.png">
  <img alt="表盘编辑与正向预览，示例传感器数据" src="docs/preview.png">
</picture>

[浅色](docs/preview.png) · [深色](docs/preview-dark.png) · [我的方案](docs/profiles.png) · [性能方格](docs/overview.png)

## 安装与运行

[下载最新正式版](https://github.com/aarbbs/TianJiFeng-Go/releases/latest) · [English UI](docs/english.png)

首次从 v0.5 或更早版本升级，请先退出旧版，再手动安装或更换免安装版。只需下载一个 EXE。

| Windows x64 | 发布文件 | 使用方式 |
| --- | --- | --- |
| 安装版 | `TianJiFeng-Go_0.6.1_x64-setup.exe` | 当前用户安装，提供开始菜单和卸载入口 |
| 免安装版 | `TianJiFeng-Go_0.6.1_x64.exe` | 单文件，放在固定位置后双击运行 |
| 完整性校验 | `SHA256SUMS` | 两个 EXE、更新清单与签名归档的 SHA-256 摘要 |

**启动后会自动推屏。** 先退出其他占用串口的程序。只支持 USB `VID_33C3&PID_7796`、型号 `TXW818-ST7701S-4.0inch`、固件 3.2、480 × 480。握手校验通过后才会发送画面。发现多块屏幕时需要选定一块。关闭窗口会收起至托盘并继续推送。要结束程序，请右击托盘图标选择“退出”。

## 常用功能

- 双环仪表、数字时钟、性能方格和负载条。预览保持正向，设备支持四个旋转方向。
- 内置表盘与媒体互斥。在「我的方案」按名称保存、切换、更新和删除多套本机配置。
- 支持图片、GIF 和静音视频，按屏幕实际尺寸裁切、留边或拉伸。媒体可叠加温度、时钟或负载。
- 界面语言可选自动、中文或 English，外观可选跟随 Windows、浅色或深色，自动恢复上次的窗口大小和位置。登录自启动按需开启，登录启动时自动收起至托盘。
- 正式发布的安装版支持后台下载、确认后验签更新。免安装版提示前往发布页。支持稳定版和含测试版两种通道。
- 日志只保留今天及前两天，每天最多 256 KiB。

## 可选组件

| 来源 | 可用能力 |
| --- | --- |
| Windows 与 WDDM、NVIDIA NVML | CPU 负载和频率、物理内存、运行时长，可选择集显和独显，读取驱动支持的温度、频率、功耗和风扇 |
| [PawnIO](https://pawnio.eu/) + Windows（默认） | 首次启动可在传感器页授权，也可稍后设置。 独立读取部分 AMD、Intel CPU 的封装温度和功耗。记住授权选择，已有管理员权限时直接采集 |
| [Argus](https://github.com/Ray-lea/Argus) | 本机 CPU 封装温度、频率、功耗、显卡与内存监测，取决于硬件支持 |
| [FFmpeg](https://ffmpeg.org/download.html) | 视频、大型 GIF 和超大图片。普通图片和受限大小的 GIF 可直接使用 |

默认无需 Argus 或 AI 客户端。没有可用的 CPU 温度时，双环仪表和数字时钟自动显示负载百分比。程序不捆绑驱动、外部监测工具和 FFmpeg。

## 开发与打包

使用 Windows x64 和 Go 1.27.3 或更高版本，在仓库根目录运行以下 PowerShell 命令。

```powershell
$env:CGO_ENABLED = '0'
$env:GOFLAGS = '-tags=mygo_nowebview'
go test ./...
go vet ./...
go run ./tools/release
```

MyGo CLI 的版本由 `go.mod` 固定。制作安装版需要 NSIS，MyGo 在本机缺少时尝试下载并校验。可执行文件位于 `bin/windows-amd64`，发布文件位于 `dist`。CI 不会自动发布或签名。开源声明可在程序的「系统」页查看。

发布者可用 `go run ./tools/release -repo OWNER/REPO` 绑定公开仓库。签名更新还需要公钥参数和对应的私钥，参见[发布配置](CONTRIBUTING.md#应用更新)。

原型已在上述屏幕成功推送。本版保留原有帧协议，真机推屏、视频和断线重连仍需回归验证。
