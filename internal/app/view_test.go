package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestDashboard(t *testing.T) {
	r := render.New()
	m := sensors.Sample{CPU: 12, GPU: 45, CPUTemp: 47, GPUTemp: 53, Memory: 28, Time: time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC), Source: "Argus"}
	cfg := prefs.Settings{Rotation: 270, Brightness: 100}
	port := "COM3"
	d := newDashboard(cfg, status{Sample: m, Preview: render.PrepareFrame(r.Render(m, 0), 0, cfg.Brightness), Port: port})
	d.hide = func() {}
	var requests int
	d.request = func(a action) {
		if a != toggleLive {
			t.Errorf("unexpected action %d", a)
		}
		requests++
	}
	d.change = func(c prefs.Settings) { cfg = c }
	tt := ui.NewTester(d.view, windowW, windowH)
	tt.Advance(time.Second)
	saveScreenshot(t, tt, os.Getenv("TJF_PREVIEW"))
	if requests != 0 {
		t.Fatal("unexpected hardware request on startup")
	}
	if err := tt.Click("数字时钟"); err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != 1 {
		t.Fatal(cfg)
	}
	if err := tt.Click("开始推屏"); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatal("wrong number of requests")
	}
}

func TestSettingsPages(t *testing.T) {
	r := render.New()
	cfg := prefs.Settings{Brightness: 100, Rotation: 270}
	m := sensors.Sample{Time: time.Now(), Source: "Argus", Adapter: "NVIDIA GeForce RTX 5070 Ti", TemperatureSource: "Argus", Processor: "AMD Ryzen 7 9800X3D 8-Core Processor", CPUMHz: 4780, CPUWatts: 36, GPUWatts: 55, VRAMUsed: 2050, VRAMTotal: 16384, RAMUsed: 12288, RAMTotal: 32768, RAMTemp: 36, UptimeMinutes: 734, CPU: 14, GPU: 32, CPUTemp: 43, GPUTemp: 51, Memory: 38}
	d := newDashboard(cfg, status{Port: "COM3", Ports: "COM3\nCOM7", Preview: r.Render(m, 0), Sample: m})
	d.change = func(c prefs.Settings) { cfg = c }
	d.request = func(a action) { t.Fatal("hardware action", a) }
	tt := ui.NewTester(d.view, windowW, windowH)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s %v %q", name, err, tt.Texts())
		}
	}
	for i, name := range []string{"媒体", "传感器", "系统", "表盘"} {
		if i == 0 {
			d.media.Set("sample.png")
			d.theme.Set(prefs.Custom)
		}
		if i == 3 {
			d.theme.Set(prefs.Dual)
		}
		click(name)
		tt.Advance(300 * time.Millisecond)
		if tt.HasText("屏幕预览") != (name != "系统") {
			t.Fatalf("unexpected preview visibility on %s", name)
		}
		if path := os.Getenv("TJF_PAGES"); path != "" {
			saveScreenshot(t, tt, filepath.Join(path, name+".png"))
		}
		click([]string{"完整显示", "2 秒", "高清", "日落"}[i])
	}
	if cfg.Media.Fit != 1 || cfg.Sensors.Interval != 1 || cfg.Quality != 2 || cfg.Style.Palette != 2 {
		t.Fatal(cfg)
	}
	if d.login.Peek() {
		t.Fatal("unexpected autostart")
	}
}

func saveScreenshot(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	if path == "" {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestFollowWindowsAndResize(t *testing.T) {
	r := render.New()
	m := sensors.Sample{CPU: 12, GPU: 45, CPUTemp: 47, GPUTemp: 53, Memory: 28, Time: time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC), Source: "Argus"}
	d := newDashboard(prefs.Settings{Rotation: 270, Brightness: 100}, status{Port: "COM3", Sample: m, Preview: r.Render(m, 0)})
	d.hide = func() {}
	d.request = func(action) { t.Fatal("unexpected device access") }
	d.change = func(prefs.Settings) { t.Fatal("unexpected settings change") }
	tt := ui.NewTester(d.view, windowW, windowH)
	tt.Advance(time.Second)
	light := tt.Image().At(12, 12)
	tt.SetDark(true)
	tt.Advance(time.Second)
	if light == tt.Image().At(12, 12) {
		t.Fatal("system theme change ignored")
	}
	saveScreenshot(t, tt, os.Getenv("TJF_DARK"))
	for _, wh := range [][2]float32{{minWindowW, minWindowH}, {924, 612}, {windowW, windowH}, {1600, 950}} {
		w, h := wh[0], wh[1]
		tt.Resize(w, h)
		tt.Advance(time.Second)
		if w == minWindowW {
			saveScreenshot(t, tt, os.Getenv("TJF_SMALL"))
		}
		for _, name := range []string{"开始推屏", "收起到托盘", "设备端口", "数字时钟", "正向预览", "导出主题", "实时监测"} {
			b, ok := tt.Find(name)
			if !ok || b.X < 0 || b.Y < 0 || b.X+b.W > w || b.Y+b.H > h || b.W <= 0 || b.H <= 0 {
				t.Errorf("window %v %s: %+v", wh, name, b)
			}
			if name == "正向预览" && (b.H != b.W || b.W < 230 || b.W > 480) {
				t.Errorf("window %v preview %+v", wh, b)
			}
		}
		tt.SetDark(false)
	}
}

func TestMonitorSourceWraps(t *testing.T) {
	m := sensors.Sample{CPU: 7, GPU: 7, CPUTemp: 40, GPUTemp: 49, Memory: 47, Time: time.Date(2026, 12, 22, 2, 56, 57, 0, time.UTC), Source: "Windows + NVML"}
	d := newDashboard(prefs.Settings{Rotation: 270, Brightness: 100}, status{Port: "COM3", Sample: m, Preview: render.New().Render(m, 0)})
	d.hide = func() {}
	tt := ui.NewTester(d.view, 1418, 1015)
	tt.Advance(time.Second)
	wide, ok := tt.Find(m.Source)
	if !ok {
		t.Fatal("missing monitor source")
	}
	tt.Resize(minWindowW, minWindowH)
	tt.Advance(time.Second)
	title, _ := tt.Find("实时监测")
	narrow, ok := tt.Find(m.Source)
	if !ok || narrow.Y < title.Y+title.H || narrow.W < wide.W {
		t.Fatalf("source should move below the title without shrinking: wide=%v narrow=%v", wide, narrow)
	}

	m.Source = "Windows · WDDM + PawnIO"
	d.info.Set(status{Port: "COM3", Sample: m})
	tt.Advance(time.Second)
	long, ok := tt.Find(m.Source)
	cpu, _ := tt.Find("CPU 温度")
	if !ok || long.H <= narrow.H || long.Y+long.H > cpu.Y {
		t.Fatalf("long source should wrap above readings: source=%v cpu=%v", long, cpu)
	}
}

func TestDecoderGuidanceAndActivation(t *testing.T) {
	r := render.New()
	m := sensors.EmptySample(time.Now())
	m.CPU, m.Memory = 23, 36
	c := prefs.Settings{Brightness: 100, Rotation: 270}
	d := newDashboard(c, status{Sample: m, Preview: r.Render(m, prefs.Dual)})
	d.change = func(prefs.Settings) {}
	d.hasDecoder.Set(false)
	tt := ui.NewTester(d.view, windowW, windowH)
	if err := tt.Click("媒体"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find("获取 FFmpeg"); !ok {
		t.Fatal(tt.Texts())
	}
	if !tt.HasText("CPU 负载") || !tt.HasText("23%") {
		t.Fatal(tt.Texts())
	}
	if path := os.Getenv("TJF_PAGES"); path != "" {
		saveScreenshot(t, tt, filepath.Join(path, "解码器.png"))
	}
	if err := tt.Click("系统"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Scroll(ui.Point{X: windowW - 100, Y: windowH - 150}, 0, 800)
	tt.Advance(time.Second)
	if err := tt.Click("开源许可与第三方声明"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("MIT License") {
		t.Fatal("missing notices")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
}

func TestMediaErrorControls(t *testing.T) {
	cfg := prefs.Settings{Theme: prefs.Custom, Brightness: 100, Media: prefs.Media{File: "movie.mp4"}}
	d := newDashboard(cfg, status{Port: "COM3", MediaError: "无法启动 FFmpeg：test", Preview: render.New().Base})
	d.change = func(prefs.Settings) {}
	d.hasDecoder.Set(true)
	var requested []action
	d.request = func(a action) { requested = append(requested, a) }
	tt := ui.NewTester(d.view, windowW, windowH)
	if err := tt.Click("媒体"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find("重新检测解码器"); !ok {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("开始推屏"); err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != toggleLive {
		t.Fatal(requested)
	}
}

func TestVideoCacheStatus(t *testing.T) {
	cfg := prefs.Settings{Theme: prefs.Custom, Brightness: 100, Media: prefs.Media{File: "movie.mp4"}}
	d := newDashboard(cfg, status{Preview: render.New().Base})
	d.change = func(prefs.Settings) {}
	d.hasDecoder.Set(true)
	tt := ui.NewTester(d.view, windowW, windowH)
	for state, label := range map[media.CacheState]string{
		media.CacheBuilding:    "正在生成小屏缓存，首次播完后保存。",
		media.CacheReady:       "小屏缓存已就绪，重播时自动复用。",
		media.CacheUnavailable: "小屏缓存不可用，继续播放原视频。",
	} {
		d.info.Set(status{VideoCache: state})
		tt.Advance(time.Second)
		if !tt.HasText(label) {
			t.Fatal(tt.Texts())
		}
	}
}
