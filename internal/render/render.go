package render

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

var (
	snow  = color.RGBA{239, 248, 250, 255}
	muted = color.RGBA{152, 172, 183, 255}
	mint  = color.RGBA{92, 235, 199, 255}
	lilac = color.RGBA{179, 157, 255, 255}
	track = color.RGBA{41, 52, 64, 255}
)

type Renderer struct {
	layerFont    *layerFont
	MissingFont  bool
	layerScratch *image.RGBA
	Images       map[prefs.Media]*image.RGBA
	fonts        [2]*opentype.Font
	faces        map[int]font.Face

	Base *image.RGBA
}

func New() *Renderer {
	r := &Renderer{faces: make(map[int]font.Face)}
	r.fonts[0], _ = opentype.Parse(goregular.TTF)
	r.fonts[1], _ = opentype.Parse(gobold.TTF)
	r.Base = image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	for y := 0; y < panel.Side; y++ {
		for x := 0; x < panel.Side; x++ {
			a := math.Exp(-float64(x*x+(y-205)*(y-205)) / 42000)
			b := math.Exp(-float64((x-panel.Side)*(x-panel.Side)+(y-190)*(y-190)) / 48000)
			r.Base.SetRGBA(x, y, color.RGBA{uint8(10 + 20*b), uint8(15 + 19*a + 9*b), uint8(23 + 19*a + 29*b), 255})
		}
	}
	return r
}

func (r *Renderer) text(dst *image.RGBA, x, y, size int, label string, c color.RGBA) {
	// Negative sizes select bold. Position is horizontal centre and baseline.
	face := r.faces[size]
	if face == nil {
		f, px := r.fonts[0], size
		if px < 0 {
			f, px = r.fonts[1], -px
		}
		face, _ = opentype.NewFace(f, &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingFull})
		r.faces[size] = face
	}
	drawer := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
	drawer.Dot = fixed.P(x, y)
	drawer.Dot.X -= drawer.MeasureString(label) / 2
	drawer.DrawString(label)
}

func Fill(dst *image.RGBA, x, y, w, h int, c color.RGBA) {
	draw.Draw(dst, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

func Value(n int, unit string) string {
	if n < 0 {
		return "--"
	}
	return fmt.Sprintf("%d%s", n, unit)
}

func (r *Renderer) gauge(dst *image.RGBA, x int, label string, temp, usage int, c color.RGBA) {
	const y = 215
	level, unit := temp, "°"
	if temp < 0 {
		level, unit = usage, "%"
	}

	// A 270 degree dial drawn as 60 radial ticks with antialiased edges.
	for i := 0; i < 60; i++ {
		theta := math.Pi * (0.75 + 1.5*float64(i)/59)
		sn, cs := math.Sincos(theta)
		col := track
		if i*100 < level*60 {
			col = c
		}
		cx, cy := float64(x)+cs*89, y+sn*89
		for py := int(cy) - 11; py <= int(cy)+11; py++ {
			for px := int(cx) - 11; px <= int(cx)+11; px++ {
				dx, dy := float64(px)-cx, float64(py)-cy
				edge := max(math.Abs(dx*cs+dy*sn)-7, math.Abs(dx*sn-dy*cs)-1.9)
				if edge >= 0.5 {
					continue
				}
				t := min(1.0, 0.5-edge)
				bg := dst.RGBAAt(px, py)
				mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t) }
				dst.SetRGBA(px, py, color.RGBA{mix(bg.R, col.R), mix(bg.G, col.G), mix(bg.B, col.B), 255})
			}
		}
	}
	r.text(dst, x, y-28, -22, label, c)
	size := -67
	if level >= 100 || unit == "%" {
		size = -52
	}
	r.text(dst, x, y+36, size, Value(level, unit), snow)
	if temp >= 0 {
		r.text(dst, x, y+86, -24, Value(usage, "%"), snow)
		r.text(dst, x, y+110, 14, "LOAD", muted)
	} else {
		r.text(dst, x, y+95, 16, "LOAD", muted)
	}
}

var palettes = [][2]color.RGBA{
	{mint, lilac},
	{{82, 191, 255, 255}, {255, 175, 91, 255}},
	{{255, 134, 160, 255}, {255, 211, 108, 255}},
	{snow, snow},
}

func (r *Renderer) Render(m sensors.Sample, theme int) *image.RGBA {
	return r.Compose(m, prefs.Settings{Theme: theme}, nil)
}

func (r *Renderer) Compose(m sensors.Sample, cfg prefs.Settings, media *image.RGBA) *image.RGBA {
	return r.ComposeInto(nil, m, cfg, media)
}

// The caller owns dst. Keep preview pixels immutable until the UI
// detaches them. Unmodified media is returned by reference.
func (r *Renderer) ComposeInto(dst *image.RGBA, m sensors.Sample, cfg prefs.Settings, media *image.RGBA) *image.RGBA {
	theme := cfg.Theme
	r.MissingFont = false
	if theme != prefs.Layers {
		r.layerFont = nil
		r.layerScratch = nil
	}
	colors := palettes[cfg.Style.Palette]
	clock := "15:04:05"
	if cfg.Style.HideSeconds {
		clock = "15:04"
	}
	if theme == prefs.Custom && media != nil {
		if cfg.Style.Overlay == 0 {
			return media
		}
		if dst == nil {
			dst = image.NewRGBA(media.Bounds())
		}
		copy(dst.Pix, media.Pix)
		y := 0
		if cfg.Style.Placement == 0 {
			y = panel.Side - 82
		}
		draw.Draw(dst, image.Rect(0, y, panel.Side, y+82), image.NewUniform(color.NRGBA{8, 14, 23, 213}), image.Point{}, draw.Over)
		if cfg.Style.Overlay == 1 {
			r.text(dst, 116, y+55, -34, "CPU "+Value(m.CPUTemp, "°"), colors[0])
			r.text(dst, 364, y+55, -34, "GPU "+Value(m.GPUTemp, "°"), colors[1])
		} else if cfg.Style.Overlay == 2 {
			r.text(dst, 240, y+56, -45, m.Time.Format(clock), colors[0])
		} else {
			for i, n := range []int{m.CPU, m.GPU, m.Memory} {
				r.text(dst, 80+160*i, y+51, -23, []string{"CPU ", "GPU ", "RAM "}[i]+Value(n, "%"), []color.RGBA{colors[0], colors[1], snow}[i])
			}
		}
		return dst
	}
	if dst == nil {
		dst = image.NewRGBA(r.Base.Bounds())
	}
	copy(dst.Pix, r.Base.Pix)
	switch theme {
	case prefs.Layers:
		r.drawLayers(dst, m, cfg)
	case prefs.Overview:
		r.overview(dst, m, colors, clock)
	case prefs.Stripes:
		r.stripes(dst, m, colors, clock)
	case prefs.Clock:
		r.text(dst, 240, 87, -22, strings.ToUpper(m.Time.Format("Mon  02  Jan  2006")), colors[0])
		r.text(dst, 237, 222, -128, m.Time.Format("15:04"), snow)
		Fill(dst, 42, 270, 396, 2, track)
		if !cfg.Style.HideSeconds {
			Fill(dst, 42, 270, 396*(m.Time.Second()+1)/60, 2, colors[0])
		}
		for i, v := range []int{m.CPUTemp, m.GPUTemp, m.Memory} {
			x := 96 + i*144
			r.text(dst, x, 343, 21, []string{"CPU", "GPU", "RAM"}[i], muted)
			unit := []string{"°", "°", "%"}[i]
			if v < 0 {
				v = []int{m.CPU, m.GPU, m.Memory}[i]
				unit = "%"
			}
			r.text(dst, x, 401, -43, Value(v, unit), snow)
		}
	default:
		r.text(dst, 240, 70, -36, m.Time.Format(clock), snow)
		Fill(dst, 44, 56, 80, 2, track)
		Fill(dst, 356, 56, 80, 2, track)
		r.gauge(dst, 126, "CPU", m.CPUTemp, m.CPU, colors[0])
		if m.GPUTemp < 0 && m.GPU < 0 {
			r.gauge(dst, 354, "RAM", -1, m.Memory, colors[1])
		} else {
			r.gauge(dst, 354, "GPU", m.GPUTemp, m.GPU, colors[1])
		}
		r.text(dst, 79, 406, -19, "RAM", muted)
		r.text(dst, 406, 406, -22, Value(m.Memory, "%"), snow)
		for i := 0; i < 30; i++ {
			c := track
			if i*100 < m.Memory*30 {
				c = snow
			}
			Fill(dst, 124+8*i, 390, 5, 17, c)
		}
	}
	return dst
}

// Only alter output pixels. No permanent panel brightness or rotation command.
func PrepareFrame(src *image.RGBA, rotation, brightness int) *image.RGBA {
	return Transform(nil, src, rotation, brightness)
}

func Transform(dst, src *image.RGBA, rotation, brightness int) *image.RGBA {
	if src.Bounds() != image.Rect(0, 0, panel.Side, panel.Side) {
		src = media.FitImage(src, 0)
	}
	if rotation == 0 && brightness == 100 {
		return src
	}
	if dst == nil {
		dst = image.NewRGBA(src.Bounds())
	}
	var table [256]uint8
	for i := range table {
		table[i] = uint8(i * max(0, min(100, brightness)) / 100)
	}
	// Walk the input in row order. Resolve rotation once per frame, including
	// the stride of sub-images. Only the unrotated preview may alias src.
	const last = panel.Side - 1
	start, stepX, stepY := 0, 4, dst.Stride
	switch rotation {
	case 90:
		start, stepX, stepY = last*4, dst.Stride, -4
	case 180:
		start, stepX, stepY = last*(dst.Stride+4), -4, -dst.Stride
	case 270:
		start, stepX, stepY = last*dst.Stride, -dst.Stride, 4
	}
	for y := range panel.Side {
		row := src.Pix[y*src.Stride:][:panel.Side*4]
		j := start + y*stepY
		if brightness == 100 {
			for i := 0; i < len(row); i += 4 {
				rgb := binary.LittleEndian.Uint32(row[i:])
				binary.LittleEndian.PutUint32(dst.Pix[j:], rgb|0xff000000)
				j += stepX
			}
			continue
		}
		for i := 0; i < len(row); i += 4 {
			p := dst.Pix[j:][:4]
			p[0], p[1], p[2], p[3] = table[row[i]], table[row[i+1]], table[row[i+2]], 255
			j += stepX
		}
	}
	return dst
}
