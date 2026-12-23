package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
)

func (d *dashboard) editor() {
	ui.Row().Style(row, s.Height(58), s.Padding(0, 14), s.Gap(6)).Children(func() {
		ui.Text(func() string {
			if d.tab.Get() == sensorsTab {
				return tr("传感器")
			}
			return tr("表盘设计")
		}).Style(s.FontSize(19), s.FontWeight(s.Bold))
		ui.Spacer()
		ui.Show(func() bool { return d.tab.Get() <= profilesTab }, func() {
			iconButton(tr("导入主题"), inIcon, d.importTheme)
			iconButton(tr("导出主题"), outIcon, d.exportTheme)
		})
	})
	ui.Show(func() bool { return d.tab.Get() <= profilesTab }, func() {
		tabs := ui.TabsBase(d.tab)
		tabs.List.Label(tr("表盘设计")).Style(s.Height(40), s.Margin(0, 14, 10, 14), s.Padding(3), s.Radius(10), s.Gap(3), s.Background(soft), s.Align(s.Stretch)).Children(func() {
			for i, name := range []string{tr("内置表盘"), tr("媒体"), bi("图层", "Layers"), tr("我的方案")} {
				tabs.Tab().Label(name).Style(row, s.Gap(5), s.Grow(1), s.Width(0), s.Justify(s.Center), s.Radius(7), s.Cursor(s.CursorPointer),
					s.FontSize(13), s.TextColor(quiet), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)),
					s.Checked(s.Background(s.Palette.Surface), s.TextColor(accent), s.FontWeight(s.Semibold), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.Hex("#163B4524")}))).Children(func() {
					if !useEnglish.Load() {
						icon([]*ui.SVG{gaugeIcon, photoIcon, layersIcon, saveIcon}[i], 14)
					}
					ui.Text(name).Style(s.SingleLine(true))
				})
			}
		})
	})
	ui.TabPanels(d.tab, d.dialPane, d.mediaPane, d.layerPane, d.libraryPane, d.sensorPane).Style(s.Height(0), s.Grow(1))
}

func pane(fn func()) {
	height := ui.Current().Size()
	ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Gap(func() float32 { return min(18, max(8, (height.Get().Height-455)/16)) }), s.Padding(6, 14, 18, 14)).Children(fn)
}

func section(name string) { ui.Text(name).Style(strong) }

func field(name string, body func()) {
	ui.Row().Style(row, s.Height(34)).Children(func() {
		ui.Text(name).Style(label, s.Width(68))
		body()
	})
}

func choice(name string, v *ui.Signal[int], items ...string) {
	field(name, func() { segments(name, v, items...).Style(s.Grow(1), s.Width(0)) })
}

func toggle(name string, v *ui.Signal[bool]) {
	ui.Row().Style(row, s.Height(30)).Children(func() {
		ui.Text(name).Style(s.Grow(1))
		ui.Switch(v, "").Label(name).Style(s.Cursor(s.CursorPointer))
	})
}

func tile(picked func() bool) s.Attr {
	return s.Of(s.Grow(1), s.Width(0), s.Direction(s.Vertical), s.Cursor(s.CursorPointer), s.Radius(10), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.FontSize(13), s.Dynamic(func() s.Attr {
		if picked() {
			return s.Of(s.Background(selected), s.TextColor(accent), s.BorderColor(accent), s.FontWeight(s.Semibold))
		}
		return s.Of(s.Background(surface), s.TextColor(quiet), s.BorderColor(border), s.Hover(s.BorderColor(accent), s.TextColor(accent), s.Background(soft)), s.Pressed(s.Background(selected)))
	}))
}

func (d *dashboard) dialPane() {
	pane(func() {
		ui.Row().Style(row).Children(func() {
			section(tr("表盘样式"))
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
				ui.ButtonBase().Label(tr(titles[id])).OnClick(func() {
					d.candidate.Set(nil)
					d.theme.Set(id)
				}).Style(tile(func() bool { return d.theme.Get() == id }), s.Height(76), s.Gap(8)).Children(func() {
					icon([]*ui.SVG{gaugeIcon, clockIcon, gridIcon, barsIcon}[i], 24)
					ui.Text(tr(titles[id]))
				})
			}
		})
		ui.Show(func() bool { return d.theme.Get() == prefs.Custom }, func() {
			button(tr("编辑媒体与叠加信息")).OnClick(func() { d.tab.Set(mediaTab) })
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
			ui.Show(func() bool { return d.theme.Get() != prefs.Layers && d.theme.Get() != prefs.Custom }, func() {
				replace := ui.NewSignal(false)
				title := bi("转为可编辑图层", "Convert to layers")
				ui.AlertDialog(replace, title, bi("将替换上次编辑的画布，已保存的方案不变。", "Replace the previous canvas? Saved profiles will be kept."),
					ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: bi("替换画布", "Replace canvas"), OnClick: d.templateLayers})
				button(title).OnClick(func() {
					if c := d.layers.canvas.Peek(); c != nil && len(c.Items) > 0 {
						replace.Set(true)
						return
					}
					d.templateLayers()
				})
			})
		})
		d.outputControls()
	})
}

func (d *dashboard) outputControls() {
	rule()
	section(tr("屏幕输出"))
	choice(tr("输出方向"), d.rotation, "0°", "90°", "180°", "270°")
	field(tr("画面亮度"), func() {
		ui.Slider(d.brightness, 10, 100).Label(tr("画面亮度")).Style(s.Grow(1))
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", d.brightness.Get()) }).Style(s.Width(43))
	})
	ui.Text(tr("预览保持正向，旋转仅应用到设备。")).Style(hint)
}

func (d *dashboard) decoderHelp() {
	ui.Show(func() bool { return !d.hasDecoder.Get() || d.mediaError() != "" }, func() {
		ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(soft), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return d.mediaError() != "" }, func() {
				reason := func() string { return tr(d.mediaError()) }
				ui.Text(reason).Tooltip(reason).Style(label, s.MaxHeight(76))
			})
			ui.Row().Style(row).Children(func() {
				ui.Show(func() bool { return d.mediaError() != "" }, func() {
					button(tr("重试播放")).Disabled(d.busy.Get).OnClick(d.retryMedia)
				})
				button(tr("重新检测解码器")).Disabled(d.busy.Get).OnClick(func() {
					ok := media.DecoderPath() != ""
					d.hasDecoder.Set(ok)
					if !ok {
						d.notice.Set(tr("未检测到 ffmpeg.exe"))
						return
					}
					d.retryMedia()
				})
			})
			ui.Show(func() bool { return !d.hasDecoder.Get() || strings.Contains(d.mediaError(), "FFmpeg") }, func() {
				ui.Text(tr("图片和普通 GIF 可直接播放。视频和超大文件需要 FFmpeg。")).Style(label)
				ui.Text(tr("可将 ffmpeg.exe 放入用户配置目录的 tools 文件夹。")).Style(hint)
				ui.Row().Style(row).Children(func() {
					button(tr("获取 FFmpeg")).OnClick(func() {
						if mygo.Shell.OpenExternal("https://ffmpeg.org/download.html#build-windows") != nil {
							d.notice.Set(tr("无法打开 FFmpeg 下载页"))
						}
					})
					button(tr("打开工具目录")).OnClick(func() {
						if dir, err := media.EnsureTools(); err != nil || mygo.Shell.OpenPath(dir) != nil {
							d.notice.Set(tr("无法打开目录"))
						}
					})
				})
			})
		})
	})
}

func (d *dashboard) mediaPane() {
	pane(func() {
		ui.Show(func() bool { return d.candidate.Get() != nil }, func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(func() string {
					p := d.candidate.Get()
					if p == nil {
						return ""
					}
					if d.mediaError() != "" {
						return tr("未切换，已保留当前画面") + " · " + filepath.Base(p.Media.File)
					}
					return tr("正在读取首帧") + " · " + filepath.Base(p.Media.File)
				}).Style(label, s.Grow(1), s.Width(0), s.SingleLine(true))
				button(tr("取消")).OnClick(func() { d.candidate.Set(nil) })
			})
		})
		d.decoderHelp()
		d.assetPane()

		ui.Show(func() bool { return d.theme.Get() == prefs.Custom }, func() {
			ui.Row().Style(row).Children(func() {
				icon(photoIcon, 21).Style(s.TextColor(accent))
				ui.Text(func() string {
					if d.media.Get() == "" {
						return tr("选择一个本地文件")
					}
					return filepath.Base(d.media.Get())
				}).Tooltip(d.media.Get).Style(strong, s.SingleLine(true), s.Grow(1), s.Width(0))
				button(tr("选择文件")).OnClick(d.pickMedia)
				button(tr("重播")).Disabled(func() bool { return d.media.Get() == "" || d.busy.Get() || d.candidate.Get() != nil }).OnClick(func() { d.do(replay) })
			})
			segments(tr("画面适配"), d.fit, tr("居中裁切"), tr("完整显示"), tr("拉伸"))
			ui.Show(func() bool { return media.IsMovie(d.media.Get()) }, func() {
				choice(tr("帧率 FPS"), d.rate, "5", "10", "15", "24")
				toggle(tr("仅播一次"), d.once)
				ui.Show(func() bool { return d.info.Get().VideoCache != media.CacheOff }, func() {
					ui.Text(func() string {
						switch d.info.Get().VideoCache {
						case media.CacheBuilding:
							return tr("正在生成小屏缓存，首次播完后保存。")
						case media.CacheReady:
							return tr("小屏缓存已就绪，重播时自动复用。")
						case media.CacheUnavailable:
							return tr("小屏缓存不可用，继续播放原视频。")
						}
						return ""
					}).Style(hint)
				})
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
				primary(tr("选择图片或视频")).OnClick(d.pickMedia)
				ui.Show(func() bool { return d.media.Get() != "" }, func() { button(tr("恢复上次媒体")).OnClick(func() { d.chooseFile(d.media.Peek()) }) })
			})
		})
		d.outputControls()
	})
}
