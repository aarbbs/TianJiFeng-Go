package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"tianjifeng/internal/prefs"
)

func TestAdminLaunch(t *testing.T) {
	for _, tc := range []struct {
		name                                        string
		enable, elevated, relaunched, cancel, login bool
		wantCall, quit, declined                    bool
	}{
		{name: "default"},
		{name: "elevated", enable: true, elevated: true},
		{name: "manual", enable: true, wantCall: true, quit: true},
		{name: "login", enable: true, login: true, wantCall: true, quit: true},
		{name: "decline", enable: true, cancel: true, wantCall: true, declined: true},
		{name: "never loop", enable: true, relaunched: true, declined: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			quit, declined := requestElevation(prefs.Settings{RunAsAdmin: tc.enable}, false, tc.elevated, tc.relaunched, tc.login, func(login bool) error {
				if called || login != tc.login {
					t.Fatal("unexpected elevation")
				}
				called = true
				if tc.cancel {
					return errors.New("cancelled")
				}
				return nil
			})
			if called != tc.wantCall || quit != tc.quit || declined != tc.declined {
				t.Fatal(called, quit, declined)
			}
		})
	}
	if adminArgs(123, false) != "--admin-launch 123" || adminArgs(123, true) != "--admin-launch 123 --mygo-opened-at-login" {
		t.Fatal("unexpected arguments")
	}
}

func TestResourceSettings(t *testing.T) {
	d, tt := settingsTester(t, prefs.Settings{Brightness: 100, Language: 1, RememberPawn: true}, true)
	if d.config().RunAsAdmin || d.config().Sensors.DisableNVML {
		t.Fatal("wrong defaults")
	}
	tt.Scroll(ui.Point{X: 1000, Y: 760}, 0, 700)
	tt.Advance(time.Second)
	press(t, tt, "以管理员身份启动")
	captureSettings(t, tt, "startup")
	press(t, tt, "传感器")
	press(t, tt, "使用 NVIDIA NVML")
	c := d.config()
	if !c.RunAsAdmin || !c.Sensors.DisableNVML || !c.RememberPawn {
		t.Fatal(c)
	}
}

func TestMediaStartupRespectsAdminChoice(t *testing.T) {
	cfg := prefs.Settings{RememberPawn: true, Theme: prefs.Custom, Sensors: prefs.Sensors{Source: prefs.PawnIO}}
	for _, file := range []string{"recording.MP4", "clip.mkv", "animation.gif", "still.png"} {
		cfg.Media.File = file
		for _, tc := range []struct{ enabled, preview, want bool }{
			{true, false, true},
			{false, false, false},
			{true, true, false},
		} {
			cfg.RunAsAdmin = tc.enabled
			called := false
			quit, declined := requestElevation(cfg, tc.preview, false, false, false, func(bool) error {
				called = true
				return nil
			})
			if called != tc.want || quit != tc.want || declined {
				t.Fatal(file, tc, called, quit, declined)
			}
		}
	}
}
