package app

import (
	"context"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

type pawnGuide struct {
	open, skipped, declined, busy *ui.Signal[bool]
	support                       *ui.Signal[sensors.KernelSupport]
	message                       *ui.Signal[string]
	elevated, shown               bool
	inspect                       func() sensors.KernelSupport
	elevate                       func() error
	quit                          func()
}

func newPawnGuide(skipped bool) *pawnGuide {
	return &pawnGuide{
		open: ui.NewSignal(false), skipped: ui.NewSignal(skipped),
		declined: ui.NewSignal(false), busy: ui.NewSignal(false),
		support: ui.NewSignal(sensors.KernelSupport{}), message: ui.NewSignal(""),
		elevated: windows.GetCurrentProcessToken().IsElevated(), inspect: sensors.InspectKernel,
	}
}

// Only evaluate on launch and source changes. Sampling, closing a dialog and
// cancelling UAC must never schedule another prompt.
func (d *dashboard) offerGuide(source string) {
	g := d.guide
	if previewCheck || source != sources[prefs.PawnIO] || g.skipped.Peek() || g.shown || d.info.Peek().Sample.KernelActive {
		return
	}
	if !g.declined.Peek() && !g.elevated && d.rememberPawn.Peek() {
		return
	}
	v := g.inspect()
	if !g.declined.Peek() && (!v.Supported || g.elevated && v.Driver && v.Module) {
		return
	}
	g.support.Set(v)
	g.show()
}

func (g *pawnGuide) show() {
	g.shown = true
	g.message.Set("")
	g.open.Set(true)
}

func (g *pawnGuide) manual() {
	g.support.Set(g.inspect())
	g.show()
}

func (d *dashboard) saveGuide(cfg prefs.Settings) bool {
	if d.saveNow == nil || d.saveNow(cfg) != nil {
		d.guide.message.Set("无法保存设置，请检查配置目录。")
		return false
	}
	return true
}

func (d *dashboard) skipGuide() {
	cfg := d.config()
	cfg.SkipPawnGuide = true
	if d.saveGuide(cfg) {
		d.guide.skipped.Set(true)
		d.guide.open.Set(false)
	}
}

func (d *dashboard) restartAdmin(authorize bool) {
	g := d.guide
	cfg := d.config()
	cfg.RunAsAdmin = true
	if g.elevate == nil || g.quit == nil || !d.saveGuide(cfg) {
		return
	}
	if g.elevate() != nil {
		g.declined.Set(true)
		g.message.Set("未获得管理员权限，本次以普通权限运行。")
		return
	}
	// The elevated child waits for this process to release MyGo's lock.
	// Save consent only after UAC succeeds, before handing off to the child.
	if authorize && !cfg.RememberPawn {
		cfg.RememberPawn = true
		if !d.saveGuide(cfg) {
			return
		}
	}
	d.runAsAdmin.Set(true)
	d.rememberPawn.Set(cfg.RememberPawn)
	g.quit()
}

func (d *dashboard) pawnDialog() {
	g := d.guide
	ui.Dialog(g.open, func(panel ui.Element) {
		panel.Style(s.Width(480), s.Padding(22), s.Gap(14), s.Background(surface), s.TextColor(foreground))
		ui.Row().Style(row).Children(func() {
			icon(shieldIcon, 20).Style(s.TextColor(accent))
			ui.Text(tr("采集权限设置")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Spacer()
			if g.elevated {
				ui.Text(tr("当前为管理员权限。")).Style(hint)
			} else {
				ui.Text(tr("当前为普通权限。")).Style(hint)
			}
		})
		ui.Text(tr("PawnIO 需要管理员权限来读取 CPU 温度和功耗。跳过后仍可推屏，缺失的温度会显示为负载或 --。")).Style(label)
		ui.Column().Style(s.Gap(10), s.Background(soft), s.Radius(10), s.Padding(14)).Children(func() {
			ui.Show(func() bool { return d.source.Get() != sources[prefs.PawnIO] }, func() {
				section(tr("选择数据源"))
				ui.Text(tr("当前来源无需授权。切换到 PawnIO + Windows 后可继续设置。")).Style(label)
				primary(tr("切换到 PawnIO + Windows")).OnClick(func() { d.source.Set(sources[prefs.PawnIO]) })
			}, func() {
				ui.Show(g.declined.Get, func() {
					section(tr("管理员启动未完成"))
					ui.Text(tr("可重启并确认 UAC，或继续以普通权限设置采集助手。")).Style(label)
					ui.Row().Style(row).Children(func() {
						primary(tr("重启并确认 UAC")).OnClick(func() { d.restartAdmin(false) })
						button(tr("改为普通权限启动")).OnClick(func() {
							g.message.Set("")
							d.runAsAdmin.Set(false)
							g.declined.Set(false)
						})
					})
				}, d.kernelSteps)
			})
			ui.Show(func() bool { return g.message.Get() != "" }, func() {
				ui.Text(func() string { return tr(g.message.Get()) }).Style(label, s.TextColor(s.Palette.Danger))
			})
		})
		ui.Row().Style(row).Children(func() {
			button(tr("跳过且不再提示")).Disabled(g.busy.Get).OnClick(d.skipGuide)
			ui.Spacer()
			button(bi("稍后设置", "Not now")).OnClick(func() { g.open.Set(false) })
			button(tr("去传感器页")).OnClick(func() { g.open.Set(false); d.tab.Set(sensorsTab) })
		})
	})
}

type kernelStep int

const (
	unsupportedCPU kernelStep = iota
	installDriver
	installModule
	authorizeSensors
	sensorsActive
)

func (d *dashboard) kernelStep() kernelStep {
	v := d.guide.support.Get()
	switch {
	case !v.Supported:
		return unsupportedCPU
	case !v.Driver:
		return installDriver
	case !v.Module:
		return installModule
	case d.info.Get().Sample.KernelActive:
		return sensorsActive
	default:
		return authorizeSensors
	}
}

func (d *dashboard) kernelSteps() {
	g := d.guide
	ui.DynamicOn(d.kernelStep, func(step kernelStep) {
		switch step {
		case unsupportedCPU:
			section(tr("此处理器暂不支持"))
			ui.Text(tr("当前支持单路 AMD Family 19h、1Ah 和 Intel Family 6 处理器。")).Style(label)
		case installDriver:
			section(tr("安装并检测驱动"))
			ui.Text(tr("需要官方 PawnIO 2.2 或更高版本。安装完成后请重新检测。")).Style(label)
			ui.Row().Style(row).Children(func() {
				primary(tr("PawnIO 官网")).OnClick(func() {
					if mygo.Shell.OpenExternal("https://pawnio.eu/") != nil {
						g.message.Set("无法打开 PawnIO 官网。")
					}
				})
				button(tr("重新检测")).OnClick(func() {
					g.support.Set(g.inspect())
					g.message.Set("")
					if !g.support.Peek().Driver {
						g.message.Set("尚未检测到兼容驱动。")
					}
				})
			})
		case installModule:
			section(tr("准备 CPU 模块"))
			ui.Text(tr("从 GitHub 下载 PawnIO 官方签名模块 0.2.12，仅保存与此 CPU 匹配的模块。")).Style(label)
			ui.Row().Style(row).Children(func() {
				primary(tr("下载并校验模块")).Disabled(g.busy.Get).OnClick(func() { d.prepareKernel(installModule) })
				button(tr("导入 ZIP")).Disabled(g.busy.Get).OnClick(g.importModule)
			})
		case sensorsActive:
			section(tr("采集已启用"))
			primary(tr("完成")).OnClick(func() { g.open.Set(false) })
		case authorizeSensors:
			section(tr("授权读取 CPU 数据"))
			ui.Text(tr("授权后下次启动自动请求 UAC。已具备管理员权限时直接采集。")).Style(label)
			if !g.elevated {
				toggle(tr("以管理员身份启动"), d.runAsAdmin)
			}
			ui.Show(func() bool { return !g.elevated && d.runAsAdmin.Get() }, func() {
				ui.Text(tr("下次启动时请求管理员权限。确认后主程序直接读取 PawnIO，无需同名采集助手。")).Style(hint)
				primary(tr("授权并重启")).Disabled(g.busy.Get).OnClick(func() { d.restartAdmin(true) })
			}, func() {
				primary(tr("授权并记住")).Disabled(g.busy.Get).OnClick(func() { d.prepareKernel(authorizeSensors) })
			})
		}
	})
	ui.Show(g.busy.Get, func() { ui.Text(tr("正在准备…")).Style(hint) })
}

func (g *pawnGuide) importModule() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: tr("选择官方 release_0_2_12.zip"), Filters: []mygo.FileFilter{{Name: tr("PawnIO 模块包"), Extensions: []string{"zip"}}}})
	if err != nil || len(paths) == 0 {
		return
	}
	if err = sensors.ImportModule(paths[0]); err != nil {
		g.message.Set("校验失败，请选择官方 release_0_2_12.zip")
		return
	}
	g.message.Set("")
	g.support.Set(g.inspect())
}

func (d *dashboard) prepareKernel(step kernelStep) {
	g := d.guide
	if d.ctx == nil || d.kernel == nil || g.busy.Peek() {
		return
	}
	c := ui.Current()
	d.stopKernel()
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelKernel = cancel
	g.busy.Set(true)
	g.message.Set("")
	go func() {
		var err error
		if step == installModule {
			err = sensors.DownloadModule(ctx)
		} else {
			err = d.kernel.Start(ctx)
		}
		if ctx.Err() != nil {
			return
		}
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			g.busy.Set(false)
			g.support.Set(g.inspect())
			if err != nil {
				g.message.Set(err.Error())
				d.notice.Set(err.Error())
			} else if step == authorizeSensors {
				d.rememberPawn.Set(true)
				g.open.Set(false)
			}
		})
	}()
}
