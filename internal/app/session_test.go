package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestTrayBuffersAndSampling(t *testing.T) {
	cfg := prefs.Settings{Brightness: 100, Rotation: 90}
	e := newEngine(render.New(), cfg)
	s := session{engine: e, cfg: cfg, shown: true, polls: make(chan sensors.Request, 1)}
	d := newDashboard(cfg, status{Preview: e.renderer.Base})
	e.post = d.update
	s.paint(false)
	d.releasePreview()
	if d.previewImage != nil || d.info.Peek().Preview != nil {
		t.Fatal("UI retained preview")
	}
	spare := image.NewRGBA(e.renderer.Base.Bounds())
	e.recycle(status{Preview: spare, reusable: true})
	s.port = new(mockPanel)
	s.setShown(false)
	s.paint(true)
	if s.hiddenFrame != spare || s.encoder.scratch == nil || d.previewImage != nil {
		t.Fatal("tray did not reuse the detached frame")
	}
	s.syncSources(t.Context())
	if req := <-s.polls; req.Pause || !req.BasicGPU {
		t.Fatal("live dial lost sensor updates")
	}
	s.cfg.Theme = prefs.Overview
	s.syncSources(t.Context())
	if req := <-s.polls; req.Pause || req.BasicGPU {
		t.Fatal("overview needs VRAM even in the tray")
	}
	s.cfg.Theme = prefs.Custom
	s.cfg.Style.Overlay = 2
	s.syncSources(t.Context())
	if !(<-s.polls).Pause {
		t.Fatal("clock overlay polled sensors in tray")
	}
	s.cfg.Style.Overlay = 3
	s.syncSources(t.Context())
	if (<-s.polls).Pause {
		t.Fatal("load overlay lost sensors")
	}
	s.closePort()
	s.syncSources(t.Context())
	if !(<-s.polls).Pause || s.hiddenFrame != nil || s.encoder.scratch != nil {
		t.Fatal("idle tray retained resources")
	}
	s.cfg = cfg
	s.setShown(true)
	s.syncSources(t.Context())
	s.paint(false)
	if (<-s.polls).Pause || d.previewImage == nil {
		t.Fatal("preview did not resume")
	}
	s.inspectingGPU = true
	s.syncSources(t.Context())
	if req := <-s.polls; req.Pause || req.BasicGPU {
		t.Fatal("sensors page did not request advanced readings")
	}
}

func TestDialSwitchReusesFrames(t *testing.T) {
	cfg := prefs.Settings{Brightness: 85}
	e := newEngine(render.New(), cfg)
	s := session{engine: e, cfg: cfg, shown: true}
	var displayed status
	seen := map[*image.RGBA]bool{}
	e.post = func(next status) {
		if next.Preview == displayed.Preview {
			t.Fatal("overwrote displayed frame")
		}
		seen[next.Preview] = true
		e.recycle(displayed)
		displayed = next
	}
	for i := range 400 {
		s.cfg.Theme = [...]int{prefs.Dual, prefs.Clock, prefs.Overview, prefs.Stripes}[i%4]
		s.paint(false)
	}
	if len(seen) != 2 {
		t.Fatalf("used %d preview buffers", len(seen))
	}
}

func TestPreviewOwnership(t *testing.T) {
	cfg := prefs.Settings{Brightness: 100, Theme: prefs.Custom}
	e := newEngine(render.New(), cfg)
	s := session{engine: e, cfg: cfg, shown: true}
	var frame status
	e.post = func(v status) { frame = v }
	s.paint(false)
	if frame.reusable || frame.Preview != e.renderer.Base {
		t.Fatal("placeholder is borrowed")
	}
	s.media.Last = image.NewRGBA(e.renderer.Base.Bounds())
	s.paint(false)
	if frame.reusable || frame.Preview != s.media.Last {
		t.Fatal("raw media is borrowed")
	}
	e.recycle(frame)
	if len(e.recycled) != 0 {
		t.Fatal("media returned to renderer")
	}
	s.media.Options.File = "movie.mp4"
	s.media.Last.Pix[0] = 73
	s.paint(false)
	s.media.Last.Pix[0] = 0
	if !frame.reusable || frame.Preview.Pix[0] != 73 {
		t.Fatal("preview retained the decoder's reusable frame")
	}
	e.recycle(frame)
	s.cfg.Style.Overlay = 2
	s.paint(false)
	first := frame
	s.paint(false)
	if !first.reusable || first.Preview == frame.Preview || first.Preview == s.media.Last {
		t.Fatal("preview overwritten")
	}
	e.recycle(first)
	s.cfg.Brightness = 65
	s.paint(false)
	if frame.Preview != first.Preview || !frame.reusable {
		t.Fatal("owned buffer was not reused")
	}
	for _, value := range s.media.Last.Pix {
		if value != 0 {
			t.Fatal("modified raw media")
		}
	}
}

func TestSessionStartStop(t *testing.T) {
	for _, auto := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		r := render.New()
		cfg := prefs.Settings{Brightness: 85, Style: prefs.Style{Palette: 2}, Sensors: prefs.Sensors{Source: prefs.Native}}
		worker := newEngine(r, cfg)
		worker.log.dir = t.TempDir()
		if !worker.autoStart {
			t.Fatal("auto push disabled by default")
		}
		worker.autoStart = auto
		worker.scan = func() ([]panel.Device, error) { return []panel.Device{{Port: "COM8", ID: "test"}}, nil }
		port := new(mockPanel)
		worker.open = func(string) (io.WriteCloser, error) { return port, nil }
		updates := make(chan status, 16)
		worker.post = func(st status) { updates <- st }
		done := make(chan struct{})
		go func() { worker.run(ctx); close(done) }()
		wait := func(completed bool) status {
			until := time.After(4 * time.Second)
			for {
				select {
				case st := <-updates:
					if st.Completed == completed {
						return st
					}
				case <-until:
					cancel()
					t.Fatal("session timeout")
				}
			}
		}
		first := wait(false)
		if first.Live != auto || first.Port != "COM8" {
			cancel()
			t.Fatal("unexpected startup", first.Live)
		}
		if !auto {
			worker.actions <- toggleLive
			if !wait(true).Live {
				cancel()
				t.Fatal("manual start failed")
			}
		}
		worker.actions <- toggleLive
		if wait(true).Live {
			cancel()
			t.Fatal("manual stop failed")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("shutdown timeout")
		}
		if !port.closed || port.Len() < 100 || !bytes.HasPrefix(port.Bytes(), panel.LiveCommand()) {
			t.Fatal("wrong frame sequence")
		}
	}
}

func TestSettingsMigration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "display.json")
	if err := os.WriteFile(file, []byte(`{"Theme":1,"Rotation":270,"Brightness":80}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := prefs.Restore(file, prefs.Settings{})
	if got.Theme != 1 || got.Rotation != 270 || got.Brightness != 80 {
		t.Fatal(got)
	}
}

func TestMediaReplacementAndRetry(t *testing.T) {
	cfg := prefs.Settings{Theme: prefs.Custom, Brightness: 100}
	e := newEngine(render.New(), cfg)
	e.log.dir = ""
	e.post = func(status) {}
	port := new(mockPanel)
	s := session{engine: e, cfg: cfg, shown: true, wanted: true, port: port, polls: make(chan sensors.Request, 1)}
	defer s.media.Stop()
	defer s.pending.Stop()
	next := func() {
		t.Helper()
		s.syncSources(t.Context())
		select {
		case f := <-s.pending.Frames:
			s.acceptPending(f)
		case <-time.After(3 * time.Second):
			t.Fatal("no decoder result")
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, e.renderer.Base); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(t.TempDir(), "first.png")
	if err := os.WriteFile(good, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s.cfg.Media.File = good
	next()
	last := s.media.Last
	if last == nil {
		t.Fatal(s.st.MediaError)
	}
	bad := good + ".png"
	s.cfg.Media.File = bad
	next()
	s.syncSources(t.Context())
	if s.st.MediaError == "" || s.media.Last != last || s.media.Options.File != good || s.pending.Active() {
		t.Fatal("failed selection displaced the active media or retried automatically")
	}
	s.paint(true)
	if port.Len() < 100 {
		t.Fatal("previous frame was not sent")
	}
	if err := os.WriteFile(bad, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s.retry = true
	next()
	if s.st.MediaError != "" || s.media.Options.File != bad || s.media.Last == last {
		t.Fatal("retry did not activate repaired file")
	}
}
