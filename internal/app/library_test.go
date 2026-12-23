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

func TestLibraryAndMediaExclusion(t *testing.T) {
	m := sensors.Sample{Time: time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC), CPU: 27, GPU: 43, Memory: 32, CPUTemp: 44, GPUTemp: 52, Source: "Argus", RAMUsed: 10240, RAMTotal: 32768, VRAMUsed: 3072, VRAMTotal: 16384}
	r := render.New()
	cfg := prefs.Settings{Brightness: 100, Rotation: 270, Preferred: "COM7", Media: prefs.Media{File: "example.png"}, Style: prefs.Style{Overlay: 1}}
	d := newDashboard(cfg, status{Sample: m, Preview: r.Render(m, 0), Port: "COM7", Live: true})
	path := filepath.Join(t.TempDir(), "profiles.json")
	d.loadLibrary(path)
	d.request = func(a action) { t.Fatal(a) }
	d.change = func(c prefs.Settings) { cfg = c }
	tt := ui.NewTester(d.view, windowW, windowH)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(name, err, tt.Texts())
		}
		tt.Advance(200 * time.Millisecond)
	}
	capture := func(name string) {
		if folder := os.Getenv("TJF_PAGES"); folder != "" {
			saveScreenshot(t, tt, filepath.Join(folder, name+".png"))
		}
	}
	click("性能方格")
	if cfg.Theme != prefs.Overview {
		t.Fatal(cfg)
	}
	d.update(status{Sample: m, Preview: r.Compose(m, cfg, nil), Port: "COM7", Live: true})
	tt.Advance(time.Second)
	capture("方格")
	click("媒体")
	if tt.HasText("叠加内容") || tt.HasText("完整显示") || cfg.Theme != prefs.Overview {
		t.Fatal("media controls exposed over a built-in", cfg, tt.Texts())
	}
	capture("互斥")
	click("恢复上次媒体")
	accept := func() {
		t.Helper()
		if d.candidate.Peek() == nil || cfg.Theme == prefs.Custom {
			t.Fatal("media activated before its first frame")
		}
		d.update(status{tried: d.candidate.Peek(), Sample: m, Preview: r.Base, Port: "COM7", Live: true})
		tt.Advance(time.Second)
	}
	accept()
	if !tt.HasText("信息叠加") || cfg.Theme != prefs.Custom {
		t.Fatal("media not restored")
	}
	click("我的方案")
	d.profileName.Set("相册")
	tt.Advance(time.Second)
	click("另存为")
	click("内置表盘")
	click("负载条")
	d.update(status{Sample: m, Preview: r.Compose(m, cfg, nil), Port: "COM7", Live: true})
	tt.Advance(time.Second)
	capture("负载条")
	click("我的方案")
	d.profileName.Set("工作模式")
	tt.Advance(time.Second)
	click("另存为")
	capture("我的方案")
	list, err := prefs.ReadLibrary(path)
	if err != nil || len(list) != 2 || list[0].Theme != prefs.Stripes || list[0].Media.File != "" || list[1].Media.File != "example.png" {
		t.Fatal(list, err)
	}
	click("更新")
	click("确认更新")
	click("删除")
	click("确认删除")
	click("应用")
	accept()
	if cfg.Theme != prefs.Custom || cfg.Media.File != "example.png" || cfg.Style.Overlay != 1 || cfg.Preferred != "COM7" || cfg.Rotation != 270 {
		t.Fatal(cfg)
	}
	if rows, err := prefs.ReadLibrary(path); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
}
