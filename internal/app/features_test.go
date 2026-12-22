package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

type mockPanel struct {
	bytes.Buffer
	closed bool
}

func (p *mockPanel) Close() error { p.closed = true; return nil }

func TestDeviceChoiceAndRecovery(t *testing.T) {
	ports := []panel.Device{{Port: "COM7", ID: "screen-a"}, {Port: "COM3", ID: "screen-b"}}
	if _, err := panel.Choose(ports, "", ""); err == nil {
		t.Fatal("ambiguous port selected")
	}
	if _, err := panel.Choose(ports, "COM5", ""); err == nil {
		t.Fatal("stale manual preference selected")
	}
	var selected string
	var p *mockPanel
	worker := newEngine(render.New(), prefs.Settings{})
	worker.log.dir = t.TempDir()
	worker.scan = func() ([]panel.Device, error) { return ports, nil }
	worker.open = func(port string) (io.WriteCloser, error) { selected = port; p = &mockPanel{}; return p, nil }
	s := session{engine: worker, cfg: prefs.Settings{Preferred: "COM3", Brightness: 100}, wanted: true}
	s.discover()
	if selected != "COM3" || !s.st.Live || !bytes.Equal(p.Bytes(), panel.LiveCommand()) {
		t.Fatal(selected, s.st)
	}
	s.lost()
	if !p.closed {
		t.Fatal("leaked port")
	}
	ports = ports[:1]
	ports[0].Port = "COM3"
	selected = ""
	s.discover()
	if selected != "" {
		t.Fatal("reconnected to a different screen")
	}
	ports = append(ports, panel.Device{Port: "COM12", ID: "screen-b"})
	s.discover()
	if selected != "COM12" || !s.st.Live {
		t.Fatal("failed to track moved panel")
	}
	s.closePort()
}

func TestLogRetention(t *testing.T) {
	dir := t.TempDir()
	l := eventLog{dir: dir}
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	if err := os.WriteFile(filepath.Join(dir, "notes.log"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		l.record(base.AddDate(0, 0, i), "test")
	}
	l.record(base.AddDate(0, 0, 4), strings.Repeat("x", logLimit))
	files, _ := os.ReadDir(dir)
	if len(files) != 4 {
		t.Fatal(files)
	}
	for _, f := range files {
		info, _ := f.Info()
		if info.Size() > logLimit || f.Name() == "events-2026-12-04.log" {
			t.Fatal(f.Name())
		}
	}
}

func TestThemeImportIsolation(t *testing.T) {
	cfg := prefs.Settings{Brightness: 80, Media: prefs.Media{File: "my.jpg"}}
	next, err := applyTheme([]byte(`{"version":1,"theme":3,"style":{"palette":1},"fit":1,"Preferred":"COM6","Media":{"File":"remote"}}`), cfg)
	if err != nil || next.Style.Palette != 1 || next.Preferred != "" || next.Media.File != "my.jpg" {
		t.Fatal(next, err)
	}
	if _, err = applyTheme([]byte(`{"version":1,"theme":2}`), cfg); err == nil {
		t.Fatal("invalid theme")
	}
	raw, _ := json.Marshal(themeFile{Version: 1, Theme: 3, Style: next.Style})
	if bytes.Contains(raw, []byte("my.jpg")) {
		t.Fatal("exposed local path")
	}
}

func TestFitImage(t *testing.T) {
	wide := image.NewRGBA(image.Rect(0, 0, 1200, 300))
	render.Fill(wide, 0, 0, 1200, 300, color.RGBA{255, 0, 0, 255})
	render.Fill(wide, 450, 0, 300, 300, color.RGBA{0, 255, 0, 255})
	for mode := 0; mode < 3; mode++ {
		img := media.FitImage(wide, mode)
		if img.Bounds() != image.Rect(0, 0, 480, 480) {
			t.Fatal(mode)
		}
		pixel := img.RGBAAt(12, 12)
		if mode == 0 && pixel.G != 255 || mode == 1 && pixel != (color.RGBA{0, 0, 0, 255}) || mode == 2 && pixel.R != 255 {
			t.Fatal(mode, pixel)
		}
	}
	path := filepath.Join(t.TempDir(), "图片.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, wide); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for quality := range 3 {
		var b bytes.Buffer
		if err = sendImage(&b, wide, prefs.Settings{Brightness: 100, Rotation: 90, Quality: quality}); err != nil {
			t.Fatal(err)
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(b.Bytes()[4:]))
		if err != nil || config.Width != 480 || config.Height != 480 || b.Len() > panel.MaxJPEG+6 {
			t.Fatal(config, err)
		}
	}
	ch := make(chan media.Frame, 1)
	if err := media.Decode(t.Context(), prefs.Media{File: path}, ch); err != nil {
		t.Fatal(err)
	}
	if (<-ch).Image.Bounds().Dx() != 480 {
		t.Fatal("image size")
	}
}

func BenchmarkDial(b *testing.B) {
	r := render.New()
	m := sensors.EmptySample(time.Now())
	cfg := prefs.Settings{Rotation: 270, Brightness: 80}
	b.ReportAllocs()
	var enc encoder
	for b.Loop() {
		if err := enc.send(io.Discard, r.Render(m, 0), cfg); err != nil {
			b.Fatal(err)
		}
	}
}
