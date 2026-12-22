package app

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/updates"
)

func (d *dashboard) updatePane() {
	u := d.updates
	configured := updates.Configured(updates.Repository)
	current := func() { u.showDetails(true) }
	u.releaseDialog(configured)
	setting(inIcon, tr("当前版本")+"  v"+prefs.Version, func() string { return u.message.Get().text() }, func() {
		if !configured {
			button(tr("查看本版本更新")).OnClick(current)
			return
		}
		ui.Show(func() bool { return u.release.Get().Version != "" }, func() {
			primary(tr("查看更新内容")).Disabled(u.busy.Get).OnClick(func() { u.showDetails(false) })
		})
		actionButton(tr("检查更新"), refreshIcon).Disabled(u.busy.Get).OnClick(func() {
			if u.check != nil {
				u.check()
			}
		})
	})
	if !configured {
		return
	}

	setting(clockIcon, tr("自动检查更新"), func() string {
		info := tr("关闭后仅手动检查。")
		if u.auto.Get() {
			info = tr("启动 1 分钟后检查，之后每 24 小时检查一次，失败后 6 小时重试。")
		}
		if u.inApp {
			return info + tr("发现新版后在后台下载，确认后才验签、安装并重启。")
		}
		return info + tr("此版本需前往发布页手动下载。")
	}, func() { settingSwitch(tr("自动检查更新"), u.auto) })
	setting(bellIcon, tr("有新版时发送通知"), tr("窗口在后台时通过 Windows 通知，每个新版本提醒一次。关闭后仅在应用内提示。"), func() {
		settingSwitch(tr("有新版时发送通知"), u.notify)
	})
	setting(notesIcon, tr("升级后显示更新内容"), tr("升级后首次启动时打开更新说明。关闭后仅提示更新完成。"), func() {
		button(tr("查看本版本更新")).OnClick(current)
		settingSwitch(tr("升级后显示更新内容"), u.notes)
	})
	setting(layersIcon, tr("更新通道"), tr("测试版可提前体验新功能。切回稳定版后，只有更高版本才会更新。"), func() {
		optionDropdown(tr("更新通道"), u.channel, tr("稳定版"), tr("含测试版")).Style(s.Width(144)).Disabled(u.busy.Get)
	})
	if u.inApp {
		u.downloadSettings()
	}
	setting(starIcon, tr("Star 提醒"), tr("每天在窗口右下角提醒一次，邀请你在 GitHub 上为天极风 Go 点亮 Star。"), func() {
		settingSwitch(tr("Star 提醒"), u.star)
	})
}

func (u *updateUI) downloadSettings() {
	auto := tr("自动（GitHub、加速代理）")
	if updates.ValidPrefix(updates.Mirror) {
		auto = tr("自动（GitHub、官方镜像、加速代理）")
	}
	setting(globeIcon, tr("下载线路"), tr("仅用于更新包，版本检查始终直连 GitHub。第三方代理可见 IP 和文件名，安装前会验证版本和签名。"), func() {
		dropdown(tr("下载线路"), u.route, func() []int { return []int{updates.Automatic, updates.Direct, updates.ProxyOnly} }, func(route int) string {
			switch route {
			case updates.Direct:
				return tr("仅连接 GitHub")
			case updates.ProxyOnly:
				return tr("仅使用加速代理")
			default:
				return auto
			}
		}).Style(s.Width(284)).Disabled(u.busy.Get)
	})
	setting(routeIcon, tr("加速代理"), func() string {
		switch u.route.Get() {
		case updates.Direct:
			return tr("当前仅直连 GitHub，不会使用代理。")
		case updates.ProxyOnly:
			return tr("仅通过所选代理下载更新包，连接失败时不切换线路。")
		default:
			if updates.ValidPrefix(updates.Mirror) {
				return tr("GitHub 和官方镜像下载失败后，依次尝试所选代理和其他内置代理。")
			}
			return tr("GitHub 下载失败后，依次尝试所选代理和其他内置代理。")
		}
	}, u.proxyControl)
}

func (u *updateUI) proxyControl() {
	const custom = "custom"
	open := ui.NewSignal(false)
	saved := func() string {
		if v := u.proxy.Peek(); v != "" {
			return v
		}
		return updates.Proxies[0]
	}
	choice := ui.NewSignal(saved())
	draft := ui.NewSignal("")
	dropdown(tr("加速代理"), choice, func() []string {
		return append(updates.Proxies[:], custom)
	}, func(v string) string {
		if v == custom {
			return tr("自定义…")
		}
		return strings.TrimPrefix(v, "https://")
	}).Tooltip(func() string { return choice.Get() }).Style(s.MinWidth(144), s.MaxWidth(260)).Disabled(func() bool { return u.busy.Get() || u.route.Get() == updates.Direct }).OnChange(func() {
		if choice.Peek() == custom {
			choice.Set(saved())
			draft.Set(saved())
			open.Set(true)
			return
		}
		u.proxy.Set(choice.Peek())
	})
	ui.Dialog(open, func(box ui.Element) {
		box.Style(s.Width(450), s.Padding(22), s.Gap(14), s.Background(surface))
		ui.Text(tr("自定义加速代理")).Style(s.FontSize(17), s.FontWeight(s.Semibold))
		ui.Text(tr("请输入可信的 HTTPS 地址，程序会在其后拼接完整的 GitHub 下载链接。")).Style(label)
		field := ui.TextInput(draft)
		field.Label(tr("代理地址")).Placeholder("https://proxy.example.com").Style(s.Height(36))
		prefix := func() string { return strings.TrimRight(strings.TrimSpace(draft.Get()), "/") }
		invalid := func() bool { return !updates.ValidPrefix(prefix()) }
		save := func() {
			if invalid() || u.busy.Peek() {
				return
			}
			choice.Set(prefix())
			u.proxy.Set(choice.Peek())
			open.Set(false)
		}
		field.OnSubmit(save)
		ui.Show(invalid, func() {
			ui.Text(tr("请填写有效的 HTTPS 地址，不能包含账号、参数或片段。")).Style(hint, s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(row, s.Justify(s.End)).Children(func() {
			button(tr("取消")).OnClick(func() { open.Set(false) })
			primary(tr("保存")).Disabled(func() bool { return invalid() || u.busy.Get() }).OnClick(save)
		})
	})
}

func (u *updateUI) releaseDialog(configured bool) {
	ui.Dialog(u.details, func(box ui.Element) {
		current := u.current.Peek()
		signed := !current && u.signed != nil
		closeDialog := func() { u.details.Set(false) }
		title := tr("发现新版本")
		if current {
			title = tr("本版本更新")
		}
		box.Style(s.Width(510), s.Padding(0), s.Gap(0), s.Radius(15), s.Background(surface), s.TextColor(foreground))
		ui.Row().Style(row, s.Padding(22, 24, 16, 24)).Children(func() {
			icon(notesIcon, 22).Style(s.TextColor(accent))
			ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(19))
			ui.Text(func() string { return "v" + displayVersion(u.shown()) }).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(accent), s.Background(selected), s.Radius(6), s.Padding(4, 8))
			ui.Spacer()
			iconButton(tr("关闭"), closeIcon, closeDialog)
		})
		if current {
			ui.Column().Style(s.Padding(4, 24, 24, 24), s.Gap(13)).Children(func() {
				for _, line := range []string{
					tr("可选以管理员身份启动，确认 UAC 后由主程序直接读取 PawnIO。"),
					tr("普通表盘按需加载 NVML，收起窗口后释放预览图并暂停不必要的采样。"),
					tr("在「表盘」切换媒体和方案，在「系统」管理更新线路和 Star 提醒。"),
				} {
					ui.Row().Style(row, s.Align(s.Start)).Children(func() {
						ui.Box().Style(s.Width(5), s.Height(5), s.MarginTop(8), s.Radius(3), s.Background(accent))
						ui.Text(line).Style(s.Width(0), s.Grow(1), s.FontSize(14))
					})
				}
			})
		} else {
			ui.ScrollView().Style(s.MaxHeight(240), s.Padding(0, 24, 20, 24)).Children(func() {
				ui.Text(func() string {
					notes := []rune(strings.TrimSpace(u.release.Get().Notes))
					if len(notes) == 0 {
						return tr("发布者未提供更新说明。")
					}
					if len(notes) > 5000 {
						return string(notes[:5000]) + "…"
					}
					return string(notes)
				})
			})
			if signed {
				ui.Text(tr("安装时会短暂停止推屏，完成后应用将自动重启。")).Style(hint, s.Padding(0, 24, 16, 24))
			}
		}
		rule()
		ui.Row().Style(row, s.Padding(16, 24)).Children(func() {
			openPage := func() {
				r := u.shown()
				page := r.Page
				if page == "" {
					page = updates.Page(updates.Repository, "v"+displayVersion(r))
				}
				if page != "" && mygo.Shell.OpenExternal(page) != nil {
					ui.Current().Toast(tr("无法打开 GitHub"))
				}
			}
			if configured && (current || signed) {
				actionButton(tr("前往发布页"), launchIcon).OnClick(openPage)
			}
			ui.Spacer()
			if current {
				primary(tr("知道了")).Style(s.MinWidth(94)).OnClick(closeDialog)
				return
			}
			button(tr("稍后")).Style(s.MinWidth(78)).OnClick(closeDialog)
			if signed {
				primary(tr("验证并重启更新")).Disabled(u.busy.Get).OnClick(func() {
					if u.install != nil {
						u.install()
					}
				})
			} else {
				primary(tr("前往发布页")).OnClick(openPage)
			}
		})
	})
}
