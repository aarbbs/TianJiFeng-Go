package app

import (
	"image"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func (d *dashboard) editor() {
	ui.Row().Style(row, s.Height(58), s.Padding(0, 16), s.Gap(6)).Children(func() {
		ui.Text(func() string {
			if i := d.tab.Get(); i <= profilesTab {
				return designTitles()[i]
			}
			return tr("传感器")
		}).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Spacer()
		ui.Show(func() bool { return d.tab.Get() <= profilesTab }, func() {
			iconButton(tr("导入主题"), inIcon, d.importTheme)
			iconButton(tr("导出主题"), outIcon, d.exportTheme)
			ui.Show(func() bool { return d.tab.Get() != profilesTab }, func() {
				d.quickSave()
			})
		})
	})
	ui.TabPanels(d.tab, d.dialPane, d.mediaPane, d.layerPane, d.libraryPane, d.sensorPane).Style(s.Height(0), s.Grow(1))
}

func pane(fn func()) ui.Element {
	return ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Gap(12), s.Padding(4, 16, 18, 16)).Children(fn)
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

// Use the same renderer as the display for the gallery. Only the four small
// bitmaps survive the first visit. Sensor updates repaint the main preview only.
func (d *dashboard) gallery() {
	if d.dialPreviews != nil {
		return
	}
	d.dialPreviews = make(map[int]*ui.Bitmap)
	r := render.New()
	m := sensors.Sample{Time: time.Date(2026, 1, 2, 10, 24, 36, 0, time.UTC), CPU: 38, GPU: 72, CPUTemp: 52, GPUTemp: 64, Memory: 45, RAMUsed: 14745, RAMTotal: 32768, UptimeMinutes: 264}
	var tmp *image.RGBA
	for _, id := range []int{prefs.Dual, prefs.Clock, prefs.Overview, prefs.Stripes} {
		tmp = r.ComposeInto(tmp, m, prefs.Settings{Theme: id}, nil)
		img := image.NewRGBA(image.Rect(0, 0, 144, 144))
		draw.BiLinear.Scale(img, img.Bounds(), tmp, tmp.Bounds(), draw.Src, nil)
		d.dialPreviews[id] = ui.NewBitmap(img)
	}
}

func (d *dashboard) dialPane() {
	d.gallery()
	size := ui.Current().Size()
	side := func() float32 { return max(68, min(132, (size.Get().Height-432)/2)) }
	ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Padding(0, 16, 14, 16), s.Gap(func() float32 {
		if size.Get().Height < 630 {
			return 9
		}
		return 14
	})).Children(func() {
		ui.Text(func() string {
			switch d.theme.Get() {
			case prefs.Custom:
				return tr("媒体播放中 · 选择表盘可切换")
			case prefs.Layers:
				return bi("选择表盘后仍可在图层页继续编辑画布", "Select a dial. Your canvas stays in Layers.")
			}
			return bi("选择后立即预览，推屏时同步到设备", "Changes appear here and on a connected display.")
		}).Style(hint)
		ui.Column().Style(s.Gap(9)).Children(func() {
			for _, pair := range [][2]int{{prefs.Dual, prefs.Clock}, {prefs.Overview, prefs.Stripes}} {
				ui.Row().Style(s.Gap(10)).Children(func() {
					for _, id := range pair {
						name := tr(titles[id])
						picked := func() bool { return d.theme.Get() == id }
						ui.ButtonBase().Label(name).Checked(picked).OnClick(func() {
							d.candidate.Set(nil)
							d.theme.Set(id)
						}).Style(tile(picked), s.Padding(4), s.Gap(3)).Children(func() {
							ui.Box().Style(s.Width(s.Fill), s.Background(s.Hex("#0D1420")), s.Radius(7), s.Align(s.Center)).Children(func() {
								ui.Image(d.dialPreviews[id]).Style(s.Width(side), s.Height(side), s.Radius(5))
							})
							ui.Row().Style(row, s.Width(s.Fill), s.Height(24), s.Padding(0, 6)).Children(func() {
								ui.Text(name)
								ui.Spacer()
								ui.Show(picked, func() {
									ui.Box().Style(s.Width(16), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.Background(accent), s.Radius(8), s.TextColor(surface)).Children(func() { icon(checkIcon, 13) })
								})
							})
						})
					}
				})
			}
		})
		ui.Show(func() bool { return d.theme.Get() == prefs.Custom || d.theme.Get() == prefs.Layers }, func() {
			ui.Show(func() bool { return d.theme.Get() == prefs.Custom }, func() {
				button(tr("编辑媒体与叠加信息")).OnClick(func() { d.tab.Set(mediaTab) })
			}, func() {
				actionButton(bi("继续编辑画布", "Resume canvas"), layersIcon).OnClick(func() { d.tab.Set(layersTab) })
			})
		}, func() {
			section(tr("表盘配色"))
			ui.Row().Style(s.Gap(7)).Children(func() {
				for i, name := range []string{tr("薄荷"), tr("冰橙"), tr("日落"), tr("黑白")} {
					colors := [4][2]string{{"#5CEBC7", "#B39DFF"}, {"#52BFFF", "#FFAF5B"}, {"#FF86A0", "#FFD36C"}, {"#F1F5F8", "#344354"}}[i]
					picked := func() bool { return d.palette.Get() == i }
					ui.ButtonBase().Label(name).Checked(picked).Style(tile(picked), s.Height(57), s.Gap(4)).OnClick(func() { d.palette.Set(i) }).Children(func() {
						ui.Row().Style(s.Gap(2)).Children(func() {
							for _, hex := range colors {
								ui.Box().Style(s.Width(19), s.Height(16), s.Radius(5), s.Background(s.Hex(hex)), s.BorderWidth(1), s.BorderColor(s.Hex("#12233218")))
							}
						})
						ui.Text(name)
					})
				}
			})
			toggle(tr("隐藏时钟秒数"), d.hideSeconds)
			replace := ui.NewSignal(false)
			title := bi("转为可编辑图层", "Convert to layers")
			ui.AlertDialog(replace, title, bi("将替换上次编辑的画布，已保存的方案不变。", "Replace the previous canvas? Saved profiles will be kept."), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: bi("替换画布", "Replace canvas"), OnClick: d.templateLayers})
			actionButton(title, layersIcon).OnClick(func() {
				if c := d.layers.canvas.Peek(); c != nil && len(c.Items) > 0 {
					replace.Set(true)
					return
				}
				d.templateLayers()
			})
		})
	})
}

func (d *dashboard) decoderHelp() {
	ui.Show(func() bool { return !d.hasDecoder.Get() || d.mediaError() != "" }, func() {
		ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(soft), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return d.mediaError() != "" }, func() {
				reason := func() string { return tr(d.mediaError()) }
				ui.Text(reason).Tooltip(reason).Style(label, s.TextColor(s.Palette.Danger), s.MaxHeight(76))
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
	over := ui.NewSignal(false)
	var library ui.Element
	scroll := pane(func() {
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
		ui.Show(func() bool { return d.mediaError() != "" }, d.decoderHelp)
		ui.Show(func() bool { return len(d.assets.Get()) > 0 }, func() {
			ui.Row().Style(row).Children(func() {
				section(bi("播放设置", "Playback"))
				ui.Spacer()
				actionButton(bi("查看素材库", "View library"), folderIcon).OnClick(func() {
					library.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, Animation: &ui.Smooth})
				})
			})
		})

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
				ui.Show(func() bool { return media.IsMovie(d.media.Get()) }, func() {
					button(tr("重播")).Disabled(func() bool { return d.busy.Get() || d.candidate.Get() != nil }).OnClick(func() { d.do(replay) })
				})
			})
			ui.Text(bi("可拖入新文件，读取首帧后切换", "Drop a file here to switch after the first frame.")).Style(hint)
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
				ui.Text(bi("拖入图片、GIF 或视频，读取首帧后切换。", "Drop an image, GIF or video here.")).Style(label)
				primary(tr("选择图片或视频")).OnClick(d.pickMedia)
				ui.Show(func() bool { return d.media.Get() != "" }, func() { button(tr("恢复上次媒体")).OnClick(func() { d.chooseFile(d.media.Peek()) }) })
			})
		})
		ui.Show(func() bool { return d.mediaError() == "" }, d.decoderHelp)
		library = ui.Column().Style(s.Gap(10)).Children(d.assetPane)
	})
	scroll.OnFileDrop(d.dropMedia).OnFileDragOver(func(v bool) { over.Set(v) }).Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Background(selected)
		}
		return s.Attr{}
	}))
	ui.Watch(d.candidate.Get, func(next, old *prefs.Profile) {
		if next != nil {
			scroll.ScrollTo(0, 0)
		}
	})
}
