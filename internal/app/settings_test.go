package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
	"tianjifeng/internal/updates"
)

func settingsTester(t *testing.T, cfg prefs.Settings, signed bool) (*dashboard, *ui.Tester) {
	t.Helper()
	prev := updates.Repository
	updates.Repository = "example/project"
	t.Cleanup(func() { updates.Repository = prev; setLanguage(1) })
	m := sensors.EmptySample(time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC))
	m.CPU, m.CPUTemp, m.GPU, m.GPUTemp, m.Memory, m.Source = 21, 47, 28, 53, 32, "Windows"
	d := newDashboard(cfg, status{Sample: m, Preview: render.New().Render(m, 0)})
	d.updates.inApp = signed
	d.tab.Set(systemTab)
	d.hide = func() {}
	d.change = func(c prefs.Settings) {
		if !c.Valid() {
			t.Error("invalid settings", c)
		}
	}
	tt := ui.NewTester(d.view, 1280, 940)
	tt.Advance(time.Second)
	return d, tt
}

func captureSettings(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if path := os.Getenv("TJF_PAGES"); path != "" {
		saveScreenshot(t, tt, filepath.Join(path, name+".png"))
	}
}

func press(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(name, err)
	}
	tt.Advance(250 * time.Millisecond)
}

func TestDownloadSettings(t *testing.T) {
	d, tt := settingsTester(t, prefs.Settings{Brightness: 100}, true)
	click := func(s string) { t.Helper(); press(t, tt, s) }
	captureSettings(t, tt, "settings")
	click("查看本版本更新")
	if !tt.HasText("知道了") || tt.HasExactText("稍后") || tt.HasText("验证并重启更新") {
		t.Fatal(tt.Texts())
	}
	captureSettings(t, tt, "notes")
	click("知道了")
	click("更新通道")
	click("含测试版")
	if d.config().Updates.Channel != 1 {
		t.Fatal("channel")
	}
	click("下载线路")
	click("自动（GitHub、加速代理）")
	if d.config().Updates.Route != updates.Automatic {
		t.Fatal("route")
	}
	click("下载线路")
	captureSettings(t, tt, "routes")
	tt.Key(0, ui.KeyEscape)
	click("加速代理")
	captureSettings(t, tt, "proxies")
	click("ghfast.top")
	if d.config().Updates.Proxy != "https://ghfast.top" {
		t.Fatal("proxy", d.config().Updates)
	}
	click("加速代理")
	click("自定义…")
	click("取消")
	if d.config().Updates.Proxy != "https://ghfast.top" {
		t.Fatal("cancel")
	}
	click("加速代理")
	click("自定义…")
	click("代理地址")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("http://example.org")
	tt.Advance(time.Second)
	if !tt.HasText("请填写有效的 HTTPS 地址，不能包含账号、参数或片段。") {
		t.Fatal("invalid URL accepted", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("https://example.org/files/")
	click("保存")
	if got := d.config().Updates.Proxy; got != "https://example.org/files" {
		t.Fatal(got)
	}
	click("下载线路")
	click("仅使用加速代理")
	if d.config().Updates.Route != updates.ProxyOnly {
		t.Fatal("proxy route")
	}
	click("Star 提醒")
	if !d.config().Updates.NoStar {
		t.Fatal("star setting")
	}
	click("查看本版本更新")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if d.updates.details.Peek() {
		t.Fatal("Escape did not close the current notes")
	}
	tt.Resize(minWindowW, minWindowH)
	tt.Scroll(ui.Point{X: minWindowW - 18, Y: minWindowH - 50}, 0, 435)
	tt.Advance(time.Second)
	captureSettings(t, tt, "compact-settings")
}

func TestStarReminder(t *testing.T) {
	prev := updates.Repository
	updates.Repository = "example/project"
	defer func() { updates.Repository = prev }()
	cfg := prefs.Settings{Brightness: 100, Language: 1, DisableUpdateChecks: true}
	m := sensors.EmptySample(time.Now())
	d := newDashboard(cfg, status{Sample: m, Preview: render.New().Render(m, 0)})
	d.change = func(c prefs.Settings) { cfg = c }
	tt := ui.NewTester(func() {
		d.view()
		// Mount the timers without configuring a native window or contacting GitHub.
		d.ctx = t.Context()
		d.watchUpdates()
	}, windowW, windowH)
	checks := 0
	d.updates.check = func() { checks++ }
	tt.Advance(2 * time.Second)
	tt.SetWindowHidden(true)
	tt.Advance(30 * time.Second)
	if cfg.Updates.LastStarDay != "" {
		t.Fatal("hidden reminder")
	}
	tt.SetWindowHidden(false)
	tt.SetWindowActive(false)
	tt.Advance(30 * time.Second)
	if cfg.Updates.LastStarDay != "" {
		t.Fatal("inactive reminder")
	}
	tt.SetWindowActive(true)
	tt.Advance(21 * time.Second)
	if cfg.Updates.LastStarDay != time.Now().Format(time.DateOnly) || !tt.HasText("前往 GitHub") {
		t.Fatal(cfg.Updates, tt.Texts())
	}
	captureSettings(t, tt, "star")
	d.updates.star.Set(false)
	tt.Advance(time.Second)
	if !cfg.Updates.NoStar || tt.HasText("前往 GitHub") {
		t.Fatal("did not dismiss")
	}
	d.updates.star.Set(true)
	tt.Advance(25 * time.Second)
	if tt.HasText("前往 GitHub") {
		t.Fatal("repeated reminder")
	}
	if checks != 0 {
		t.Fatal("automatic check while disabled")
	}
	d.updates.auto.Set(true)
	tt.Advance(59 * time.Second)
	if checks != 0 {
		t.Fatal("checked before one minute")
	}
	tt.Advance(2 * time.Second)
	if checks != 1 {
		t.Fatal("automatic check not scheduled")
	}
	d.updates.channel.Set(1)
	tt.Advance(time.Second)
	d.updates.auto.Set(false)
	tt.Advance(90 * time.Second)
	if checks != 1 {
		t.Fatal("scheduled check was not cancelled")
	}
}

func TestPortableReleaseNotes(t *testing.T) {
	d, tt := settingsTester(t, prefs.Settings{Brightness: 100, Language: 2}, false)
	if tt.HasText("Download route") || !tt.HasText("Star reminder") {
		t.Fatal(tt.Texts())
	}
	d.updates.release.Set(updates.Release{Version: "1.0.0", Notes: strings.Repeat("New features.\n", 500)})
	tt.Resize(minWindowW, minWindowH)
	tt.Advance(time.Second)
	press(t, tt, "View update")
	if tt.HasText("Verify & restart") || !tt.HasText("Open Releases") {
		t.Fatal("portable actions")
	}
	captureSettings(t, tt, "portable")
	press(t, tt, "Later")
	if d.updates.details.Peek() {
		t.Fatal("dialog remained open")
	}
}

func TestDialTabsAtMinimumSize(t *testing.T) {
	cfg := prefs.Settings{Brightness: 100, Theme: prefs.Custom, Media: prefs.Media{File: "example.png"}, Language: 2}
	m := sensors.EmptySample(time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC))
	d := newDashboard(cfg, status{Sample: m, Preview: render.New().Render(m, 0)})
	defer setLanguage(1)
	d.change = func(c prefs.Settings) { cfg = c }
	tt := ui.NewTester(d.view, minWindowW, minWindowH)
	if !tt.HasText("example.png") {
		t.Fatal("media not active on startup")
	}
	press(t, tt, "Profiles")
	press(t, tt, "Built-in")
	if cfg.Theme != prefs.Custom {
		t.Fatal("opening tabs changed the active display")
	}
	press(t, tt, "Clock")
	if cfg.Theme != prefs.Clock {
		t.Fatal("did not apply clock")
	}
	captureSettings(t, tt, "english-small")
	press(t, tt, "Settings")
	if tt.HasText("Profiles") || tt.HasText("Media") {
		t.Fatal("dial tabs leaked into sidebar")
	}
	press(t, tt, "Dials")
	press(t, tt, "Media")
	if !tt.HasText("Resume last file") || !tt.HasText("Rotation") {
		t.Fatal(tt.Texts())
	}
}
