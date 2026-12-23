package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestLayerEditing(t *testing.T) {
	cfg := prefs.Settings{Brightness: 100, Language: 1}
	r := render.New()
	sample := sensors.EmptySample(time.Now())
	d := newDashboard(cfg, status{Preview: r.Base, Sample: sample})
	d.change = func(c prefs.Settings) { cfg = c }
	d.request = func(action) { t.Fatal("unexpected serial action") }
	tt := ui.NewTester(d.view, windowW, windowH)
	click := func(v string) {
		t.Helper()
		if err := tt.Click(v); err != nil {
			t.Fatal(v, err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
	}
	click("图层")
	if cfg.Theme != prefs.Dual {
		t.Fatal("changed before editing")
	}
	click("文字")
	if cfg.Theme != prefs.Layers || !cfg.Valid() {
		t.Fatal(cfg)
	}
	saved := cfg.Canvas
	d.update(status{Preview: r.Compose(sample, cfg, nil), Sample: sample})
	tt.Advance(time.Second)
	b, ok := tt.Find("正向预览")
	if !ok {
		t.Fatal("no preview")
	}
	p := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	tt.Drag(p, ui.Point{X: p.X + b.W/10, Y: p.Y + b.H/5})
	tt.Advance(time.Second)
	if saved.Items[0].Y != 205 || cfg.Canvas.Items[0].Y < 270 {
		t.Fatal(saved, cfg.Canvas, b)
	}
	if dir := os.Getenv("TJF_PAGES"); dir != "" {
		d.update(status{Preview: r.Compose(sample, cfg, nil), Sample: sample})
		tt.Advance(time.Second)
		saveScreenshot(t, tt, filepath.Join(dir, "layers.png"))
	}
	click("复制")
	if len(cfg.Canvas.Items) != 2 {
		t.Fatal(cfg)
	}
	click("删除")
	click("数据")
	click("装饰")
	if len(cfg.Canvas.Items) != 3 || cfg.Canvas.Items[1].Kind != prefs.DataLayer {
		t.Fatal(cfg.Canvas)
	}
	for range 22 {
		d.addLayer(prefs.NewLayer(prefs.TextLayer))
	}
	tt.Advance(time.Second)
	if len(cfg.Canvas.Items) != 25 {
		t.Fatal("lost layers")
	}
	click("内置表盘")
	click("数字时钟")
	click("转为可编辑图层")
	if len(cfg.Canvas.Items) != 25 {
		t.Fatal("replaced canvas before confirmation")
	}
	click("替换画布")
	if cfg.Theme != prefs.Layers || len(cfg.Canvas.Items) < 4 {
		t.Fatal(cfg.Canvas)
	}
}

func TestLayerPickAndSnap(t *testing.T) {
	c := prefs.Canvas{Version: 1, Items: []prefs.Layer{prefs.NewLayer(prefs.TextLayer), prefs.NewLayer(prefs.DataLayer)}}
	if hitLayer(&c, 240, 240) != 1 || hitLayer(&c, 12, 2) != -1 {
		t.Fatal("hit")
	}
	c.Items[1].Hidden = true
	if hitLayer(&c, 240, 240) != 0 || snapCoord(176, 120, true) != 180 || snapCoord(176, 120, false) != 176 {
		t.Fatal("snap")
	}
}
