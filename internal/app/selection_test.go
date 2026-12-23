package app

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestLiveSessionAfterBadSelection(t *testing.T) {
	cfg := prefs.Settings{Theme: prefs.Overview, Brightness: 100}
	e := newEngine(render.New(), cfg)
	e.log.dir = ""
	e.scan = func() ([]panel.Device, error) { return []panel.Device{{Port: "COM3", ID: "test"}}, nil }
	e.open = func(string) (io.WriteCloser, error) { return new(mockPanel), nil }
	ctx, cancel := context.WithCancel(t.Context())
	updates := make(chan status, 1)
	e.post = func(st status) {
		select {
		case updates <- st:
		case <-ctx.Done():
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); e.run(ctx) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("session did not exit")
		}
	}()
	until := func(match func(status) bool) status {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case st := <-updates:
				if match(st) {
					return st
				}
			case <-timeout:
				t.Fatal("session timed out")
			}
		}
	}
	until(func(st status) bool { return st.Live })
	path := filepath.Join(t.TempDir(), "missing.png")
	p := prefs.Profile{Theme: prefs.Custom, Media: prefs.Media{File: path}}
	e.changes <- displayRequest{cfg, &p}
	failed := until(func(st status) bool { return st.tried == &p })
	if failed.trialError == "" || !failed.Live || failed.Preview == e.renderer.Base {
		t.Fatal("lost live dial")
	}
	for _, live := range []bool{false, true} {
		e.actions <- toggleLive
		st := until(func(st status) bool { return st.Completed })
		if st.Live != live || st.Waiting || st.trialError == "" {
			t.Fatal("failed selection blocked stop/start or lost retry")
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, e.renderer.Base); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	repaired := p
	e.changes <- displayRequest{cfg, &repaired}
	st := until(func(st status) bool { return st.tried == &repaired })
	if !st.Live || st.trialError != "" || !bytes.Equal(st.Preview.Pix, e.renderer.Base.Pix) {
		t.Fatal("repaired media did not replace live dial", st.trialError)
	}
}

func TestFirstFrameCommitsSelection(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "broken.png")
	if err := os.WriteFile(bad, []byte("bad image"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := prefs.Settings{Theme: prefs.Stripes, Brightness: 81, Rotation: 270, Media: prefs.Media{File: "old.png"}}
	r := render.New()
	e := newEngine(r, cfg)
	e.log.dir = ""
	port := new(mockPanel)
	s := session{engine: e, cfg: cfg, shown: true, wanted: true, port: port, polls: make(chan sensors.Request, 1)}
	s.st.Live = true
	s.st.Port = "COM3"
	d := newDashboard(cfg, status{Preview: r.Base, Port: "COM3", Live: true})
	defer s.pending.Stop()
	defer s.media.Stop()
	e.post = d.update
	settingsPath := filepath.Join(dir, "display.json")
	d.change = func(c prefs.Settings) {
		if err := prefs.Save(settingsPath, c); err != nil {
			t.Fatal(err)
		}
		latest(e.changes, displayRequest{c, d.candidate.Peek()})
	}
	tt := ui.NewTester(d.view, windowW, windowH)
	press(t, tt, "媒体")
	apply := func() {
		t.Helper()
		select {
		case req := <-e.changes:
			if !req.Valid() {
				t.Fatal("invalid request")
			}
			s.cfg = s.selectMedia(t.Context(), req)
			s.syncSources(t.Context())
		default:
			t.Fatal("no display request")
		}
	}
	decode := func() {
		t.Helper()
		apply()
		select {
		case f := <-s.pending.Frames:
			s.acceptPending(f)
			s.syncSources(t.Context())
			s.paint(true)
			tt.Advance(time.Second)
		case <-time.After(3 * time.Second):
			t.Fatal("no candidate frame")
		}
	}
	d.chooseFile(bad)
	tt.Advance(time.Second)
	decode()
	if !tt.HasText("图片格式无法识别") || s.cfg != cfg || d.config() != cfg || !s.wanted || port.Len() < 100 || d.previewImage == r.Base || prefs.Restore(settingsPath, prefs.Settings{}) != cfg {
		t.Fatal("failed choice displaced built-in dial", d.config(), tt.Texts())
	}
	captureSettings(t, tt, "media-retry")
	// Repair the file without using the picker. Successful retry promotes the
	// prepared player and the UI acknowledges it without a second decoder.
	var data bytes.Buffer
	if err := png.Encode(&data, r.Base); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	press(t, tt, "重试播放")
	decode()
	apply()
	if s.pending.Active() || s.media.Last == nil || s.cfg.Theme != prefs.Custom || d.config().Media.File != bad || s.cfg != d.config() || prefs.Restore(settingsPath, prefs.Settings{}) != s.cfg {
		t.Fatal("first frame was not committed", s.cfg, d.config())
	}
	last, active := s.media.Last, s.cfg
	missing := prefs.Profile{Name: "missing", Theme: prefs.Custom, Brightness: 25, Style: prefs.Style{Overlay: 2}, Media: prefs.Media{File: bad + ".gif"}}
	d.tryMedia(missing)
	tt.Advance(time.Second)
	port.Reset()
	decode()
	if s.cfg != active || d.config() != active || s.media.Last != last || s.media.Options != active.Media || port.Len() < 100 || s.pending.Active() || !s.media.Active() {
		t.Fatal("missing profile displaced active media")
	}
	press(t, tt, "取消")
	apply()
	if d.mediaError() != "" || s.media.Last != last || s.pending.Active() {
		t.Fatal("cancel failed")
	}
}

func TestSelectionErrorsAndRedetection(t *testing.T) {
	// The UI test only checks detection. It never starts this placeholder.
	t.Setenv("APPDATA", t.TempDir())
	dir, err := media.EnsureTools()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"视频和超大图片需要 FFmpeg，请到媒体页查看", "无法启动 FFmpeg：token unavailable"} {
		cfg := prefs.Settings{Brightness: 100}
		r := render.New()
		d := newDashboard(cfg, status{Port: "COM3", Preview: r.Base})
		d.change = func(prefs.Settings) {}
		d.request = func(a action) {
			if a != toggleLive {
				t.Fatal(a)
			}
		}
		tt := ui.NewTester(d.view, windowW, windowH)
		press(t, tt, "媒体")
		d.chooseFile("clip.mp4")
		first := d.candidate.Peek()
		d.update(status{Port: "COM3", Preview: r.Base, tried: first, trialError: reason})
		tt.Advance(time.Second)
		if !tt.HasText(reason) {
			t.Fatal(tt.Texts())
		}
		press(t, tt, "开始推屏")
		if !d.busy.Peek() {
			t.Fatal("streaming locked after media failure")
		}
		d.update(status{Port: "COM3", Preview: r.Base, tried: first, trialError: reason, Completed: true, Live: true})
		tt.Advance(time.Second)
		press(t, tt, "重新检测解码器")
		second := d.candidate.Peek()
		if second == nil || second == first || second.Media != first.Media || d.mediaError() != "" {
			t.Fatal("retry lost rejected selection")
		}
		d.finishSelection(status{tried: first})
		if d.config() != cfg {
			t.Fatal("stale result accepted")
		}
		d.finishSelection(status{tried: second})
		if d.config().Theme != prefs.Custom || d.config().Media.File != "clip.mp4" {
			t.Fatal("recovery failed")
		}
	}
}
