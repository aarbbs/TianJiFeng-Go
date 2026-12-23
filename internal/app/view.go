package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/brand"
	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
)

const (
	builtinsTab = iota
	mediaTab
	layersTab
	profilesTab
	sensorsTab
	systemTab
)

const (
	windowW, windowH       = 1080, 702
	minWindowW, minWindowH = 860, 554
)

func (d *dashboard) view() {
	followWindows(d.appearance, d.ctx != nil)
	toastViewport()
	d.watchUpdates()
	ui.Watch(d.source.Get, func(source, _ string) { d.offerGuide(source) })
	// The worker already has the initial configuration. Only send edits.
	last := ui.Untrack(d.displayRequest)
	ui.Watch(d.displayRequest, func(next, _ displayRequest) {
		if next != last {
			if last.Sensors.Source == prefs.PawnIO && next.Sensors.Source != prefs.PawnIO {
				d.stopKernel()
			}
			last = next
			d.change(next.Settings)
		}
	})
	c := ui.Current()
	var clear func()
	ui.Watch(d.notice.Get, func(v, _ string) {
		if clear != nil {
			clear()
		}
		if v != "" {
			clear = c.After(5*time.Second, func() { d.notice.Set("") })
		}
	})
	ui.Watch(d.language.Get, func(v, _ int) {
		if v == 0 && d.ctx == nil {
			v = 1
		}
		setLanguage(v)
		if p := d.port.Peek(); p == autoPort || p == "Auto" {
			d.port.Set(tr(autoPort))
		}
		d.gpu.Set(gpuLabel(gpuIndex(d.gpu.Peek()), d.info.Peek().Sample))
	})
	ui.For(func() []int { return []int{d.language.Get()} }, func(v int) int { return v }, func(int) {
		d.layout()
	})
}

func (d *dashboard) layout() {
	size := ui.Current().Size()
	d.pawnDialog()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.TextColor(foreground), ui.GradientFill(ui.LinearGradient{
		From: tone("#E6F4F1", "#142728"), To: tone("#EBEDF8", "#191E2D"), Angle: 132,
	})).Children(func() {
		d.header()
		ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch)).Children(func() {
			d.sidebar()
			ui.Show(func() bool { return d.tab.Get() == systemTab }, d.systemPane, func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.Align(s.Stretch), s.Radius(18), s.Background(surface), s.Margin(0, 14, 14, 0), s.Padding(7), s.Shadow(s.BoxShadow{Y: 3, Blur: 14, Color: s.Hex("#182C4110")})).Children(func() {
					d.preview()
					ui.Column().Style(s.Width(func() float32 { return min(480, max(344, size.Get().Width*0.358)) }), s.Padding(0, 4, 0, 8)).Children(d.editor)
				})
			})
		})
	})
}

func (d *dashboard) header() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(row, s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(max(62, b.Height+12)), s.Padding(0, max(16, b.Right+12), 0, 20))
	})).Children(func() {
		ui.Image(ui.NewBitmap(brand.Icon(72))).Style(s.Width(32), s.Height(32))
		ui.Text(tr(appName)).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Show(func() bool { return d.updates.release.Get().Version != "" }, func() {
			button(func() string { return tr("新版本 ") + d.updates.release.Get().Version }).OnClick(func() { d.tab.Set(systemTab); d.updates.showDetails(false) }).Style(s.TextColor(accent))
		}, func() { ui.Text("v" + prefs.Version).Style(hint) })
		ui.Spacer()
		icon(displayIcon, 17).Style(s.TextColor(quiet))
		ui.Text(tr("承影  ·  4 英寸")).Style(label)
		stringDropdown(tr("设备端口"), d.port, func() []string {
			ports := []string{tr(autoPort)}
			if list := d.info.Get().Ports; list != "" {
				ports = append(ports, strings.Split(list, "\n")...)
			}
			return ports
		}).Style(s.Width(126)).Disabled(func() bool { return d.busy.Get() || d.info.Get().Live })
		iconButton(tr("重新检测"), refreshIcon, func() { d.do(rescan) }).Disabled(func() bool { return d.busy.Get() || d.info.Get().Live })
	})
}

func (d *dashboard) sidebar() {
	size := ui.Current().Size()
	ui.Column().Style(s.Width(func() float32 { return min(210, max(158, size.Get().Width*.174)) }), s.Padding(8, 12, 14, 12), s.Gap(4)).Children(func() {
		for _, item := range []struct {
			tab   int
			name  string
			glyph *ui.SVG
		}{{builtinsTab, tr("表盘"), gaugeIcon}, {sensorsTab, tr("传感器"), pulseIcon}, {systemTab, tr("系统"), settingsIcon}} {
			ui.ButtonBase().Label(item.name).OnClick(func() {
				if item.tab == builtinsTab && d.tab.Peek() > profilesTab && d.theme.Peek() == prefs.Custom {
					d.tab.Set(mediaTab)
					return
				}
				if item.tab == builtinsTab && d.tab.Peek() > profilesTab && d.theme.Peek() == prefs.Layers {
					d.tab.Set(layersTab)
					return
				}
				d.tab.Set(item.tab)
			}).Style(row, s.Direction(s.Horizontal), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Pressed(s.Background(selected)), s.Gap(13), s.Height(39), s.Padding(0, 18), s.Radius(10), s.FontSize(15), s.Dynamic(func() s.Attr {
				if d.tab.Get() == item.tab || item.tab == builtinsTab && d.tab.Get() <= profilesTab {
					return s.Of(s.Background(surface), s.TextColor(accent), s.FontWeight(s.Semibold), s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: s.Hex("#1728470D")}))
				}
				return s.Of(s.TextColor(quiet), hover)
			})).Children(func() {
				icon(item.glyph, 19)
				ui.Text(item.name)
			})
		}
		ui.Spacer()
		d.monitor()
		if d.hide != nil {
			rule()
			ui.ButtonBase().Label(tr("收起到托盘")).OnClick(d.hide).Style(row, s.Direction(s.Horizontal), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Pressed(s.Background(selected)), s.Height(38), s.Padding(0, 16), s.Radius(8), s.TextColor(quiet), s.FontSize(13), hover).Children(func() {
				icon(trayIcon, 16)
				ui.Text(tr("收起到托盘"))
			})
		}
	})
}

func (d *dashboard) monitor() {
	ui.Column().Style(s.Padding(10, 10, 18, 10), s.Gap(14)).Children(func() {
		ui.Row().Style(row, s.Wrap(true), s.Justify(s.SpaceBetween), s.GapX(8), s.GapY(3)).Children(func() {
			ui.Text(tr("实时监测")).Style(strong, s.NoShrink(true), s.SingleLine(true))
			source := func() string { return tr(d.info.Get().Sample.Source) }
			ui.Text(source).Tooltip(source).Style(hint, s.MaxWidth(s.Fill))
		})
		for i := range 3 {
			isTemp := func() bool { m := d.info.Get().Sample; return i == 0 && m.CPUTemp >= 0 || i == 1 && m.GPUTemp >= 0 }
			read := func() int {
				m := d.info.Get().Sample
				if isTemp() {
					return []int{m.CPUTemp, m.GPUTemp}[i]
				}
				return []int{m.CPU, m.GPU, m.Memory}[i]
			}
			ui.Column().Style(s.Gap(7)).Children(func() {
				ui.Row().Style(row).Children(func() {
					ui.Text(func() string {
						if isTemp() {
							return []string{tr("CPU 温度"), tr("GPU 温度")}[i]
						}
						return []string{tr("CPU 负载"), tr("GPU 负载"), tr("内存占用")}[i]
					}).Style(label)
					ui.Spacer()
					ui.Text(func() string {
						if isTemp() {
							return render.Value(read(), "°C")
						}
						return render.Value(read(), "%")
					}).Style(strong)
				})
				ui.Row().Style(s.Height(4), s.Radius(2), s.Background(tone("#D3E1E6", "#374251"))).Children(func() {
					color := []s.Color{tone("#1FAE93", "#61DCC0"), tone("#8C77DB", "#B69BFF"), tone("#598DCE", "#80B4F1")}[i]
					ui.Box().Style(s.Dynamic(func() s.Attr { return s.Width(s.Percent(float32(min(100, max(0, read()))))) }), s.Height(4), s.Radius(2), s.Background(color))
				})
			})
		}
	})
}

func (d *dashboard) preview() {
	ui.Column().Style(s.Width(0), s.Grow(1), s.Radius(13), s.Padding(14, 18, 18, 18), ui.GradientFill(ui.LinearGradient{
		From: tone("#F3F9F8", "#182527"), To: tone("#EDEFFA", "#181C2B"), Angle: 152,
	})).Children(func() {
		ui.Row().Style(row, s.Gap(8)).Children(func() {
			ui.Text(tr("屏幕预览")).Style(s.FontWeight(s.Semibold), s.FontSize(16))
			ui.Text("480 × 480").Style(hint)
			ui.Spacer()
			iconButton(tr("保存预览图"), saveIcon, d.exportPreview)
		})
		stage := ui.Box().Style(s.Grow(1), s.Height(0), s.Align(s.Center), s.Justify(s.Center))
		bounds := stage.Size()
		stage.Children(func() {
			ui.Box().Style(s.Padding(7), s.Background(s.Hex("#0B1119")), s.BorderColor(s.Hex("#425360")), s.BorderWidth(1), s.Radius(16), s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.Hex("#0D203C36")})).Children(func() {
				canvas := ui.Image(d.bitmap).Label(tr("正向预览")).Style(s.Dynamic(func() s.Attr {
					b := bounds.Get()
					side := max(1, min(480, b.Width-24, b.Height-48))
					if b.Width == 0 {
						side = 280
					}
					return s.Of(s.Width(side), s.Height(side))
				}), s.Radius(8))
				d.layerGestures(canvas)
			})
		})
		ui.Row().Style(row, s.Gap(6), s.Padding(0, 2, 14, 2), s.FontSize(13), s.TextColor(quiet)).Children(func() {
			ui.Text(d.displayName)
			ui.Spacer()
			ui.Text(func() string {
				return fmt.Sprintf(tr("输出 %d°   ·   亮度 %.0f%%"), d.rotation.Get()*90, d.brightness.Get())
			})
		})
		rule()
		d.footer()
	})
}

func (d *dashboard) displayName() string {
	if d.theme.Get() != prefs.Custom {
		return tr(titles[d.theme.Get()])
	}
	if d.media.Get() == "" {
		return tr("自定义")
	}
	if d.info.Get().Ended {
		return tr("播放已结束")
	}
	if strings.HasSuffix(strings.ToLower(d.media.Get()), ".gif") {
		return tr("GIF 动图")
	}
	if media.IsMovie(d.media.Get()) {
		return fmt.Sprintf(tr("视频  ·  %d FPS"), d.config().Media.FPS())
	}
	return tr("图片")
}

func (d *dashboard) message() string {
	st := d.info.Get()
	switch {
	case d.notice.Get() != "":
		return tr(d.notice.Get())
	case st.PanelError != "":
		return tr(st.PanelError)
	case d.mediaError() != "":
		return tr(d.mediaError())
	case d.theme.Get() == prefs.Custom && st.Skipped > 0:
		return fmt.Sprintf(tr("已跳过损坏片段，从 %.1f 秒开始播放"), st.Skipped.Seconds())
	case d.theme.Get() == prefs.Custom && d.media.Get() == "":
		return tr("在「媒体」选择文件")
	case st.missingFont:
		return bi("字体或字形缺失，已用备用字体或问号替代", "Font or glyph missing. Fallback or ? in use.")
	case st.layerError:
		return bi("有素材缺失或无法播放，请在图层中重新选择", "Layer media missing. Choose a replacement in Layers.")
	case st.Waiting:
		return tr("等待设备重新连接")
	case st.Live:
		return tr("修改将实时同步")
	case st.Sample.CPUTemp < 0:
		return tr("CPU 显示负载")
	case st.Port != "":
		return tr("设备已识别")
	default:
		return tr("请检查 USB 连接")
	}
}

func (d *dashboard) footer() {
	ui.Row().Style(row, s.PaddingTop(16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(3)).Children(func() {
			ui.Row().Style(row, s.Gap(7)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(func() s.Color {
					st := d.info.Get()
					if st.Live {
						return accent
					}
					if st.Waiting || st.PanelError != "" {
						return s.Hex("#EB9A44")
					}
					return s.Hex("#869BA6")
				}))
				ui.Text(func() string {
					st := d.info.Get()
					if d.busy.Get() {
						return tr("正在处理…")
					}
					if st.Waiting {
						return tr("等待连接")
					}
					if st.Live {
						return st.Port + tr("  ·  推屏中")
					}
					if st.Port != "" {
						return st.Port + tr("  ·  仅预览")
					}
					return tr("未连接")
				}).Style(strong, s.SingleLine(true))
			})
			ui.Text(d.message).Tooltip(d.message).Style(hint, s.SingleLine(true))
		})
		primary(func() string {
			if d.info.Get().Live {
				return tr("停止推屏")
			}
			if d.info.Get().Waiting {
				return tr("取消连接")
			}
			return tr("开始推屏")
		}).Style(s.Width(124), s.Height(42), s.FontSize(15), s.Radius(10)).Disabled(func() bool {
			st := d.info.Get()
			return d.busy.Get() || d.art.writing.Get() || !st.Waiting && !st.Live && (st.Port == "" || d.theme.Get() == prefs.Custom && d.media.Get() == "")
		}).OnClick(func() { d.do(toggleLive) })
	})
}
