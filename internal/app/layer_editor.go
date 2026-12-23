package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
)

func metricNames() []string {
	if useEnglish.Load() {
		return []string{"CPU load", "GPU load", "Memory use", "CPU temperature", "GPU temperature", "CPU power", "GPU power", "CPU clock", "GPU clock", "GPU fan", "RAM used", "Total RAM", "VRAM used", "Total VRAM", "RAM temperature", "GPU hotspot", "VRAM temperature", "Busiest thread", "Cached RAM", "Uptime", "Clock", "Date"}
	}
	return []string{"CPU 负载", "GPU 负载", "内存占用", "CPU 温度", "GPU 温度", "CPU 功耗", "GPU 功耗", "CPU 频率", "GPU 频率", "显卡风扇", "已用内存", "内存总量", "已用显存", "显存总量", "内存温度", "GPU 热点", "显存温度", "最忙线程", "缓存内存", "运行分钟", "时钟", "日期"}
}
func layerKind(k int) string {
	return []string{bi("文字", "Text"), bi("数据", "Data"), bi("媒体", "Media"), bi("装饰", "Shape")}[k]
}
func layerTitle(l prefs.Layer) string {
	switch l.Kind {
	case prefs.TextLayer:
		if l.Text != "" {
			return l.Text
		}
	case prefs.DataLayer:
		return metricNames()[l.Metric]
	case prefs.MediaLayer:
		if l.File == "" {
			return bi("待选择素材", "Choose media")
		}
		return filepath.Base(l.File)
	case prefs.ShapeLayer:
		return []string{bi("矩形", "Rectangle"), bi("椭圆", "Ellipse"), bi("边框", "Outline")}[l.Shape]
	}
	return layerKind(l.Kind)
}

func (d *dashboard) layerPane() {
	e := d.layers
	pane(func() {
		reset := ui.NewSignal(false)
		ui.AlertDialog(reset, bi("新建空白", "New canvas"), bi("替换当前画布？已保存的方案不变。", "Replace this canvas? Saved profiles are kept."), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: bi("新建", "Create"), OnClick: d.blankLayers})
		ui.Row().Style(row).Children(func() {
			section(bi("添加图层", "Add layer"))
			ui.Spacer()
			button(bi("新建空白", "New canvas")).OnClick(func() {
				if c := e.canvas.Peek(); c != nil && len(c.Items) > 0 {
					reset.Set(true)
				} else {
					d.blankLayers()
				}
			})
		})
		ui.Row().Style(s.Gap(5)).Children(func() {
			for k := 0; k <= prefs.ShapeLayer; k++ {
				name := layerKind(k)
				button(name).Style(s.Grow(1), s.Width(0), s.Padding(0, 2)).OnClick(func() {
					l := prefs.NewLayer(k)
					if k == prefs.TextLayer {
						l.Text = bi("自定义文字", "Your text")
					}
					if k == prefs.MediaLayer {
						d.pickChecked(func(path string) { l.File = path; d.addLayer(l) })
						return
					}
					if c := e.canvas.Peek(); c != nil {
						l.Y = min(480-l.H, l.Y+len(c.Items)%5*16)
					}
					d.addLayer(l)
				})
			}
		})
		ui.Show(func() bool { return d.theme.Get() != prefs.Layers }, func() {
			ui.Text(bi("添加图层后切换到独立画布，也可在内置表盘页转换模板。", "Add a layer or convert a built-in dial to start editing.")).Style(hint)
			ui.Show(func() bool { return e.canvas.Get() != nil }, func() {
				button(bi("继续编辑画布", "Resume canvas")).OnClick(func() { d.activateCanvas(e.canvas.Peek(), -1) })
			})
		}, func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(bi("在预览中选择并拖动", "Select and drag in preview")).Style(hint)
				ui.Spacer()
				ui.Switch(e.snap, bi("吸附", "Snap"))
			})
			ui.Show(func() bool { return d.info.Get().layerError }, func() {
				button(bi("检查并重试素材", "Retry layer media")).OnClick(func() { d.do(replay) })
			})
			ui.For(func() [][2]int {
				index := e.selected.Get()
				if _, ok := layerAt(e.canvas.Get(), index); !ok {
					return nil
				}
				return [][2]int{{index, e.revision.Get()}}
			}, func(k [2]int) [2]int { return k }, func(k [2]int) { d.layerProperties(k[0]) })
			rule()
			section(bi("图层 · 上方优先", "Layers · front first"))
			ui.For(func() []int {
				c := e.canvas.Get()
				if c == nil {
					return nil
				}
				ids := make([]int, len(c.Items))
				for j := range ids {
					ids[j] = len(ids) - 1 - j
				}
				return ids
			}, func(i int) int { return i }, func(i int) {
				get := func() prefs.Layer { l, _ := layerAt(e.canvas.Get(), i); return l }
				name := func() string { return fmt.Sprintf("%02d  %s", i+1, layerTitle(get())) }
				ui.Row().Style(row, s.Gap(4)).Children(func() {
					button(name).Tooltip(name).Style(s.Width(0), s.Grow(1), s.SingleLine(true), s.Justify(s.Start), s.Padding(0, 6), s.Dynamic(func() s.Attr {
						if e.selected.Get() == i {
							return s.Of(s.Background(selected), s.TextColor(accent))
						}
						return s.Attr{}
					})).OnClick(func() { e.selected.Set(i) })
					button(func() string {
						if get().Hidden {
							return bi("显示", "Show")
						}
						return bi("隐藏", "Hide")
					}).Style(s.Padding(0, 6)).OnClick(func() { e.change(i, func(l *prefs.Layer) { l.Hidden = !l.Hidden }) })
					for _, dir := range []int{1, -1} {
						op := bi("上移", "Raise")
						symbol := "↑"
						if dir < 0 {
							op = bi("下移", "Lower")
							symbol = "↓"
						}
						button(symbol).Label(op).Style(s.Width(30), s.Padding(0)).Disabled(func() bool { _, ok := layerAt(e.canvas.Get(), i+dir); return !ok }).OnClick(func() { d.orderLayer(i, dir) })
					}
				})
			})
			toggle(tr("隐藏时钟秒数"), d.hideSeconds)
			d.outputControls()
		})
	})
}

func bindProp[T comparable](e *layerEditor, i int, get func(prefs.Layer) T, put func(*prefs.Layer, T)) *ui.Signal[T] {
	read := func() T { l, _ := layerAt(e.canvas.Get(), i); return get(l) }
	v := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(next, _ T) { v.Set(next) })
	ui.Watch(v.Get, func(next, _ T) {
		if e.selected.Peek() == i {
			e.change(i, func(l *prefs.Layer) { put(l, next) })
			// Reflect bounds applied by change even when the model didn't move.
			if actual := ui.Untrack(read); next != actual {
				v.Set(actual)
			}
		}
	})
	return v
}

func (d *dashboard) layerProperties(i int) {
	e := d.layers
	l, ok := layerAt(e.canvas.Peek(), i)
	if !ok {
		return
	}
	ui.Row().Style(row).Children(func() {
		section(fmt.Sprintf("%02d · %s", i+1, layerKind(l.Kind)))
		ui.Spacer()
		button(bi("复制", "Copy")).OnClick(func() { d.orderLayer(i, 2) })
		button(tr("删除")).Style(s.TextColor(s.Palette.Danger)).OnClick(func() { d.orderLayer(i, 0) })
	})
	num := func(name string, lo, hi int, fieldOf func(*prefs.Layer) *int) {
		v := bindProp(e, i, func(l prefs.Layer) float64 { return float64(*fieldOf(&l)) }, func(l *prefs.Layer, f float64) { *fieldOf(l) = int(math.Round(f)) })
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Text(name).Style(label, s.Width(60))
			ui.Slider(v, float64(lo), float64(hi)).Label(name).Style(s.Grow(1))
			ui.Text(func() string { return fmt.Sprintf("%.0f", v.Get()) }).Style(s.Width(32))
		})
	}
	choiceValue := func(fieldOf func(*prefs.Layer) *int) *ui.Signal[int] {
		return bindProp(e, i, func(l prefs.Layer) int { return *fieldOf(&l) }, func(l *prefs.Layer, v int) { *fieldOf(l) = v })
	}
	switch l.Kind {
	case prefs.TextLayer, prefs.DataLayer:
		if l.Kind == prefs.DataLayer {
			optionDropdown(bi("数据项", "Metric"), choiceValue(func(l *prefs.Layer) *int { return &l.Metric }), metricNames()...).Style(s.Width(s.Fill))
			segments(bi("数值格式", "Format"), choiceValue(func(l *prefs.Layer) *int { return &l.Format }), bi("整数", "Integer"), bi("小数", "Decimal"), "%", bi("带单位", "Units"))
		}
		text := bindProp(e, i, func(l prefs.Layer) string { return l.Text }, func(l *prefs.Layer, t string) { l.Text = t })
		name := bi("单行文字", "Single line")
		if l.Kind == prefs.DataLayer {
			name = bi("前缀（可选）", "Optional prefix")
		}
		ui.TextInput(text).Label(name).Placeholder(name).Style(s.Height(34))
		ui.Row().Style(row).Children(func() {
			segments(bi("对齐", "Align"), choiceValue(func(l *prefs.Layer) *int { return &l.Align }), bi("左", "Left"), bi("中", "Center"), bi("右", "Right")).Style(s.Grow(1), s.Width(0))
			ui.Switch(bindProp(e, i, func(l prefs.Layer) bool { return l.Bold }, func(l *prefs.Layer, v bool) { l.Bold = v }), bi("粗体", "Bold"))
		})
		num(bi("字号", "Size"), 1, 240, func(l *prefs.Layer) *int { return &l.Size })
	case prefs.MediaLayer:
		ui.Row().Style(row).Children(func() {
			ui.Text(func() string { v, _ := layerAt(e.canvas.Get(), i); return layerTitle(v) }).Style(label, s.Width(0), s.Grow(1), s.SingleLine(true))
			button(bi("换素材", "Replace")).OnClick(func() {
				orig := e.canvas.Peek()
				d.pickChecked(func(path string) {
					if orig == e.canvas.Peek() {
						e.change(i, func(l *prefs.Layer) { l.File = path })
					}
				})
			})
		})
		segments(tr("画面适配"), choiceValue(func(l *prefs.Layer) *int { return &l.Fit }), tr("居中裁切"), tr("完整显示"), tr("拉伸"))
	case prefs.ShapeLayer:
		segments(bi("形状", "Shape"), choiceValue(func(l *prefs.Layer) *int { return &l.Shape }), bi("矩形", "Rectangle"), bi("椭圆", "Ellipse"), bi("边框", "Outline"))
	}
	if l.Kind != prefs.MediaLayer {
		hex := ui.NewSignal(fmt.Sprintf("%06X", l.RGB))
		ui.Watch(hex.Get, func(v, _ string) {
			v = strings.TrimPrefix(v, "#")
			if n, err := strconv.ParseUint(v, 16, 24); err == nil && len(v) == 6 {
				e.change(i, func(l *prefs.Layer) { l.RGB = uint32(n) })
			}
		})
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.TextInput(hex).Label(bi("颜色 RGB", "RGB color")).Placeholder("RRGGBB").Style(s.Height(30), s.Width(90))
			for _, col := range []string{"EFF8FF", "5CEBC7", "B39DFF", "FFB057", "FF86A0", "111827"} {
				ui.ButtonBase().Label("#"+col).Style(s.Width(22), s.Height(22), s.Radius(11), s.BorderWidth(1), s.BorderColor(border), s.Background(s.Hex("#"+col)), s.Cursor(s.CursorPointer)).OnClick(func() { hex.Set(col) })
			}
		})
	}
	num(bi("透明度", "Opacity"), 0, 100, func(l *prefs.Layer) *int { return &l.Opacity })
	num("X", 0, 479, func(l *prefs.Layer) *int { return &l.X })
	num("Y", 0, 479, func(l *prefs.Layer) *int { return &l.Y })
	num(bi("宽", "Width"), 1, 480, func(l *prefs.Layer) *int { return &l.W })
	num(bi("高", "Height"), 1, 480, func(l *prefs.Layer) *int { return &l.H })
}
