package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"tianjifeng/third_party"
)

func settingsGroup(name string, content func()) ui.Element {
	return ui.Column().Style(s.Gap(5)).Children(func() {
		ui.Text(name).Style(s.FontWeight(s.Semibold), s.FontSize(15), s.Margin(0, 0, 5, 0))
		content()
	})
}

func setting[T ui.StringValue](g *ui.SVG, title string, detail T, actions func()) {
	ui.Row().Style(row, s.Gap(15), s.Padding(12, 16), s.MinHeight(66), s.Radius(9),
		s.Background(tone("#FFFFFFD9", "#25313B")), s.BorderColor(border), s.BorderWidth(1)).Children(func() {
		icon(g, 20).Style(s.TextColor(quiet))
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium))
			ui.Text(detail).Style(hint)
		})
		ui.Row().Style(row, s.NoShrink(true)).Children(actions)
	})
}

func settingSwitch(name string, v *ui.Signal[bool]) {
	ui.Row().Style(row, s.Gap(8)).Children(func() {
		ui.Text(func() string {
			if v.Get() {
				return tr("开")
			}
			return tr("关")
		}).Style(label)
		ui.Switch(v, "").Label(name).Style(s.Cursor(s.CursorPointer))
	})
}

func (d *dashboard) systemPane() {
	// The viewport reaches the window edge even when the rows are centered.
	ui.ScrollView().TrackScroll(d.settingsScroll).Style(s.Width(0), s.Grow(1), s.Padding(20, 26, 32, 22), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(960), s.Gap(22)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(tr("系统设置")).Style(s.FontSize(22), s.FontWeight(s.Bold))

			})
			d.sections[0] = settingsGroup(tr("语言与外观"), func() {
				setting(globeIcon, tr("语言"), tr("自动模式使用 Windows 的首选语言。"), func() {
					segments(tr("语言"), d.language, tr("自动"), tr("中文"), "English").Style(s.Width(252))
				})
				setting(themeIcon, tr("外观"), tr("跟随系统时，界面随 Windows 主题切换。"), func() {
					segments(tr("外观"), d.appearance, tr("跟随系统"), tr("浅色"), tr("深色")).Style(s.Width(252))
				})
			})
			d.sections[1] = settingsGroup(tr("软件更新"), d.updatePane)
			d.sections[2] = settingsGroup(tr("启动与屏幕"), func() {
				setting(powerIcon, tr("登录 Windows 时启动"), tr("登录启动时收起到托盘。每次启动后自动连接兼容屏幕，可在预览下方停止。"), func() {
					settingSwitch(tr("登录 Windows 时启动"), d.login)
				})
				access := tr("当前为普通权限。")
				if windows.GetCurrentProcessToken().IsElevated() {
					access = tr("当前为管理员权限。")
				}
				setting(shieldIcon, tr("以管理员身份启动"), access+tr("下次启动时请求管理员权限。确认后主程序直接读取 PawnIO，无需同名采集助手。"), func() {
					settingSwitch(tr("以管理员身份启动"), d.runAsAdmin)
				})
				setting(displayIcon, tr("JPEG 编码"), tr("单帧最大 80 KiB。超出时自动降低编码质量。"), func() {
					segments(tr("JPEG 编码"), d.quality, tr("均衡"), tr("节省带宽"), tr("高清")).Style(s.Width(252))
				})
				setting(pulseIcon, tr("CPU 内核传感器"), tr("检查 PawnIO 驱动、模块和采集权限。"), func() {
					button(tr("采集权限设置")).OnClick(d.guide.manual)
				})
			})
			d.sections[3] = settingsGroup(bi("实验功能", "Experiments"), d.deviceArtPane)
			d.sections[4] = settingsGroup(tr("日志与许可"), func() {
				setting(folderIcon, tr("运行日志"), tr("保留 3 天，每天上限 256 KiB"), func() {
					button(tr("打开日志目录")).OnClick(func() {
						if mygo.Shell.OpenPath(logDirectory()) != nil {
							ui.Current().Toast(tr("未能打开日志目录"))
						}
					})
				})
				open := ui.NewSignal(false)
				setting(notesIcon, tr("开源许可"), tr("查看本应用和第三方组件的许可条款。"), func() {
					button(tr("开源许可与第三方声明")).OnClick(func() { open.Set(true) })
				})
				ui.Dialog(open, func(panel ui.Element) {
					panel.Style(s.Width(560), s.Height(425), s.Gap(14), s.Background(surface))
					section(tr("开源许可与第三方声明"))
					ui.ScrollView().Style(s.Grow(1), s.Height(0), s.PaddingRight(12)).Children(func() { ui.Text(notices.Text).Style(s.FontSize(13)) })
					primary(tr("关闭")).Style(s.AlignSelf(s.End), s.MinWidth(90)).OnClick(func() { open.Set(false) })
				})
			})
		})
	})
}
