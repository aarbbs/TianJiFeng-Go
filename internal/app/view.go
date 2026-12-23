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
	d.art.watchInputs()
	ui.Watch(d.tab.Get, func(tab, _ int) {
		if tab <= profilesTab {
			d.lastDesign = tab
		}
	})
	ui.Watch(d.theme.Get, func(theme, _ int) {
		// A pending file can become active while another section is open.
		if d.tab.Peek() > profilesTab {
			d.lastDesign = designTab(theme)
		}
	})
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
			c.AddToast(ui.Toast{ID: "feedback", Title: tr(v), Timeout: 4 * time.Second})
			clear = c.After(4*time.Second, func() { d.notice.Set("") })
		} else {
			c.CloseToast("feedback")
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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.TextColor(foreground), s.Background(workspace)).Children(func() {
		d.header()
		rule()
		ui.Show(d.saveFailed.Get, func() {
			ui.Text(tr("无法保存设置，请检查配置目录。")).Style(s.TextColor(s.Palette.Danger), s.Padding(6, 16), s.Background(surface))
		})
		ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch)).Children(func() {
			d.sidebar()
			divider()
			ui.Show(func() bool { return d.tab.Get() == systemTab }, d.systemPane, func() {
				d.preview()
				divider()
				ui.Column().Style(s.Width(func() float32 { return min(490, max(336, size.Get().Width*.37)) }), s.Background(surface)).Children(d.editor)
			})
		})
	})
}

func divider() { ui.Box().Style(s.Width(1), s.Background(border)) }

func (d *dashboard) header() {
	bar, size := ui.Current().TitleBar(), ui.Current().Size()
	wide := func() bool { return size.Get().Width-bar.Get().Right >= 850 }
	ui.Row().DragWindow().Style(row, s.Background(surface), s.Gap(8), s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(max(56, b.Height+8)), s.Padding(0, max(14, b.Right+8), 0, 16))
	})).Children(func() {
		ui.Image(ui.NewBitmap(brand.Icon(72))).Style(s.Width(30), s.Height(30))
		ui.Text(tr(appName)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Show(func() bool { return d.updates.release.Get().Version != "" }, func() {
			button(func() string { return "↑ v" + d.updates.release.Get().Version }).Tooltip(tr("查看更新内容")).OnClick(func() { d.tab.Set(systemTab); d.updates.showDetails(false) }).Style(s.TextColor(accent), s.Padding(0, 6), s.Height(28), s.MaxWidth(100))
		}, func() { ui.Show(wide, func() { ui.Text("v" + prefs.Version).Style(hint) }) })
		ui.Box().Style(s.Width(1), s.Height(24), s.Background(border), s.Margin(0, 8))
		ui.Row().Style(row, s.Gap(4), s.Height(s.Fill)).Children(func() {
			for _, item := range []struct {
				tab  int
				name string
				g    *ui.SVG
			}{{builtinsTab, tr("表盘"), gaugeIcon}, {sensorsTab, tr("传感器"), pulseIcon}, {systemTab, tr("系统"), settingsIcon}} {
				active := func() bool { return d.tab.Get() == item.tab || item.tab == builtinsTab && d.tab.Get() <= profilesTab }
				ui.ButtonBase().Label(item.name).Checked(active).OnClick(func() {
					if item.tab == builtinsTab {
						d.tab.Set(d.lastDesign)
					} else {
						d.tab.Set(item.tab)
					}
				}).Style(row, s.Direction(s.Horizontal), s.Gap(7), s.Padding(0, 12), s.Height(36), s.Radius(8), s.Cursor(s.CursorPointer), s.TextColor(quiet), s.FontSize(14), hover, s.Pressed(s.Background(selected)), s.Checked(s.Background(selected), s.TextColor(accent), s.FontWeight(s.Semibold))).Children(func() {
					ui.Show(wide, func() { icon(item.g, 17) })
					ui.Text(item.name).Style(s.SingleLine(true))
				})
			}
		})
		ui.Spacer()
		ui.Show(wide, func() {
			icon(displayIcon, 17).Style(s.TextColor(quiet))
			ui.Text(tr("承影  ·  4 英寸")).Style(label)
		})
		locked := func() bool { return d.busy.Get() || d.info.Get().Live || d.art.writing.Get() || d.art.confirm.Get() }
		stringDropdown(tr("设备端口"), d.port, func() []string {
			ports := []string{tr(autoPort)}
			if list := d.info.Get().Ports; list != "" {
				ports = append(ports, strings.Split(list, "\n")...)
			}
			return ports
		}).Style(s.Width(112), s.Dynamic(func() s.Attr {
			st := d.info.Get()
			if st.Ports != "" && st.Port == "" {
				return s.Of(s.BorderColor(accent), s.TextColor(accent))
			}
			return s.Attr{}
		})).Disabled(locked)
		iconButton(tr("重新检测"), refreshIcon, func() { d.do(rescan) }).Disabled(locked)
	})
}

func designTitles() []string {
	return []string{tr("内置表盘"), tr("媒体"), bi("图层", "Layers"), tr("我的方案")}
}

func (d *dashboard) sidebar() {
	size := ui.Current().Size()
	small := func() bool { return size.Get().Height < 630 }
	ui.Column().Style(s.Width(func() float32 { return min(214, max(166, size.Get().Width*.177)) }), s.Background(rail), s.Padding(8, 10, 8, 10), s.Gap(4)).Children(func() {
		nav := s.Of(s.Direction(s.Horizontal), row, s.Justify(s.Start), s.Height(func() float32 {
			if small() {
				return 33
			}
			return 40
		}), s.Radius(8), s.Padding(0, 12), s.FontSize(14), s.TextColor(quiet), s.Cursor(s.CursorPointer), hover, s.Pressed(s.Background(selected)), s.Checked(s.Background(selected), s.TextColor(accent), s.FontWeight(s.Semibold)))
		ui.Text(func() string {
			if d.tab.Get() <= profilesTab {
				return tr("表盘设计")
			}
			return bi("快速定位", "Jump to")
		}).Style(hint, s.FontWeight(s.Semibold), s.Padding(10, 12, 6, 12))
		ui.Show(func() bool { return d.tab.Get() <= profilesTab }, func() {
			tabs := ui.TabsBase(d.tab)
			tabs.List.Label(tr("表盘设计")).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4)).Children(func() {
				for i, name := range designTitles() {
					tabs.Tab().Label(name).Style(nav).Children(func() {
						icon([]*ui.SVG{gaugeIcon, photoIcon, layersIcon, bookIcon}[i], 18)
						ui.Text(name)
						if i == profilesTab {
							ui.Spacer()
							ui.Text(func() string { return fmt.Sprint(len(d.profiles.Get())) }).Style(s.FontSize(12))
						}
					})
				}
			})
		}, func() {
			ui.DynamicOn(d.tab.Get, func(tab int) {
				names := []string{bi("采集设置", "Sampling"), tr("处理器"), bi("显卡", "GPU"), bi("内存", "Memory")}
				icons := []*ui.SVG{settingsIcon, pulseIcon, displayIcon, barsIcon}
				state := d.sensorScroll
				if tab == systemTab {
					names = []string{bi("语言与外观", "Appearance"), tr("软件更新"), bi("启动与屏幕", "Startup"), bi("实验功能", "Experiments"), bi("日志与许可", "About")}
					icons = []*ui.SVG{themeIcon, inIcon, powerIcon, displayIcon, notesIcon}
					state = d.settingsScroll
				}
				for i, name := range names {
					ui.ButtonBase().Label(name).OnClick(func() {
						if i == 0 {
							state.ScrollTo(0, 0, ui.Smooth)
							return
						}
						d.sections[i].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, Animation: &ui.Smooth})
					}).Style(nav, s.FontSize(13), s.Gap(8), s.Padding(0, 9)).Children(func() { icon(icons[i], 16); ui.Text(name).Style(s.SingleLine(true)) })
				}
			})
		})
		ui.Show(func() bool { return d.tab.Get() == layersTab && d.theme.Get() == prefs.Layers }, d.layerStack, func() {
			ui.Spacer()
			d.monitor()
		})
		if d.hide != nil {
			rule()
			ui.ButtonBase().Label(tr("收起到托盘")).OnClick(d.hide).Style(nav, s.FontSize(13)).Children(func() {
				icon(trayIcon, 16)
				ui.Text(tr("收起到托盘"))
			})
		}
	})
}

func (d *dashboard) monitor() {
	ui.Column().Style(s.Padding(8, 8, 12, 8), s.Gap(11)).Children(func() {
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
			ui.Column().Style(s.Gap(5)).Children(func() {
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
	ui.Column().Style(s.Width(0), s.Grow(1), s.Align(s.Center), ui.GradientFill(ui.LinearGradient{From: tone("#F0F6FA", "#131F29"), To: tone("#E1E9F2", "#10161E"), Angle: 135})).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(636), s.Height(s.Fill), s.Padding(0, 16, 14, 16)).Children(func() {
			ui.Row().Style(row, s.Height(54), s.Gap(8)).Children(func() {
				ui.Text(tr("屏幕预览")).Style(strong)
				ui.Text("480 × 480").Style(hint)
				ui.Spacer()
				ui.Text(d.displayName).Style(s.FontSize(13), s.TextColor(dim), s.SingleLine(true), s.Shrink(1))
				iconButton(tr("保存预览图"), saveIcon, d.exportPreview)
			})
			stage := ui.Box().Style(s.Grow(1), s.Height(0), s.Align(s.Center), s.Justify(s.Center))
			bounds := stage.Size()
			stage.Children(func() {
				ui.Box().Style(s.Padding(6), s.Background(s.Hex("#0A1018")), s.BorderColor(s.Hex("#3D5160")), s.BorderWidth(1), s.Radius(16), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Color: s.Hex("#0D203C40")})).Children(func() {
					canvas := ui.Image(d.bitmap).Label(tr("正向预览")).Style(s.Dynamic(func() s.Attr {
						b := bounds.Get()
						side := max(1, min(480, b.Width-20, b.Height-28))
						if b.Width == 0 {
							side = 260
						}
						return s.Of(s.Width(side), s.Height(side))
					}), s.Radius(9))
					d.layerGestures(canvas)
				})
			})
			ui.Box().Style(s.Height(12))
			ui.Column().Style(s.Background(surface), s.Radius(12), s.Padding(10, 14, 12, 14), s.Gap(8), s.BorderWidth(1), s.BorderColor(border)).Children(func() {
				d.outputControls()
				rule()
				d.footer()
			})
		})
	})
}

func (d *dashboard) outputControls() {
	ui.Row().Style(row, s.Gap(8)).Children(func() {
		icon(rotateIcon, 16).Style(s.TextColor(quiet))
		ui.Text(tr("输出方向")).Style(label).Tooltip(tr("预览保持正向，旋转仅应用到设备。"))
		segments(tr("输出方向"), d.rotation, "0°", "90°", "180°", "270°").Style(s.Grow(1), s.Width(0), s.Height(31)).Tooltip(tr("预览保持正向，旋转仅应用到设备。"))
	})
	ui.Row().Style(row, s.Gap(8), s.Height(25)).Children(func() {
		icon(sunIcon, 16).Style(s.TextColor(quiet))
		ui.Text(tr("画面亮度")).Style(label)
		ui.StepSlider(d.brightness, 10, 100, 1).Label(tr("画面亮度")).Style(s.Grow(1), s.Width(0))
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", d.brightness.Get()) }).Style(s.Width(40), s.FontSize(13), s.FontWeight(s.Semibold))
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
		return fmt.Sprintf(tr("视频  ·  %d FPS"), (prefs.Media{Rate: d.rate.Get()}).FPS())
	}
	return tr("图片")
}

func (d *dashboard) message() string {
	st := d.info.Get()
	switch {
	case st.PanelError != "":
		if st.PanelError == "已检测到多个端口，请选择一块屏幕" || st.PanelError == "所选端口已断开，请重新选择" {
			return bi("请在右上角选择设备端口", "Select a port at the top right")
		}
		if st.PanelError == "未检测到兼容屏幕" {
			if st.Waiting {
				return bi("检查 USB，每 6 秒自动重试", "Check USB. Retrying every 6s.")
			}
			return tr("请检查 USB 连接")
		}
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
	case st.Port != "":
		return tr("设备已识别")
	default:
		return tr("请检查 USB 连接")
	}
}

func (d *dashboard) footer() {
	ui.Row().Style(row, s.Gap(6), s.Height(40)).Children(func() {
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
						if d.lastAction == rescan {
							return bi("正在检测设备…", "Scanning…")
						}
						return tr("正在处理…")
					}
					if d.art.writing.Get() {
						return bi("正在写入屏幕", "Writing to display")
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
			if d.info.Get().Port == "" {
				return bi("检测设备", "Scan")
			}
			if d.theme.Get() == prefs.Custom && d.media.Get() == "" {
				return tr("选择文件")
			}
			return tr("开始推屏")
		}).Style(s.Width(100), s.Height(38), s.FontSize(14), s.Radius(8)).Disabled(func() bool {
			return d.busy.Get() || d.art.writing.Get()
		}).OnClick(func() {
			st := d.info.Peek()
			if !st.Waiting && !st.Live {
				if st.Port == "" {
					d.do(rescan)
					return
				}
				if d.theme.Peek() == prefs.Custom && d.media.Peek() == "" {
					d.tab.Set(mediaTab)
					d.pickMedia()
					return
				}
			}
			d.do(toggleLive)
		})
	})
}
