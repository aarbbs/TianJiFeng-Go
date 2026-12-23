package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/deviceart"
	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
)

func TestShareLayers(t *testing.T) {
	l := prefs.NewLayer(prefs.MediaLayer)
	l.File = "secret-path.jpg"
	cfg := prefs.Settings{Preferred: "COM9", Theme: prefs.Layers, Brightness: 70, Canvas: &prefs.Canvas{Version: 1, Items: []prefs.Layer{l, prefs.NewLayer(prefs.TextLayer)}}}
	data, err := marshalTheme(cfg)
	if err != nil || bytes.Contains(data, []byte(l.File)) || bytes.Contains(data, []byte("COM9")) || cfg.Canvas.Items[0] != l {
		t.Fatal(string(data), err)
	}
	current := prefs.Settings{Preferred: "COM7", RunAsAdmin: true, Brightness: 100}
	out, err := applyTheme(data, current)
	if err != nil || out.Canvas.Items[0].File != "" || out.Preferred != "COM7" || !out.RunAsAdmin || out.Brightness != 100 {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(themeFile{Version: 2, Theme: prefs.Layers, Canvas: cfg.Canvas})
	for _, bad := range [][]byte{raw, append([]byte(`{"Preferred":"COM7",`), data[1:]...), append([]byte(`{"RunAsAdmin":true,`), data[1:]...)} {
		if _, err := applyTheme(bad, current); err == nil {
			t.Fatal("unsafe theme")
		}
	}
}

func TestExperimentalSettings(t *testing.T) {
	d, tt := settingsTester(t, prefs.Settings{Brightness: 100, Language: 1}, false)
	if d.art.enabled.Peek() || tt.HasExactText("仅重启屏幕") {
		t.Fatal("write enabled by default")
	}
	tt.Scroll(ui.Point{X: 850, Y: 765}, 0, 680)
	tt.Advance(time.Second)
	press(t, tt, "启用实验写入")
	press(t, tt, "待机动画")
	if d.art.slot.Peek() != 1 || !tt.HasText("最多帧数") {
		t.Fatal(tt.Texts())
	}
	tt.Scroll(ui.Point{X: 850, Y: 765}, 0, 680)
	tt.Advance(time.Second)
	captureSettings(t, tt, "device-art")
	d.art.enabled.Set(false)
	tt.Advance(time.Second)
	if tt.HasExactText("仅重启屏幕") {
		t.Fatal("write remains enabled")
	}
	var rejected bool
	s := session{engine: newEngine(render.New(), prefs.Settings{}), wanted: true}
	s.runArt(context.Background(), artJob{finish: func(err error) { rejected = err != nil }})
	if !rejected {
		t.Fatal("allowed write when live requested")
	}
}

func TestAssetsAndLayers(t *testing.T) {
	temp := t.TempDir()
	path := filepath.Join(temp, "cover.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(0, 0, 42, 42))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	f.Close()
	frame, err := firstFrame(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	l := prefs.NewLayer(prefs.MediaLayer)
	l.File = path
	c := prefs.Settings{Brightness: 100, Theme: prefs.Layers, Canvas: &prefs.Canvas{Version: 1, Items: []prefs.Layer{l}}}
	s := session{engine: newEngine(render.New(), c), cfg: c, shown: true}
	defer s.stopLayers()
	s.syncLayers(t.Context(), false)
	select {
	case <-s.layers.next:
	case <-time.After(time.Second):
		t.Fatal("no player tick")
	}
	until := time.Now().Add(time.Second)
	for !s.pollLayers() {
		if time.Now().After(until) {
			t.Fatal("no media")
		}
		time.Sleep(time.Millisecond)
	}
	if got := s.renderer.Compose(s.st.Sample, c, nil).RGBAAt(20, 20).R; got != 255 {
		t.Fatal(got)
	}
	d := newDashboard(c, status{Preview: frame})
	d.change = func(prefs.Settings) {}
	library := filepath.Join(temp, "profiles.json")
	d.loadLibrary(library)
	d.loadAssets(library)
	if !d.saveAssets([]prefs.Asset{{Name: "test", File: path, Thumbnail: thumbnail(frame)}}) {
		t.Fatal(d.notice.Peek())
	}
	d.newProfile(false)
	if len(d.profiles.Peek()) != 1 || !refers(d.profiles.Peek()[0], path) {
		t.Fatal("reference")
	}
	d.profileName.Set("Blank")
	d.newProfile(true)
	d.search.Set("bla")
	if list := d.profileList(); len(list) != 1 || list[0].Name != "Blank" {
		t.Fatal(list)
	}
	d.tab.Set(mediaTab)
	tt := ui.NewTester(d.view, windowW, windowH)
	press(t, tt, "移除")
	press(t, tt, "确认删除")
	if len(d.assets.Peek()) != 0 || missingFile(path) {
		t.Fatal("unexpected file deletion")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !profileMissing(d.profiles.Peek()[1]) {
		t.Fatal("missing media")
	}
	s.syncLayers(t.Context(), true)
	if len(s.layers.players) != 0 || s.layers.next != nil {
		t.Fatal("retained decoder")
	}
}

func TestArtClipPreview(t *testing.T) {
	if media.DecoderPath() == "" {
		t.Skip("requires FFmpeg")
	}
	path := filepath.Join(t.TempDir(), "blue.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, render.New().Base); err != nil {
		t.Fatal(err)
	}
	f.Close()
	clip, err := deviceart.Prepare(t.Context(), deviceart.Options{Slot: deviceart.Startup, File: path, Frames: 1})
	if err != nil {
		t.Fatal(err)
	}
	d, tt := settingsTester(t, prefs.Settings{Brightness: 100, Language: 1}, false)
	d.art.enabled.Set(true)
	tt.Advance(time.Second)
	d.art.file.Set(path)
	d.art.clip.Set(clip)
	tt.Advance(time.Second)
	if !tt.HasExactText("核对写入") {
		t.Fatal(tt.Texts())
	}
	press(t, tt, "表盘")
	press(t, tt, "系统")
	if d.art.clip.Peek() != clip || d.art.confirm.Peek() {
		t.Fatal("navigation discarded the prepared clip or opened confirmation")
	}
	d.ctx = t.Context()
	d.info.Set(status{Port: "COM7"})
	d.art.jobs = make(chan artJob, 1)
	dev := panel.Device{Port: "COM7", ID: "fixture"}
	d.art.lookup = func(string) (panel.Device, error) { return dev, nil }
	tt.Scroll(ui.Point{X: 850, Y: 765}, 0, 1400)
	tt.Advance(time.Second)
	press(t, tt, "核对写入")
	if !tt.HasText("覆盖开机图") || len(d.art.jobs) != 0 {
		t.Fatal("unconfirmed job")
	}
	press(t, tt, "取消")
	if d.art.confirm.Peek() || len(d.art.jobs) != 0 {
		t.Fatal("cancelled job")
	}
	press(t, tt, "核对写入")
	press(t, tt, "确认执行")
	select {
	case j := <-d.art.jobs:
		if j.clip != clip || j.device != dev || !d.art.writing.Peek() {
			t.Fatal("different target/clip")
		}
		j.progress(deviceart.Requesting)
		j.progress(deviceart.Sending)
		j.progress(deviceart.Restarting)
		j.finish(nil)
		tt.Advance(time.Second)
		if d.art.writing.Peek() || d.art.clip.Peek() != nil {
			t.Fatal("job never finished")
		}
	default:
		t.Fatal("no confirmed job")
	}
	d.art.clip.Set(clip)
	tt.Advance(time.Second)
	d.art.fit.Set(1)
	tt.Advance(time.Second)
	if d.art.clip.Peek() != nil {
		t.Fatal("stale clip after changing transform")
	}
}
