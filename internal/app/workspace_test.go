package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func workspaceTester(t *testing.T) (*dashboard, *ui.Tester) {
	t.Helper()
	cfg := prefs.Settings{Brightness: 90, Language: 1}
	m := sensors.EmptySample(time.Now())
	m.Source = "Windows · WDDM + PawnIO"
	r := render.New()
	d := newDashboard(cfg, status{Sample: m, Preview: r.Render(m, 0)})
	d.loadLibrary(filepath.Join(t.TempDir(), "profiles.json"))
	d.change = func(c prefs.Settings) {
		if !c.Valid() {
			t.Errorf("invalid settings %+v", c)
		}
	}
	d.request = func(a action) { t.Fatalf("unexpected device action %d", a) }
	d.hide = func() {}
	tt := ui.NewTester(d.view, windowW, windowH)
	tt.Advance(time.Second)
	return d, tt
}

func TestWorkspaceAtMinimumSize(t *testing.T) {
	d, tt := workspaceTester(t)
	tt.Resize(minWindowW, minWindowH)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 140})
	check := func(names ...string) {
		t.Helper()
		tt.Advance(time.Second)
		for _, name := range names {
			b, ok := tt.Find(name)
			if !ok || b.H <= 0 || b.W <= 0 || b.X < 0 || b.Y < 0 || b.Y+b.H > minWindowH || b.X+b.W > minWindowW {
				t.Errorf("%s off screen %+v", name, b)
			}
		}
	}
	check("画面亮度", "输出方向", "检测设备", "收起到托盘", "转为可编辑图层", "设备端口")
	press(t, tt, "媒体")
	check("选择图片或视频", "画面亮度", "检测设备")
	press(t, tt, "图层")
	press(t, tt, "数据")
	check("复制", "删除", "撤销", "吸附", "图层 · 1", "画面亮度", "收起到托盘")
	captureSettings(t, tt, "layers-small")
	press(t, tt, "传感器")
	press(t, tt, "内存")
	check("内存最高温度", "画面亮度")
	if d.sensorScroll.Y() == 0 {
		t.Fatal("sensor jump failed")
	}
	press(t, tt, "系统")
	press(t, tt, "日志与许可")
	check("开源许可与第三方声明", "收起到托盘")
	press(t, tt, "语言与外观")
	check("English")
	press(t, tt, "English")
	defer setLanguage(1)
	check("Dials", "Settings", "Port", "Hide to tray")
	press(t, tt, "Dials")
	check("Undo", "Save profile", "Snap", "New canvas", "Port", "Brightness")
	captureSettings(t, tt, "layers-small-en")
}

func TestCanvasHistoryAndInput(t *testing.T) {
	d, tt := workspaceTester(t)
	press(t, tt, "图层")
	press(t, tt, "文字")
	e := d.layers
	original := e.canvas.Peek()
	b, _ := tt.Find("正向预览")
	point := func(x, y float32) ui.Point { return ui.Point{X: b.X + x*b.W/480, Y: b.Y + y*b.H/480} }
	tt.Drag(point(400, 275), point(430, 300))
	tt.Advance(time.Second)
	resized := e.canvas.Peek()
	if l := resized.Items[0]; l.W != 350 || l.H != 95 || l.X != 80 || l.Y != 205 {
		t.Fatal("resize", l)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Advance(time.Second)
	if !e.canvas.Peek().Equal(original) {
		t.Fatal("drag not undone as one step", e.canvas.Peek())
	}
	tt.Key(ui.Cmd, ui.KeyY)
	tt.Advance(time.Second)
	if !e.canvas.Peek().Equal(resized) {
		t.Fatal("redo failed")
	}
	tt.ClickAt(point(240, 240))
	tt.Key(ui.Shift, ui.KeyRight)
	tt.Key(0, ui.KeyUp)
	tt.Advance(time.Second)
	if l := e.canvas.Peek().Items[0]; l.X != 90 || l.Y != 204 {
		t.Fatal("key nudge", l)
	}
	press(t, tt, "X数值")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("112")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if e.canvas.Peek().Items[0].X != 112 {
		t.Fatal("precise position", e.canvas.Peek())
	}
	press(t, tt, "删除")
	press(t, tt, "撤销")
	if e.canvas.Peek().Items[0].X != 112 || e.selected.Peek() != 0 {
		t.Fatal("lost deleted layer")
	}
	press(t, tt, "复制")
	if len(e.redo) > 0 || len(e.canvas.Peek().Items) != 2 {
		t.Fatal("stale redo history")
	}
	press(t, tt, "下移")
	press(t, tt, "撤销")
	if e.selected.Peek() != 1 {
		t.Fatal("wrong selection after undo")
	}
	press(t, tt, "隐藏")
	if !e.canvas.Peek().Items[1].Hidden {
		t.Fatal("visibility")
	}
	press(t, tt, "撤销")
	if e.canvas.Peek().Items[1].Hidden {
		t.Fatal("undo visibility")
	}
	for i := range 70 {
		e.change(0, func(l *prefs.Layer) { l.X = i })
	}
	if len(e.undo) != 40 || !e.canvas.Peek().Valid() || original.Items[0].X != 80 {
		t.Fatal("history cap or mutated snapshot")
	}
}

func TestQuickSaveAndFilter(t *testing.T) {
	d, tt := workspaceTester(t)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Advance(time.Second)
	captureSettings(t, tt, "quick-save")
	if !tt.Focused("方案名称") {
		t.Fatal("name not focused", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Morning")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	list, err := prefs.ReadLibrary(d.libraryPath)
	if err != nil || len(list) != 1 || list[0].Name != "Morning" || !list[0].Matches(d.config()) || d.tab.Peek() != builtinsTab {
		t.Fatal(list, err)
	}
	press(t, tt, "保存方案")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("morning")
	press(t, tt, "另存为")
	if !tt.HasText("名称已存在") || len(d.profiles.Peek()) != 1 {
		t.Fatal(tt.Texts())
	}
	press(t, tt, "取消")
	press(t, tt, "我的方案")
	press(t, tt, "搜索方案")
	tt.Type("zzz")
	tt.Advance(time.Second)
	press(t, tt, "清空搜索")
	if !tt.HasText("Morning") {
		t.Fatal(tt.Texts())
	}
}

func TestMediaDropAndOfflineRecovery(t *testing.T) {
	d, tt := workspaceTester(t)
	press(t, tt, "媒体")
	point := ui.Point{X: windowW - 170, Y: 200}
	file := filepath.Join(t.TempDir(), "SAMPLE.PNG")
	for _, files := range [][]string{{file, file}, {file + ".exe"}, {"https://example.org/video.mp4"}} {
		tt.DropFiles(point, files...)
		tt.Advance(time.Second)
		if d.candidate.Peek() != nil || d.notice.Peek() == "" {
			t.Fatal("invalid drop", files)
		}
		d.notice.Set("")
	}
	if !tt.DropFiles(point, file) {
		t.Fatal("drop missing")
	}
	tt.Advance(time.Second)
	if p := d.candidate.Peek(); p == nil || p.Media.File != file || d.theme.Peek() != prefs.Dual {
		t.Fatal("drop bypassed first frame", p)
	}
	press(t, tt, "取消")
	if d.candidate.Peek() != nil {
		t.Fatal("cancel failed")
	}
	d.notice.Set("保存成功")
	d.info.Set(status{PanelError: "未检测到兼容屏幕", Waiting: true})
	tt.Advance(time.Second)
	if !strings.Contains(d.message(), "USB") || !tt.HasText("取消连接") {
		t.Fatal(tt.Texts())
	}
	d.info.Set(status{PanelError: "未检测到兼容屏幕"})
	var actions []action
	d.request = func(a action) { actions = append(actions, a) }
	tt.Advance(time.Second)
	press(t, tt, "检测设备")
	if len(actions) != 1 || actions[0] != rescan {
		t.Fatal("unexpected connect request", actions)
	}
}

func TestProfileAndLayerNavigation(t *testing.T) {
	d, tt := workspaceTester(t)
	r := render.New()
	m := sensors.Sample{Time: time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC), CPU: 27, GPU: 43, Memory: 32, CPUTemp: 44, GPUTemp: 52, CPUWatts: 54, Source: "Argus", RAMUsed: 10240, RAMTotal: 32768, VRAMUsed: 3072, VRAMTotal: 16384}
	refresh := func() {
		d.update(status{Sample: m, Port: "COM7", Live: true, Preview: r.Compose(m, d.config(), nil)})
		tt.Advance(time.Second)
	}
	for i, name := range []string{"桌面时钟", "性能监测"} {
		d.theme.Set([]int{prefs.Clock, prefs.Overview}[i])
		d.palette.Set([]int{1, 0}[i])
		refresh()
		if !d.saveAs(name) {
			t.Fatal(d.notice.Peek())
		}
	}
	press(t, tt, "我的方案")
	tt.Advance(5 * time.Second)
	captureSettings(t, tt, "profiles")
	press(t, tt, "系统")
	press(t, tt, "表盘")
	if d.tab.Peek() != profilesTab {
		t.Fatal("lost the previous design tab")
	}
	press(t, tt, "图层")
	press(t, tt, "转为可编辑图层")
	refresh()
	if d.theme.Peek() != prefs.Layers || !d.config().Canvas.Valid() {
		t.Fatal("invalid template")
	}
	tt.Resize(1180, 840)
	tt.Advance(time.Second)
	press(t, tt, "12  CPU 功耗")
	if d.layers.selected.Peek() != 11 {
		t.Fatal("wrong item at top of stack")
	}
	refresh()
	captureSettings(t, tt, "canvas")
}

func TestDismissSetupWithoutChangingPreferences(t *testing.T) {
	d, tt := workspaceTester(t)
	before := d.config()
	d.guide.show()
	tt.Advance(time.Second)
	press(t, tt, "稍后设置")
	if d.guide.open.Peek() || before != d.config() || d.tab.Peek() != builtinsTab {
		t.Fatal("deferring setup changed settings or navigation")
	}
}

func TestAssetSearchByFileAndName(t *testing.T) {
	d, tt := workspaceTester(t)
	d.hasDecoder.Set(true)
	d.assets.Set([]prefs.Asset{{Name: "Sunset", File: "dawn.png"}, {Name: "Forest", File: "background.gif"}, {Name: "City", File: "lights.jpg"}})
	press(t, tt, "媒体")
	press(t, tt, "查看素材库")
	tt.Advance(time.Second)
	press(t, tt, "搜索素材或文件名")
	tt.Type("GIF")
	tt.Advance(time.Second)
	if !tt.HasText("Forest") || tt.HasText("Sunset") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("city")
	tt.Advance(time.Second)
	if !tt.HasText("City") || tt.HasText("Forest") {
		t.Fatal(tt.Texts())
	}
}
