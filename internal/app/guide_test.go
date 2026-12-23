package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestGuideTriggers(t *testing.T) {
	preview := render.New().Base
	for _, tc := range []struct {
		name                                            string
		source                                          int
		elevated, remembered, declined, skipped, active bool
		noDriver, noModule, unsupported, want           bool
	}{
		{name: "Windows", source: prefs.Auto},
		{name: "Argus", source: prefs.Argus, declined: true},
		{name: "new", source: prefs.PawnIO, want: true},
		{name: "active", source: prefs.PawnIO, active: true},
		{name: "remembered", source: prefs.PawnIO, remembered: true},
		{name: "elevated", source: prefs.PawnIO, elevated: true},
		{name: "missing driver", source: prefs.PawnIO, elevated: true, noDriver: true, want: true},
		{name: "missing module", source: prefs.PawnIO, elevated: true, noModule: true, want: true},
		{name: "unsupported", source: prefs.PawnIO, unsupported: true},
		{name: "cancelled startup", source: prefs.PawnIO, declined: true, remembered: true, want: true},
		{name: "skipped", source: prefs.PawnIO, skipped: true},
		{name: "skipped even if declined", source: prefs.PawnIO, skipped: true, declined: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := prefs.Settings{Brightness: 100, Sensors: prefs.Sensors{Source: tc.source}, RememberPawn: tc.remembered, SkipPawnGuide: tc.skipped}
			d := newDashboard(cfg, status{Preview: preview, Sample: sensors.Sample{KernelActive: tc.active}})
			g := d.guide
			g.elevated = tc.elevated
			g.declined.Set(tc.declined)
			g.inspect = func() sensors.KernelSupport {
				if tc.source != prefs.PawnIO || tc.skipped || tc.active {
					t.Fatal("unnecessary probe")
				}
				return sensors.KernelSupport{Supported: !tc.unsupported, Driver: !tc.noDriver, Module: !tc.noModule}
			}
			d.offerGuide(d.source.Peek())
			if g.open.Peek() != tc.want {
				t.Fatalf("open=%v", g.open.Peek())
			}
			g.open.Set(false)
			d.offerGuide(d.source.Peek())
			if g.open.Peek() {
				t.Fatal("shown twice")
			}
		})
	}
}

func TestGuideStepsAndImmediateSkip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "display.json")
	if err := os.WriteFile(path, []byte(`{"Brightness":90,"Sensors":{"Source":5},"Media":{"File":"private.png"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := prefs.Restore(path, prefs.Settings{})
	if cfg.SkipPawnGuide || cfg.Sensors.Source != prefs.PawnIO {
		t.Fatal(cfg)
	}
	state := sensors.KernelSupport{Supported: true}
	open := func(c prefs.Settings) (*dashboard, *ui.Tester) {
		d := newDashboard(c, status{Preview: render.New().Base})
		d.guide.elevated = false
		d.guide.inspect = func() sensors.KernelSupport { return state }
		d.change = func(prefs.Settings) {}
		d.saveNow = func(next prefs.Settings) error { return prefs.Save(path, next) }
		tt := ui.NewTester(d.view, windowW, windowH)
		tt.Advance(time.Second)
		return d, tt
	}
	d, tt := open(cfg)
	if !tt.HasText("安装并检测驱动") || tt.HasText("导入 ZIP") || tt.HasText("授权并记住") {
		t.Fatal(tt.Texts())
	}
	state.Driver = true
	press(t, tt, "重新检测")
	if !tt.HasText("导入 ZIP") || tt.HasText("PawnIO 官网") || tt.HasText("授权并记住") {
		t.Fatal(tt.Texts())
	}
	state.Module = true
	d.guide.support.Set(state)
	tt.Advance(time.Second)
	if tt.HasText("导入 ZIP") || !tt.HasText("授权并记住") {
		t.Fatal(tt.Texts())
	}
	captureSettings(t, tt, "sensor-access")
	press(t, tt, "跳过且不再提示")
	if d.guide.open.Peek() || !d.guide.skipped.Peek() {
		t.Fatal("skip failed")
	}
	cfg.SkipPawnGuide = true
	got := prefs.Restore(path, prefs.Settings{})
	if got != cfg {
		t.Fatalf("not saved immediately: %+v", got)
	}
	d, tt = open(got)
	if d.guide.open.Peek() || d.tab.Peek() != builtinsTab {
		t.Fatal("guide reopened on startup")
	}
	press(t, tt, "传感器")
	press(t, tt, "采集权限设置")
	press(t, tt, "去传感器页")
	press(t, tt, "系统")
	tt.Scroll(ui.Point{X: windowW - 80, Y: windowH - 80}, 0, 750)
	tt.Advance(time.Second)
	press(t, tt, "采集权限设置")
	if !d.guide.open.Peek() || !d.config().SkipPawnGuide {
		t.Fatal("manual opening lost skip")
	}
}

func TestGuideCancellationAndFailedSave(t *testing.T) {
	cfg := prefs.Settings{Brightness: 100, Language: 2, RunAsAdmin: true, Sensors: prefs.Sensors{Source: prefs.PawnIO}}
	d := newDashboard(cfg, status{Preview: render.New().Base})
	d.change = func(prefs.Settings) {}
	g := d.guide
	g.elevated = false
	g.declined.Set(true)
	g.inspect = func() sensors.KernelSupport {
		return sensors.KernelSupport{Supported: true, Driver: true, Module: true}
	}
	calls := 0
	g.elevate = func() error { calls++; return errors.New("cancelled") }
	g.quit = func() { t.Fatal("quit after cancellation") }
	d.saveNow = func(prefs.Settings) error { return os.ErrPermission }
	defer setLanguage(1)
	tt := ui.NewTester(d.view, minWindowW, minWindowH)
	tt.Advance(time.Second)
	if calls != 0 || !tt.HasText("Administrator startup cancelled") {
		t.Fatal(tt.Texts())
	}
	captureSettings(t, tt, "sensor-cancelled")
	press(t, tt, "Skip and don’t ask again")
	if !g.open.Peek() || g.skipped.Peek() || !tt.HasText("Could not save settings") {
		t.Fatal(tt.Texts())
	}
	var saved prefs.Settings
	d.saveNow = func(c prefs.Settings) error { saved = c; return nil }
	press(t, tt, "Restart and request UAC")
	if calls != 1 || !g.open.Peek() || saved != cfg {
		t.Fatal(calls, saved)
	}
	press(t, tt, "Disable admin startup")
	press(t, tt, "Run as administrator")
	captureSettings(t, tt, "sensor-admin")
	press(t, tt, "Allow and restart")
	if calls != 2 || saved.RememberPawn || d.rememberPawn.Peek() || !g.declined.Peek() {
		t.Fatal(calls, saved)
	}
	press(t, tt, "Go to Sensors")
	d.source.Set(sources[prefs.Auto])
	tt.Advance(time.Second)
	d.source.Set(sources[prefs.PawnIO])
	tt.Advance(time.Second)
	if g.open.Peek() || calls != 2 {
		t.Fatal("repeated elevation")
	}
	// Only a new explicit attempt can persist consent and release the lock.
	quit := false
	g.elevate = func() error {
		if saved.RememberPawn {
			t.Fatal("remembered before UAC")
		}
		return nil
	}
	g.quit = func() {
		if !saved.RememberPawn || !saved.RunAsAdmin {
			t.Fatal("handoff before save")
		}
		quit = true
	}
	d.restartAdmin(true)
	if !quit {
		t.Fatal("did not hand off")
	}
}
