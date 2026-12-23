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
	ui.Column().Style(s.Padding(4, 16, 10, 16), s.Gap(10)).Children(func() {
		reset := ui.NewSignal(false)
		ui.AlertDialog(reset, bi("新建空白", "New canvas"), bi("替换当前画布？已保存的方案不变。", "Replace this canvas? Saved profiles are kept."), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: bi("新建", "Create"), OnClick: d.blankLayers})
		ui.Row().Style(row).Children(func() {
			ui.Show(func() bool { return d.theme.Get() == prefs.Layers }, func() {
				undo := func() { e.travel(false) }
				redo := func() { e.travel(true) }
				ui.Shortcut(ui.Cmd, ui.KeyZ, undo)
				ui.Shortcut(ui.Cmd, ui.KeyY, redo)
				ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, redo)
				iconButton(bi("撤销", "Undo"), undoIcon, undo).Tooltip(bi("撤销", "Undo") + "  Ctrl+Z").Disabled(func() bool { return e.historySizes.Get()[0] == 0 })
				iconButton(bi("重做", "Redo"), redoIcon, redo).Tooltip(bi("重做", "Redo") + "  Ctrl+Y").Disabled(func() bool { return e.historySizes.Get()[1] == 0 })
				ui.Switch(e.snap, bi("吸附", "Snap"))
			}, func() { section(bi("添加图层", "Add layer")) })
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
				add := bi("添加", "Add ") + name
				ui.ButtonBase().Label(add).Tooltip(add).Style(control, s.Grow(1), s.Width(0), s.Padding(0, 2), s.Gap(3)).Children(func() {
					icon(plusIcon, 13).Style(s.TextColor(accent))
					ui.Text(name)
				}).OnClick(func() {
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
	})
	pane(func() {
		ui.Show(func() bool { return d.theme.Get() != prefs.Layers }, func() {
			ui.Column().Style(s.Background(rail), s.Radius(12), s.Padding(18, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
				icon(layersIcon, 32).Style(s.TextColor(accent))
				ui.Show(func() bool { return e.canvas.Get() != nil }, func() {
					ui.Text(func() string {
						if c := e.canvas.Get(); c != nil {
							return fmt.Sprintf(bi("上次的画布 · %d 层", "Last canvas · %d layers"), len(c.Items))
						}
						return ""
					}).Style(strong)
					ui.Text(bi("新图层会添加到上次的画布。", "New layers go onto your last canvas.")).Style(label)
					primary(bi("继续编辑画布", "Resume canvas")).OnClick(func() { d.activateCanvas(e.canvas.Peek(), e.selected.Peek()) })
				}, func() {
					section(bi("开始设计画布", "Create a canvas"))
					ui.Text(bi("从上方添加第一个图层，或用当前内置表盘创建模板。", "Add a layer above or start from a built-in layout.")).Style(label)
					ui.Show(func() bool { return d.theme.Get() != prefs.Custom }, func() {
						primary(bi("转为可编辑图层", "Convert to layers")).OnClick(d.templateLayers)
					}, func() {
						actionButton(bi("选择内置表盘", "Choose a dial"), gaugeIcon).OnClick(func() { d.tab.Set(builtinsTab) })
					})
				})
			})
		}, func() {
			ui.Text(bi("拖动图层移动，拖角缩放。方向键微调，Shift 加速。", "Drag to move or resize at corners. Shift + arrows moves 10 px.")).Style(hint)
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
			ui.Show(func() bool { return e.selected.Get() < 0 }, func() {
				ui.Text(func() string {
					if c := e.canvas.Get(); c == nil || len(c.Items) == 0 {
						return bi("画布为空，点击上方按钮添加图层。", "Use the buttons above to add the first layer.")
					}
					return bi("选择左侧图层或点击预览，即可编辑属性。", "Select a layer in the list or preview to edit it.")
				}).Style(label)
			})
			toggle(tr("隐藏时钟秒数"), d.hideSeconds)
		})
	})
}

func (d *dashboard) layerStack() {
	e := d.layers
	count := ui.NewMemo(func() int {
		if c := e.canvas.Get(); c != nil {
			return len(c.Items)
		}
		return 0
	})
	rule()
	ui.Row().Style(row, s.Padding(4, 4), s.Gap(4)).Children(func() {
		ui.Text(func() string {
			return fmt.Sprintf(bi("图层 · %d", "Layers · %d"), count.Get())
		}).Style(s.FontSize(13), s.FontWeight(s.Semibold))
		ui.Spacer()
		for _, dir := range []int{1, -1} {
			op, symbol := bi("上移", "Raise"), "↑"
			if dir < 0 {
				op, symbol = bi("下移", "Lower"), "↓"
			}
			button(symbol).Label(op).Tooltip(op).Style(s.Width(27), s.Height(27), s.Padding(0)).Disabled(func() bool {
				i := e.selected.Get()
				_, ok := layerAt(e.canvas.Get(), i+dir)
				return i < 0 || !ok
			}).OnClick(func() { d.orderLayer(e.selected.Peek(), dir) })
		}
	})
	ui.ScrollView().Style(s.Grow(1), s.Height(0), s.Gap(3), s.Padding(0, 10, 4, 0)).Children(func() {
		ui.For(func() []int {
			ids := make([]int, count.Get())
			for j := range ids {
				ids[j] = len(ids) - 1 - j
			}
			return ids
		}, func(i int) int { return i }, func(i int) {
			get := ui.NewMemo(func() prefs.Layer { l, _ := layerAt(e.canvas.Get(), i); return l }).Get
			selectedLayer := func() bool { return e.selected.Get() == i }
			name := func() string { return fmt.Sprintf("%02d  %s", i+1, layerTitle(get())) }
			line := ui.Row().Style(row, s.Gap(1), s.Height(34), s.Radius(6), s.Background(func() s.Color {
				if selectedLayer() {
					return selected
				}
				return s.Transparent
			}))
			line.Children(func() {
				ui.ButtonBase().Label(name).Tooltip(name).Checked(selectedLayer).Style(s.Width(0), s.Grow(1), s.Height(34), s.Direction(s.Horizontal), s.Justify(s.Start), s.Align(s.Center), s.Padding(0, 6), s.Radius(6), s.Cursor(s.CursorPointer), s.FontSize(13), s.TextColor(quiet), hover, s.Checked(s.TextColor(accent), s.FontWeight(s.Semibold))).OnClick(func() { e.selected.Set(i) }).Children(func() { ui.Text(name).Style(s.SingleLine(true), s.MaxWidth(s.Fill)) })
				ui.Show(func() bool { return get().Hidden }, func() {
					iconButton(bi("显示", "Show"), eyeOffIcon, func() { e.change(i, func(l *prefs.Layer) { l.Hidden = false }) }).Style(s.Width(27), s.Height(27), s.BorderWidth(0), s.Background(s.Transparent))
				}, func() {
					iconButton(bi("隐藏", "Hide"), eyeIcon, func() { e.change(i, func(l *prefs.Layer) { l.Hidden = true }) }).Style(s.Width(27), s.Height(27), s.BorderWidth(0), s.Background(s.Transparent))
				})
			})
			ui.Watch(selectedLayer, func(sel, _ bool) {
				if sel {
					line.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
				}
			})
		})
	})
	ui.Text(bi("上方图层优先显示", "Top layers appear first")).Style(hint, s.Padding(4, 6))
}

func bindProp[T comparable](e *layerEditor, i int, get func(prefs.Layer) T, put func(*prefs.Layer, T)) *ui.Signal[T] {
	read := func() T { l, _ := layerAt(e.canvas.Get(), i); return get(l) }
	group := e.newGroup()
	v := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(next, _ T) { v.Set(next) })
	ui.Watch(v.Get, func(next, _ T) {
		if e.selected.Peek() == i {
			e.edit(i, group, false, func(l *prefs.Layer) { put(l, next) })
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
			ui.StepSlider(v, float64(lo), float64(hi), 1).Label(name).Style(s.Grow(1), s.Width(0))
			numberField(v, name, lo, hi)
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
		ui.TextInput(text).MaxLength(256).Label(name).Placeholder(name).Style(s.Height(34))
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
			ui.TextInput(hex).MaxLength(7).Label(bi("颜色 RGB", "RGB color")).Placeholder("RRGGBB").Style(s.Height(32), s.Width(92)).OnFocus(func(in bool) {
				if !in {
					cur, _ := layerAt(e.canvas.Peek(), i)
					hex.Set(fmt.Sprintf("%06X", cur.RGB))
				}
			})
			for _, col := range []string{"EFF8FF", "5CEBC7", "B39DFF", "FFB057", "FF86A0", "111827"} {
				picked := func() bool { return strings.EqualFold(strings.TrimPrefix(hex.Get(), "#"), col) }
				ui.ButtonBase().Label("#"+col).Tooltip("#"+col).Checked(picked).Style(s.Width(24), s.Height(24), s.Radius(12), s.BorderWidth(1), s.BorderColor(border), s.Background(s.Hex("#"+col)), s.Cursor(s.CursorPointer), s.Justify(s.Center), s.Align(s.Center),
					s.Checked(s.BorderColor(accent), s.BorderWidth(2)), s.Hover(s.BorderColor(accent))).OnClick(func() { hex.Set(col) }).Children(func() {
					ui.Show(picked, func() {
						color := s.Hex("#142638")
						if col == "111827" {
							color = s.Hex("#FFFFFF")
						}
						icon(checkIcon, 14).Style(s.TextColor(color))
					})
				})
			}
		})
		ui.Show(func() bool {
			v := strings.TrimPrefix(hex.Get(), "#")
			_, err := strconv.ParseUint(v, 16, 24)
			return len(v) != 6 || err != nil
		}, func() {
			ui.Text(bi("请输入六位色值，例如 5CEBC7", "Enter a six-digit color such as 5CEBC7")).Style(hint, s.TextColor(s.Palette.Danger))
		})
	}
	num(bi("不透明度", "Opacity"), 0, 100, func(l *prefs.Layer) *int { return &l.Opacity })
	num("X", 0, 479, func(l *prefs.Layer) *int { return &l.X })
	num("Y", 0, 479, func(l *prefs.Layer) *int { return &l.Y })
	num(bi("宽", "Width"), 1, 480, func(l *prefs.Layer) *int { return &l.W })
	num(bi("高", "Height"), 1, 480, func(l *prefs.Layer) *int { return &l.H })
}

// Preserve incomplete text until commit so entering a precise coordinate
// doesn't move the layer through every intermediate digit.
func numberField(v *ui.Signal[float64], name string, lo, hi int) {
	format := func() string { return strconv.Itoa(int(v.Get())) }
	value := ui.NewSignal(ui.Untrack(format))
	ui.Watch(format, func(s, _ string) { value.Set(s) })
	commit := func() {
		if n, err := strconv.Atoi(strings.TrimSpace(value.Peek())); err == nil {
			v.Set(float64(min(hi, max(lo, n))))
		}
		value.Set(ui.Untrack(format))
	}
	ui.TextInput(value).OnSubmit(commit).Label(name+bi("数值", " value")).OnFocus(func(in bool) {
		if !in {
			commit()
		}
	}).Style(s.Width(54), s.Height(30), s.FontSize(13))
}
