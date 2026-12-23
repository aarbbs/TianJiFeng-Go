package render

import (
	"bytes"
	"image"
	"testing"
	"time"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

func TestLayerCompositing(t *testing.T) {
	r := New()
	a := prefs.NewLayer(prefs.ShapeLayer)
	a.RGB = 0xff0000
	b := a
	b.RGB = 0x0000ff
	b.Opacity = 50
	cfg := prefs.Settings{Theme: prefs.Layers, Canvas: &prefs.Canvas{Version: 1, Items: []prefs.Layer{a, b}}}
	dst := r.Compose(sensors.Sample{}, cfg, nil)
	if got := dst.RGBAAt(200, 240); got.R < 126 || got.R > 129 || got.B != 128 || got.G != 0 || r.layerFont != nil {
		t.Fatal(got)
	}
	cfg.Canvas.Items[1].Hidden = true
	if r.ComposeInto(dst, sensors.Sample{}, cfg, nil) != dst || dst.RGBAAt(200, 240).R != 255 {
		t.Fatal("order")
	}
	cfg.Canvas.Items[0].Hidden = true
	if !bytes.Equal(r.ComposeInto(dst, sensors.Sample{}, cfg, nil).Pix, r.Base.Pix) {
		t.Fatal("not cleared")
	}
}

func TestLayerText(t *testing.T) {
	r := New()
	l := prefs.NewLayer(prefs.TextLayer)
	l.Text = "中文文字"
	l.W = 39
	l.H = 22
	cfg := prefs.Settings{Theme: prefs.Layers, Canvas: &prefs.Canvas{Version: 1, Items: []prefs.Layer{l}}}
	dst := r.Compose(sensors.Sample{}, cfg, nil)
	if bytes.Equal(r.Base.Pix, dst.Pix) || r.layerFont == nil {
		t.Fatal("no text")
	}
	for y := range 480 {
		for x := range 480 {
			if !image.Pt(x, y).In(l.Rect()) && dst.RGBAAt(x, y) != r.Base.RGBAAt(x, y) {
				t.Fatal("text escaped clip")
			}
		}
	}
	r.layerFont = &layerFont{faces: r.layerFont.faces}
	clear(r.layerFont.faces)
	r.ComposeInto(dst, sensors.Sample{}, cfg, nil)
	if !r.MissingFont {
		t.Fatal("silent fallback")
	}
	r.ComposeInto(dst, sensors.Sample{}, prefs.Settings{}, nil)
	if r.layerFont != nil {
		t.Fatal("retained system font")
	}
}
func TestMetricFormats(t *testing.T) {
	l := prefs.NewLayer(prefs.DataLayer)
	for i, want := range []string{"18", "18.0", "18%", "18%"} {
		l.Format = i
		if got := MetricText(l, sensors.Sample{CPU: 18}, false); got != want {
			t.Error(got)
		}
	}
	if MetricText(l, sensors.EmptySample(time.Now()), false) != "--" {
		t.Fatal("missing value")
	}
}
func BenchmarkLayers24(b *testing.B) {
	r := New()
	c := &prefs.Canvas{Version: 1}
	for i := range 24 {
		l := prefs.NewLayer(prefs.TextLayer)
		l.Text = "处理器温度 38°C"
		l.X = 10 + i%2*235
		l.Y = 10 + i/2*39
		l.W = 230
		l.H = 36
		l.Size = 22
		c.Items = append(c.Items, l)
	}
	cfg := prefs.Settings{Canvas: c, Theme: prefs.Layers}
	img := r.Compose(sensors.Sample{}, cfg, nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.ComposeInto(img, sensors.Sample{}, cfg, nil)
	}
}
