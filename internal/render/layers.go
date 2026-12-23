package render

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

type layerFont struct {
	source *opentype.Font
	faces  map[int]font.Face
}

func systemFont() *opentype.Font {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return nil
	}
	for _, name := range []string{"msyh.ttc", "msyh.ttf", "simhei.ttf", "simsun.ttc", "segoeui.ttf"} {
		data, err := os.ReadFile(filepath.Join(root, "Fonts", name))
		if err != nil {
			continue
		}
		col, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		if f, err := col.Font(0); err == nil {
			return f
		}
	}
	return nil
}

func (r *Renderer) layerFace(size int) font.Face {
	if r.layerFont == nil {
		r.layerFont = &layerFont{source: systemFont(), faces: make(map[int]font.Face)}
	}
	cache := r.layerFont
	src := cache.source
	if src == nil {
		src = r.fonts[0]
		r.MissingFont = true
	}
	if f := cache.faces[size]; f != nil {
		return f
	}
	// A face retains rasterizer scratch space. Bound the cache even when
	// scrubbing a size slider on a large design.
	if len(cache.faces) >= 24 {
		for k, v := range cache.faces {
			v.Close()
			delete(cache.faces, k)
			break
		}
	}
	f, _ := opentype.NewFace(src, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	cache.faces[size] = f
	return f
}

func MetricText(l prefs.Layer, m sensors.Sample, hideSeconds bool) string {
	if l.Metric == prefs.MetricClock {
		if hideSeconds {
			return m.Time.Format("15:04")
		}
		return m.Time.Format("15:04:05")
	}
	if l.Metric == prefs.MetricDate {
		return m.Time.Format("2006-01-02")
	}
	values := [...]int{m.CPU, m.GPU, m.Memory, m.CPUTemp, m.GPUTemp, m.CPUWatts, m.GPUWatts, m.CPUMHz, m.GPUMHz, m.GPUFan, m.RAMUsed, m.RAMTotal, m.VRAMUsed, m.VRAMTotal, m.RAMTemp, m.GPUHotspot, m.VRAMTemp, m.BusiestThread, m.RAMCached, m.UptimeMinutes}
	units := [...]string{"%", "%", "%", "°C", "°C", " W", " W", " MHz", " MHz", "%", " MiB", " MiB", " MiB", " MiB", "°C", "°C", "°C", "%", " MiB", " min"}
	if l.Metric < 0 || l.Metric >= len(values) {
		return "--"
	}
	n := values[l.Metric]
	if n < 0 {
		return "--"
	}
	switch l.Format {
	case 1:
		return fmt.Sprintf("%.1f", float64(n))
	case 2:
		return Value(n, "%")
	case 3:
		return Value(n, units[l.Metric])
	}
	return Value(n, "")
}

func (r *Renderer) drawLabel(dst *image.RGBA, l prefs.Layer, text string, c color.NRGBA) {
	if text == "" {
		return
	}
	face := r.layerFace(l.Size)
	text = strings.Map(func(ch rune) rune {
		if _, ok := face.GlyphAdvance(ch); !ok {
			r.MissingFont = true
			return '?'
		}
		return ch
	}, text)
	box := l.Rect()
	dr := font.Drawer{Dst: dst.SubImage(box).(*image.RGBA), Src: image.NewUniform(c), Face: face}
	w := dr.MeasureString(text).Round()
	x := l.X
	if l.Align == 1 {
		x += (l.W - w) / 2
	} else if l.Align == 2 {
		x += l.W - w
	}
	met := face.Metrics()
	dr.Dot = fixed.P(x, l.Y+(l.H+met.Ascent.Ceil()-met.Descent.Ceil())/2)
	origin := dr.Dot
	dr.DrawString(text)
	if l.Bold {
		dr.Dot = origin
		dr.Dot.X += fixed.I(max(1, l.Size/36))
		dr.DrawString(text)
	}
}

func (r *Renderer) shape(dst *image.RGBA, l prefs.Layer, c color.NRGBA) {
	rect := l.Rect()
	paint := image.NewUniform(c)
	switch l.Shape {
	case 0:
		draw.Draw(dst, rect, paint, image.Point{}, draw.Over)
	case 1:
		for y := 0; y < l.H; y++ {
			v := (float64(y)+.5)*2/float64(l.H) - 1
			inset := int(math.Round((1 - math.Sqrt(max(0, 1-v*v))) * float64(l.W) * .5))
			if inset*2 < l.W {
				draw.Draw(dst, image.Rect(l.X+inset, l.Y+y, l.X+l.W-inset, l.Y+y+1), paint, image.Point{}, draw.Over)
			}
		}
	case 2:
		if l.W <= 4 || l.H <= 4 {
			draw.Draw(dst, rect, paint, image.Point{}, draw.Over)
			return
		}
		for _, b := range []image.Rectangle{image.Rect(l.X, l.Y, l.X+l.W, l.Y+2), image.Rect(l.X, l.Y+l.H-2, l.X+l.W, l.Y+l.H), image.Rect(l.X, l.Y+2, l.X+2, l.Y+l.H-2), image.Rect(l.X+l.W-2, l.Y+2, l.X+l.W, l.Y+l.H-2)} {
			draw.Draw(dst, b, paint, image.Point{}, draw.Over)
		}
	}
}

func (r *Renderer) drawLayers(dst *image.RGBA, m sensors.Sample, cfg prefs.Settings) {
	if !cfg.Canvas.HasText() {
		r.layerFont = nil
	}
	if cfg.Canvas == nil {
		return
	}
	for _, l := range cfg.Canvas.Items {
		if l.Hidden || l.Opacity == 0 {
			continue
		}
		c := color.NRGBA{uint8(l.RGB >> 16), uint8(l.RGB >> 8), uint8(l.RGB), uint8((l.Opacity*255 + 50) / 100)}
		switch l.Kind {
		case prefs.TextLayer:
			r.drawLabel(dst, l, l.Text, c)
		case prefs.DataLayer:
			r.drawLabel(dst, l, l.Text+MetricText(l, m, cfg.Style.HideSeconds), c)
		case prefs.ShapeLayer:
			r.shape(dst, l, c)
		case prefs.MediaLayer:
			src := r.Images[l.Media()]
			if src == nil {
				continue
			}
			rect := l.Rect()
			if l.Opacity == 100 {
				xdraw.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Over, nil)
			} else {
				if r.layerScratch == nil {
					r.layerScratch = image.NewRGBA(dst.Bounds())
				}
				xdraw.ApproxBiLinear.Scale(r.layerScratch, rect, src, src.Bounds(), draw.Src, nil)
				draw.DrawMask(dst, rect, r.layerScratch, rect.Min, image.NewUniform(color.Alpha{c.A}), image.Point{}, draw.Over)
			}
		}
	}
}
