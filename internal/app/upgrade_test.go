package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
	"tianjifeng/internal/updates"
)

func TestWindowAndInstallMode(t *testing.T) {
	if mainWindowKey(false) == "" || mainWindowKey(true) != "" {
		t.Fatal("window persistence")
	}
	dir := t.TempDir()
	key := mainWindowKey(false)
	store := prefs.WindowStore[mygo.WindowState]{Path: filepath.Join(dir, "user", "window-state.json")}
	state := mygo.WindowState{X: -1000, Y: 40, Width: 1120, Height: 765, PixelX: -1250, PixelY: 50, PixelWidth: 1400, PixelHeight: 956, Maximized: true}
	for range 2 {
		if err := store.SaveWindowStates(map[string]mygo.WindowState{key: state}); err != nil {
			t.Fatal(err)
		}
		reopened := prefs.WindowStore[mygo.WindowState]{Path: store.Path}
		if got, err := reopened.LoadWindowStates(); err != nil || got[key] != state {
			t.Fatal(got, err)
		}
		state.Maximized = false
		state.Width += 32
		state.PixelWidth += 40
	}
	exe := filepath.Join(dir, "TianJiFeng-Go.exe")
	if installed(exe) {
		t.Fatal("missing file manifest")
	}
	if err := os.WriteFile(filepath.Join(dir, ".mygo-files"), []byte("TianJiFeng-Go.exe\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !installed(exe) || installed(filepath.Join(dir, "TianJiFeng-Go_0.5.0_x64.exe")) {
		t.Fatal("standalone update guard")
	}
}

func TestEnglishAppearance(t *testing.T) {
	prev := updates.Repository
	defer func() { updates.Repository = prev }()
	updates.Repository = "example/test"
	defer setLanguage(1)
	m := sensors.EmptySample(time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC))
	m.CPU, m.GPU, m.Memory, m.CPUTemp, m.GPUTemp, m.Source = 12, 45, 28, 47, 53, "PawnIO"
	cfg := prefs.Settings{Brightness: 100, Language: 2}
	d := newDashboard(cfg, status{Sample: m, Preview: render.New().Render(m, 0)})
	d.change = func(c prefs.Settings) { cfg = c }
	d.tab.Set(systemTab)
	tt := ui.NewTester(d.view, windowW, windowH)
	tt.Advance(time.Second)
	if !tt.HasText("Language & appearance") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if cfg.Appearance != 2 || cfg.Preferred != "" {
		t.Fatal(cfg)
	}
	if path := os.Getenv("TJF_PAGES"); path != "" {
		saveScreenshot(t, tt, filepath.Join(path, "english.png"))
	}
	if err := tt.Click("中文"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("语言与外观") || !tt.HasText("尚未检查") || cfg.Language != 1 || cfg.Appearance != 2 || cfg.Preferred != "" {
		t.Fatal(cfg, tt.Texts())
	}
}

func TestUpdatesAndSensors(t *testing.T) {
	prev := updates.Repository
	defer func() { updates.Repository = prev }()
	updates.Repository = "example/test"
	m := sensors.EmptySample(time.Now())
	cfg := prefs.Settings{Brightness: 100, Sensors: prefs.Sensors{Source: prefs.PawnIO}}
	d := newDashboard(cfg, status{Sample: m, Preview: render.New().Render(m, 0)})
	d.guide.elevated = false
	d.guide.inspect = func() sensors.KernelSupport { return sensors.KernelSupport{Supported: true} }
	d.change = func(c prefs.Settings) { cfg = c }
	tt := ui.NewTester(d.view, windowW, windowH)
	tt.Advance(time.Second)
	if !tt.HasText("采集权限设置") || !tt.HasText("跳过且不再提示") {
		t.Fatal(tt.Texts())
	}
	if path := os.Getenv("TJF_PAGES"); path != "" {
		saveScreenshot(t, tt, filepath.Join(path, "kernel.png"))
	}
	press(t, tt, "去传感器页")
	if !tt.HasText("CPU 内核传感器") || d.guide.open.Peek() {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("系统"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("自动检查更新") {
		t.Fatal(tt.Texts())
	}
	d.updates.auto.Set(false)
	tt.Advance(time.Second)
	if !cfg.DisableUpdateChecks {
		t.Fatal("update preference")
	}
	d.updates.signed = &mygo.Update{}
	d.updates.release.Set(updates.Release{Version: "1.0.0", Notes: "测试内容"})
	tt.Advance(time.Second)
	if err := tt.Click("查看更新内容"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("验证并重启更新") || !tt.HasText("测试内容") {
		t.Fatal(tt.Texts())
	}
	if path := os.Getenv("TJF_PAGES"); path != "" {
		saveScreenshot(t, tt, filepath.Join(path, "update.png"))
	}
}
