# 参与开发

项目面向 Windows amd64，使用纯 Go 和 MyGo 原生界面。请在问题报告中附上设备型号、固件版本、屏幕尺寸、重现步骤和预期结果。上传日志前移除序列号、用户名、私有路径和原厂素材。

## 本地检查

使用 Go 1.27.3 或更高版本，在仓库根目录运行以下 PowerShell 命令。

```powershell
$env:CGO_ENABLED = '0'
$env:GOFLAGS = '-tags=mygo_nowebview'
go mod verify
go fmt ./...
go vet ./...
go test -count=1 ./...
go test -run '^$' -bench BenchmarkDial -benchmem ./internal/app
```

测试使用内存串口和 MyGo 测试窗口。媒体测试用 FFmpeg 生成短时 4K 片段，未安装时跳过该测试。常规测试不触碰硬件屏幕或登录启动项。

## 可选检查

- 在安装并运行 Argus 的同一 Windows 用户下设置 `$env:TJF_TEST_ARGUS = '1'`，运行 `go test -count=1 -run TestArgusLive -v ./internal/sensors`。
- 在普通权限下可将 `TJF_MODULE_ZIP` 设为官方 `release_0_2_12.zip` 的绝对路径，运行 `go test -count=1 -v -run TestCPUReadings ./internal/sensors` 验证整包与两份模块，不加载驱动。仅在本人确认使用已安装的兼容驱动时，可在管理员终端运行 `go test -count=1 -run '^TestPawnIOLive$' -v ./internal/sensors -args -pawnio-test-archive="$env:TJF_MODULE_ZIP"`，采集约三秒温度和功耗。
- `TJF_RECORDED_INFO` 用于在内存中回放十六进制握手应答。请勿将真实设备应答提交到仓库。
- 退出其他 Go 版实例，使用 `go run -tags mygo_nowebview,previewcheck ./cmd/tianjifeng` 运行 25 秒桌面预览。此模式禁用串口打开、偏好写入和事件日志，请勿在预览期间手动发起硬件操作。
- 真机检查应覆盖启动、停止、旋转、设备拔插、多端口、媒体结束与托盘恢复。确认 USB 身份和握手后才能推送，保持其他端口不受影响。

### 更新说明截图

测试用固定示例值绘制界面。设置 `TJF_PAGES` 为已存在的绝对目录，可以同时输出各设置页示例。

```powershell
$env:TJF_PREVIEW = Join-Path $PWD 'docs\preview.png'
$env:TJF_DARK = Join-Path $PWD 'docs\preview-dark.png'
go test -count=1 -run 'TestDashboard|TestFollowWindowsAndResize' ./internal/app
```

## 打包

1. 同步 `mygo.json` 和 `internal/prefs/preferences.go` 的版本号，更新 `CHANGELOG.md`。图标源位于 `internal/brand`，修改图标后用 `go run ./tools/icon` 更新 PNG。
2. 更新依赖时，将可执行文件实际链接的 Go 模块名称、版本和许可证同步到 `third_party/THIRD_PARTY_NOTICES.txt`，包含 Go 和 Go 字体的声明。构建工具依赖不会自动进入应用。
3. 完成本地检查，执行 `go run ./tools/release`。用 `go version -m ./bin/windows-amd64/TianJiFeng-Go.exe` 复核构建设置，检查两个 EXE 并比对 SHA-256。安装包使用 MyGo 的 NSIS 构建流程，优先使用 PATH 下的 makensis，否则尝试下载校验固定版本。
4. 对外发布时使用对应 Git 标签的源码、当前版本的安装版和免安装版 EXE 及 `SHA256SUMS`。不要上传 `bin`、缓存、本机设置或原厂文件。

更多细节见[项目架构](docs/architecture.md)。

## 应用更新

默认构建不绑定任何账号。仅提供版本检查时，使用 `go run ./tools/release -repo OWNER/REPO`，将占位符替换为公开 GitHub 仓库。推荐使用 `v0.6.0` 形式的稳定版标签，测试版使用 `v0.7.0-beta.1` 形式并在 GitHub 标记为预发布。免安装版始终由用户手动下载并替换。

要为安装版启用应用内更新，首次发布前在安全位置生成一次 MyGo 密钥对，后续沿用相同密钥。本仓库的正式公钥见 `tools/release/mygo-update.pub`，派生项目请使用自己的密钥对。将私钥离线备份，禁止提交或上传至发行附件。下面以仓库外的专用密钥目录为例。

```powershell
$keys = Join-Path $env:APPDATA 'TianJiFeng-ReleaseKeys'
go tool mygo keygen -o $keys
```

每次发布前更新版本号和变更记录，在本机或受保护的发布作业中运行以下命令。CI 可通过受保护的密钥变量注入私钥。

```powershell
$env:MYGO_UPDATER_PRIVATE_KEY = Get-Content -Raw -LiteralPath (Join-Path $keys 'mygo-update.key')
try {
    go run ./tools/release -repo OWNER/REPO -public-key (Join-Path $keys 'mygo-update.pub')
} finally {
    Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY
}
```

将本次 `SHA256SUMS` 列出的文件和清单本身放在同一个正式 Release。除两个 EXE，签名构建还会列出 `update-windows-amd64.json` 和 `tianjifeng-go-<版本>-windows-amd64.tar.gz`，两者须保留原名。更新包签名只用于 MyGo 应用内更新，Windows Authenticode 签名需另行配置。发布工具不上传文件。

可用 `$env:TJF_SIGNED_TEST='1'` 和 `go test -count=1 -run TestSignedBuild -v ./tools/release` 在临时目录用一次性测试密钥验证签名构建，不需要发布凭据。

签名打包后，将 `TJF_VERIFY_RELEASE` 设为实际的 `OWNER/REPO`，运行 `go test -count=1 -run TestReleaseFiles ./tools/release` 校验清单、归档摘要和版本签名。发布为最新稳定版后，额外设置 `TJF_LIVE_RELEASE=1` 可通过应用使用的下载路径比对线上版本。此测试不会安装更新。
