package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/third_party"
)

func (d *dashboard) editor() {
	ui.Row().Style(row, s.Height(64), s.Padding(0, 14), s.Gap(4)).Children(func() {
		ui.Text(func() string {
			return []string{tr("表盘设计"), tr("媒体播放"), tr("我的方案"), tr("传感器"), tr("系统设置")}[d.tab.Get()]
		}).Style(s.FontSize(19), s.FontWeight(s.Bold))
		ui.Spacer()
		ui.Show(func() bool { return d.tab.Get() <= 1 }, func() { iconButton(tr("保存到我的方案"), layersIcon, func() { d.tab.Set(2) }) })
		ui.Show(func() bool { return d.tab.Get() == 0 }, func() {
			iconButton(tr("导入主题"), inIcon, d.importTheme)
			iconButton(tr("导出主题"), outIcon, d.exportTheme)
		})
	})
	ui.TabPanels(d.tab, d.dialPane, d.mediaPane, d.libraryPane, d.sensorPane, d.systemPane).Style(s.Height(0), s.Grow(1))
}

func pane(fn func()) {
	height := ui.Current().Size()
	ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Gap(func() float32 { return min(18, max(8, (height.Get().Height-480)/10)) }), s.Padding(6, 14, 18, 14)).Children(fn)
}

func section(name string) { ui.Text(name).Style(strong) }

func field(name string, body func()) {
	ui.Row().Style(row, s.Height(32)).Children(func() {
		ui.Text(name).Style(label, s.Width(68))
		body()
	})
}

func choice(name string, v *ui.Signal[int], items ...string) {
	field(name, func() { ui.Segmented(v, items...).FillEqually().Label(name).Style(s.Grow(1), s.Width(0), s.Height(32)) })
}

func toggle(name string, v *ui.Signal[bool]) {
	ui.Row().Style(row, s.Height(30)).Children(func() {
		ui.Text(name).Style(s.Grow(1))
		ui.Switch(v, "").Label(name)
	})
}

func tile(picked func() bool) s.Attr {
	return s.Of(s.Grow(1), s.Width(0), s.Direction(s.Vertical), s.Radius(10), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.FontSize(13), s.Dynamic(func() s.Attr {
		if picked() {
			return s.Of(s.Background(selected), s.TextColor(accent), s.BorderColor(accent), s.FontWeight(s.Semibold))
		}
		return s.Of(s.TextColor(quiet), s.BorderColor(border), hover)
	}))
}

func (d *dashboard) dialPane() {
	pane(func() {
		ui.Row().Style(row).Children(func() {
			section(tr("内置表盘"))
			ui.Spacer()
			ui.Text(func() string {
				if d.theme.Get() == prefs.Custom {
					return tr("媒体播放中 · 选择表盘可切换")
				}
				return tr("选择后立即预览")
			}).Style(hint)
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			for i, id := range []int{prefs.Dual, prefs.Clock, prefs.Overview, prefs.Stripes} {
				ui.ButtonBase().Label(tr(titles[id])).OnClick(func() { d.theme.Set(id) }).Style(tile(func() bool { return d.theme.Get() == id }), s.Height(76), s.Gap(8)).Children(func() {
					icon([]*ui.SVG{gaugeIcon, clockIcon, gridIcon, barsIcon}[i], 24)
					ui.Text(tr(titles[id]))
				})
			}
		})
		ui.Show(func() bool { return d.theme.Get() == prefs.Custom }, func() {
			ui.Button(tr("编辑媒体与叠加信息")).OnClick(func() { d.tab.Set(1) })
		}, func() {
			section(tr("表盘配色"))
			ui.Row().Style(s.Gap(8)).Children(func() {
				for i, name := range []string{tr("薄荷"), tr("冰橙"), tr("日落"), tr("黑白")} {
					colors := [][2]string{{"#54DFC1", "#AF99FF"}, {"#52BFFF", "#FFAF5B"}, {"#FF86A0", "#FFD36C"}, {"#F1F5F8", "#344354"}}[i]
					ui.ButtonBase().Label(name).Style(tile(func() bool { return d.palette.Get() == i }), s.Height(64), s.Gap(6)).OnClick(func() { d.palette.Set(i) }).Children(func() {
						ui.Row().Style(s.Gap(3)).Children(func() {
							for _, hex := range colors {
								ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(s.Hex(hex)), s.BorderWidth(1), s.BorderColor(s.Hex("#12233218")))
							}
						})
						ui.Text(name)
					})
				}
			})
			toggle(tr("隐藏时钟秒数"), d.hideSeconds)
		})
		rule()
		section(tr("屏幕输出"))
		choice(tr("输出方向"), d.rotation, "0°", "90°", "180°", "270°")
		field(tr("画面亮度"), func() {
			ui.Slider(d.brightness, 10, 100).Label(tr("画面亮度")).Style(s.Grow(1))
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", d.brightness.Get()) }).Style(s.Width(43))
		})
		ui.Text(tr("预览保持正向，旋转仅应用到设备。")).Style(hint)
	})
}

func (d *dashboard) decoderHelp() {
	ui.Show(func() bool { return !d.hasDecoder.Get() }, func() {
		ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(soft), s.Gap(8)).Children(func() {
			ui.Text(tr("图片和普通 GIF 可直接播放。视频和超大文件需要 FFmpeg。")).Style(label)
			ui.Row().Style(row).Children(func() {
				ui.Button(tr("获取 FFmpeg")).OnClick(func() {
					if mygo.Shell.OpenExternal("https://ffmpeg.org/download.html#build-windows") != nil {
						d.notice.Set(tr("无法打开 FFmpeg 下载页"))
					}
				})
				ui.Button(tr("重新检测解码器")).OnClick(func() {
					ok := media.DecoderPath() != ""
					d.hasDecoder.Set(ok)
					if !ok {
						d.notice.Set(tr("未检测到 ffmpeg.exe"))
						return
					}
					if d.theme.Get() == prefs.Custom {
						d.do(replay)
					}
				})
			})
			ui.Text(tr("可将 ffmpeg.exe 放入用户配置目录的 tools 文件夹。")).Style(hint)
			ui.Button(tr("打开工具目录")).OnClick(func() {
				if dir, err := media.EnsureTools(); err != nil || mygo.Shell.OpenPath(dir) != nil {
					d.notice.Set(tr("无法打开目录"))
				}
			})
		})
	})
}

func (d *dashboard) mediaPane() {
	pane(func() {
		ui.Show(func() bool { return d.theme.Get() == prefs.Custom }, func() {
			ui.Row().Style(row).Children(func() {
				icon(photoIcon, 21).Style(s.TextColor(accent))
				ui.Text(func() string {
					if d.media.Get() == "" {
						return tr("选择一个本地文件")
					}
					return filepath.Base(d.media.Get())
				}).Tooltip(d.media.Get).Style(strong, s.SingleLine(true), s.Grow(1), s.Width(0))
				ui.Button(tr("选择文件")).OnClick(d.pickMedia)
				ui.Button(tr("重播")).Disabled(func() bool { return d.media.Get() == "" || d.busy.Get() }).OnClick(func() { d.do(replay) })
			})
			ui.Segmented(d.fit, tr("居中裁切"), tr("完整显示"), tr("拉伸")).FillEqually().Label(tr("画面适配")).Style(s.Height(34))
			ui.Show(func() bool { return media.IsMovie(d.media.Get()) }, func() {
				choice(tr("帧率 FPS"), d.rate, "5", "10", "15", "24")
				toggle(tr("仅播一次"), d.once)
			})
			rule()
			section(tr("信息叠加"))
			choice(tr("叠加内容"), d.overlay, tr("无"), tr("温度"), tr("时钟"), tr("负载"))
			ui.Show(func() bool { return d.overlay.Get() != 0 }, func() {
				choice(tr("叠加位置"), d.placement, tr("底部"), tr("顶部"))
				choice(tr("配色"), d.palette, tr("薄荷"), tr("冰橙"), tr("日落"), tr("黑白"))
				ui.Show(func() bool { return d.overlay.Get() == 2 }, func() { toggle(tr("隐藏时钟秒数"), d.hideSeconds) })
			})
		}, func() {
			ui.Column().Style(s.Gap(14), s.Radius(12), s.Background(soft), s.Padding(22, 14), s.Align(s.Center)).Children(func() {
				icon(photoIcon, 36).Style(s.TextColor(accent))
				ui.Text(func() string { return tr("正在使用「") + tr(titles[d.theme.Get()]) + tr("」") }).Style(strong)
				ui.Text(tr("选择文件后，可设置画面适配和信息叠加。")).Style(label)
				ui.PrimaryButton(tr("选择图片或视频")).OnClick(d.pickMedia)
				ui.Show(func() bool { return d.media.Get() != "" }, func() { ui.Button(tr("恢复上次媒体")).OnClick(func() { d.theme.Set(prefs.Custom) }) })
			})
		})
		d.decoderHelp()
	})
}

func (d *dashboard) systemPane() {
	pane(func() {
		section(tr("语言与外观"))
		choice(tr("语言"), d.language, tr("自动"), tr("中文"), "English")
		choice(tr("外观"), d.appearance, tr("跟随系统"), tr("浅色"), tr("深色"))
		rule()
		d.updatePane()
		rule()
		section(tr("启动行为"))
		toggle(tr("登录 Windows 时启动"), d.login)
		ui.Text(tr("登录启动时收起到托盘。每次启动后自动连接兼容屏幕，可在预览下方停止。")).Style(hint)
		rule()
		section(tr("屏幕传输"))
		choice(tr("JPEG 编码"), d.quality, tr("均衡"), tr("节省带宽"), tr("高清"))
		ui.Text(tr("单帧最大 80 KiB。超出时自动降低编码质量。")).Style(hint)
		rule()
		section(tr("运行日志"))
		ui.Row().Style(row).Children(func() {
			ui.Button(tr("打开日志目录")).OnClick(func() {
				if mygo.Shell.OpenPath(logDirectory()) != nil {
					d.notice.Set(tr("未能打开日志目录"))
				}
			})
			ui.Text(tr("保留 3 天，每天上限 256 KiB")).Style(hint)
		})
		rule()
		open := ui.NewSignal(false)
		ui.Button(tr("开源许可与第三方声明")).OnClick(func() { open.Set(true) })
		ui.Dialog(open, func(panel ui.Element) {
			panel.Style(s.Width(600), s.Height(425), s.Gap(12))
			section(tr("开源许可与第三方声明"))
			ui.ScrollView().Style(s.Grow(1), s.Height(0)).Children(func() { ui.Text(notices.Text).Style(s.FontSize(13)) })
			ui.Button(tr("关闭")).OnClick(func() { open.Set(false) })
		})
	})
}
