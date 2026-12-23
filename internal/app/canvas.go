package app

import (
	"image"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
)

type layerEditor struct {
	canvas           *ui.Signal[*prefs.Canvas]
	selected         *ui.Signal[int]
	snap             *ui.Signal[bool]
	revision         *ui.Signal[int]
	undo, redo       []canvasEdit
	historySizes     *ui.Signal[[2]int]
	group, lastGroup uint64
	lastChange       time.Time
}

func newLayerEditor(c *prefs.Canvas) *layerEditor {
	return &layerEditor{canvas: ui.NewSignal(c), selected: ui.NewSignal(-1), snap: ui.NewSignal(true), revision: ui.NewSignal(0), historySizes: ui.NewSignal([2]int{})}
}

// History holds immutable canvas snapshots only. A drag is one edit and
// consecutive changes of a single property are coalesced while typing.
type canvasEdit struct {
	canvas   *prefs.Canvas
	selected int
}

func (e *layerEditor) snapshot() canvasEdit {
	c := e.canvas.Peek()
	if c == nil {
		c = &prefs.Canvas{Version: 1}
	}
	return canvasEdit{c, e.selected.Peek()}
}

func (e *layerEditor) newGroup() uint64 {
	e.group++
	return e.group
}

func (e *layerEditor) remember(group uint64, drag bool) {
	if group == 0 || group != e.lastGroup || !drag && time.Since(e.lastChange) > 650*time.Millisecond {
		if len(e.undo) == 40 {
			e.undo = slices.Delete(e.undo, 0, 1)
		}
		e.undo = append(e.undo, e.snapshot())
		e.redo = nil
		e.historySizes.Set([2]int{len(e.undo), len(e.redo)})
	}
	e.lastGroup, e.lastChange = group, time.Now()
}

func (e *layerEditor) travel(forward bool) {
	from, to := &e.undo, &e.redo
	if forward {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	n := len(*from) - 1
	edit := (*from)[n]
	*from = slices.Delete(*from, n, n+1)
	*to = append(*to, e.snapshot())
	e.lastGroup = 0
	e.restore(edit.canvas, edit.selected)
	e.historySizes.Set([2]int{len(e.undo), len(e.redo)})
}

func (e *layerEditor) set(c *prefs.Canvas, index int) {
	if !c.Equal(e.canvas.Peek()) {
		e.remember(0, false)
	}
	e.restore(c, index)
}

func (e *layerEditor) restore(c *prefs.Canvas, index int) {
	e.canvas.Set(c)
	e.selected.Set(index)
	e.revision.Set(e.revision.Peek() + 1)
}

func layerAt(c *prefs.Canvas, i int) (prefs.Layer, bool) {
	if c == nil || i < 0 || i >= len(c.Items) {
		return prefs.Layer{}, false
	}
	return c.Items[i], true
}

func (e *layerEditor) change(i int, update func(*prefs.Layer)) {
	e.edit(i, 0, false, update)
}

func (e *layerEditor) edit(i int, group uint64, drag bool, update func(*prefs.Layer)) {
	c := e.canvas.Peek()
	l, ok := layerAt(c, i)
	if !ok {
		return
	}
	update(&l)
	l.X = min(480-l.W, max(0, l.X))
	l.Y = min(480-l.H, max(0, l.Y))
	if l == c.Items[i] {
		return
	}
	next := c.Clone()
	next.Items[i] = l
	if next.Valid() {
		e.remember(group, drag)
		e.canvas.Set(next)
	}
}

func (d *dashboard) activateCanvas(c *prefs.Canvas, index int) {
	if !c.Valid() {
		d.notice.Set(bi("最多 64 个图层，含 4 个媒体层", "Up to 64 layers including 4 media layers"))
		return
	}
	d.candidate.Set(nil)
	d.layers.set(c, index)
	d.theme.Set(prefs.Layers)
	d.tab.Set(layersTab)
}

func (d *dashboard) addLayer(l prefs.Layer) {
	c := d.layers.canvas.Peek().Clone()
	c.Items = append(c.Items, l)
	d.activateCanvas(c, len(c.Items)-1)
}

func (d *dashboard) orderLayer(i, step int) {
	c := d.layers.canvas.Peek().Clone()
	if _, ok := layerAt(c, i); !ok {
		return
	}
	switch step {
	case 0:
		c.Items = slices.Delete(c.Items, i, i+1)
		i = min(i, len(c.Items)-1)
	case 2:
		l := c.Items[i]
		l.X = min(480-l.W, l.X+12)
		l.Y = min(480-l.H, l.Y+12)
		c.Items = slices.Insert(c.Items, i+1, l)
		i++
	default:
		j := i + step
		if _, ok := layerAt(c, j); !ok {
			return
		}
		c.Items[i], c.Items[j] = c.Items[j], c.Items[i]
		i = j
	}
	d.activateCanvas(c, i)
}

func (d *dashboard) blankLayers() { d.activateCanvas(&prefs.Canvas{Version: 1}, -1) }

func (d *dashboard) templateLayers() {
	cfg := d.config()
	c := &prefs.Canvas{Version: 1}
	colors := [4][2]uint32{{0x5cebc7, 0xb39dff}, {0x52bfff, 0xffaf5b}, {0xff86a0, 0xffd36c}, {0xf1f5f8, 0x90a7b5}}[cfg.Style.Palette]
	data := func(prefix string, key, x, y, w, h, size int, col uint32) {
		l := prefs.NewLayer(prefs.DataLayer)
		l.Text = prefix
		l.Metric = key
		l.X, l.Y, l.W, l.H, l.Size, l.RGB = x, y, w, h, size, col
		c.Items = append(c.Items, l)
	}
	line := func(x, y, w int, col uint32) {
		l := prefs.NewLayer(prefs.ShapeLayer)
		l.X, l.Y, l.W, l.H, l.RGB = x, y, w, 4, col
		c.Items = append(c.Items, l)
	}
	const white = 0xeff8ff
	switch cfg.Theme {
	case prefs.Clock:
		data("", prefs.MetricDate, 15, 52, 450, 48, 24, colors[0])
		data("", prefs.MetricClock, 10, 122, 460, 124, 84, white)
		line(42, 270, 396, colors[1])
		for i, name := range []string{"CPU ", "GPU ", "RAM "} {
			data(name, i, 10+155*i, 300, 150, 80, 23, white)
		}
	case prefs.Stripes:
		data("", prefs.MetricClock, 40, 28, 400, 55, 38, white)
		for i, name := range []string{"CPU   ", "GPU   ", "RAM   "} {
			data(name, i, 40, 100+110*i, 400, 72, 42, colors[i%2])
			line(60, 177+i*110, 360, colors[i%2])
		}
	case prefs.Overview:
		data("", prefs.MetricClock, 40, 24, 400, 60, 38, white)
		for i, name := range []string{"CPU ", "GPU ", "RAM ", "CPU ", "GPU ", "CPU "} {
			x, y := 20+(i%2)*225, 100+i/2*118
			data(name, i, x, y, 210, 90, 26, colors[i%2])
			line(x+10, y+93, 190, colors[i%2])
		}
	default:
		data("", prefs.MetricClock, 40, 30, 400, 60, 40, white)
		for i, name := range []string{"CPU", "GPU"} {
			l := prefs.NewLayer(prefs.ShapeLayer)
			l.Shape = 1
			l.X, l.Y, l.W, l.H = 25+i*225, 128, 205, 205
			l.RGB = colors[i]
			l.Opacity = 17
			c.Items = append(c.Items, l)
			data(name+" ", i, 25+i*225, 167, 205, 80, 34, colors[i])
			data("", 3+i, 25+i*225, 242, 205, 52, 27, white)
		}
		data("RAM   ", prefs.MetricRAM, 45, 369, 390, 60, 32, white)
	}
	d.activateCanvas(c, len(c.Items)-1)
}

func snapCoord(v, size int, on bool) int {
	v = min(480-size, max(0, v))
	if on {
		for _, pos := range []int{0, (480 - size) / 2, 480 - size} {
			if v >= pos-5 && v <= pos+5 {
				return pos
			}
		}
		v = min(480-size, (v+2)/5*5)
	}
	return v
}

func hitLayer(c *prefs.Canvas, x, y int) int {
	if c != nil {
		for i := len(c.Items) - 1; i >= 0; i-- {
			l := c.Items[i]
			if !l.Hidden && l.Opacity > 0 && image.Pt(x, y).In(l.Rect()) {
				return i
			}
		}
	}
	return -1
}

func (d *dashboard) layerGestures(el ui.Element) {
	e := d.layers
	edit := func() bool { return d.theme.Get() == prefs.Layers && d.tab.Get() == layersTab }
	type outline struct {
		Rect    image.Rectangle
		Visible bool
	}
	ui.Watch(func() outline {
		l, ok := layerAt(e.canvas.Get(), e.selected.Get())
		return outline{l.Rect(), edit() && ok && !l.Hidden}
	}, func(_, _ outline) { el.Repaint() })
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if d.tab.Peek() != layersTab || d.theme.Peek() != prefs.Layers {
			return
		}
		l, ok := layerAt(e.canvas.Peek(), e.selected.Peek())
		if !ok || l.Hidden {
			return
		}
		k := r.W / 480
		b := ui.Rect{X: r.X + float32(l.X)*k, Y: r.Y + float32(l.Y)*k, W: float32(l.W) * k, H: float32(l.H) * k}
		p.StrokeDashed(b, s.Hex("#72FFDE"), 1, 1.6)
		for _, x := range []float32{b.X, b.X + b.W} {
			for _, y := range []float32{b.Y, b.Y + b.H} {
				p.Fill(ui.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, s.Hex("#FFFFFF"), 1)
			}
		}
	})
	size := el.Size()
	index := -1
	var start image.Point
	var original prefs.Layer
	var group uint64
	var corner image.Point
	var revision int
	el.Focusable().OnKey(func(ev ui.KeyEvent) bool {
		i := e.selected.Peek()
		if !edit() || i < 0 || ev.Mods&^ui.Shift != 0 {
			return false
		}
		step := 1
		if ev.Mods == ui.Shift {
			step = 10
		}
		delta := image.Point{}
		switch ev.Key {
		case ui.KeyLeft:
			delta.X = -step
		case ui.KeyRight:
			delta.X = step
		case ui.KeyUp:
			delta.Y = -step
		case ui.KeyDown:
			delta.Y = step
		case ui.KeyEscape:
			e.selected.Set(-1)
			return true
		case ui.KeyDelete:
			if !ev.Repeat {
				d.orderLayer(i, 0)
			}
			return true
		default:
			return false
		}
		e.change(i, func(l *prefs.Layer) { l.X += delta.X; l.Y += delta.Y })
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		if !edit() || ev.Button != 0 {
			index = -1
			return
		}
		k := 480 / float64(max(1, size.Get().Width))
		p := image.Pt(int(math.Round(float64(ev.X)*k)), int(math.Round(float64(ev.Y)*k)))
		switch ev.Kind {
		case ui.PointerPress:
			el.Focus()
			start, revision, group = p, e.revision.Peek(), e.newGroup()
			index = e.selected.Peek()
			corner = image.Point{}
			if l, ok := layerAt(e.canvas.Peek(), index); ok && !l.Hidden {
				corner = resizeCorner(l.Rect(), p, int(math.Ceil(7*k)))
			}
			if corner == (image.Point{}) {
				index = hitLayer(e.canvas.Peek(), p.X, p.Y)
				e.selected.Set(index)
			}
			original, _ = layerAt(e.canvas.Peek(), index)
		case ui.PointerMove:
			if index >= 0 && revision == e.revision.Peek() && index == e.selected.Peek() {
				e.edit(index, group, true, func(l *prefs.Layer) {
					delta := p.Sub(start)
					if corner == (image.Point{}) {
						l.X, l.Y = original.X, original.Y
						if delta.X != 0 {
							l.X = snapCoord(original.X+delta.X, l.W, e.snap.Peek())
						}
						if delta.Y != 0 {
							l.Y = snapCoord(original.Y+delta.Y, l.H, e.snap.Peek())
						}
						return
					}
					l.X, l.W = resizeEdge(original.X, original.W, delta.X, corner.X, e.snap.Peek())
					l.Y, l.H = resizeEdge(original.Y, original.H, delta.Y, corner.Y, e.snap.Peek())
				})
			}
		case ui.PointerRelease, ui.PointerCancel:
			index = -1
		}
	})
}

// Pick the closest handle on tiny layers where the hit areas overlap.
func resizeCorner(r image.Rectangle, p image.Point, radius int) image.Point {
	axis := func(v, lo, hi int) int {
		a, b := math.Abs(float64(v-lo)), math.Abs(float64(v-hi))
		if min(a, b) > float64(radius) {
			return 0
		}
		if a < b {
			return -1
		}
		return 1
	}
	x, y := axis(p.X, r.Min.X, r.Max.X), axis(p.Y, r.Min.Y, r.Max.Y)
	if x == 0 || y == 0 {
		return image.Point{}
	}
	return image.Pt(x, y)
}

func resizeEdge(pos, size, delta, side int, snap bool) (int, int) {
	if delta == 0 {
		return pos, size
	}
	end := pos + size
	if side < 0 {
		next := min(end-1, snapCoord(pos+delta, 0, snap))
		return next, end - next
	}
	return pos, max(1, snapCoord(end+delta, 0, snap)-pos)
}
