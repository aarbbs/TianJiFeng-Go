package prefs

import (
	"path/filepath"
	"testing"
)

func TestPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "display.json")
	cfg := Settings{Theme: Clock, Rotation: 270, Brightness: 80, RunAsAdmin: true, Sensors: Sensors{DisableNVML: true}}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if Restore(path, Settings{}) != cfg {
		t.Fatal("theme fallback")
	}
	if err := Save(path, Settings{Theme: 7, Rotation: 91, Brightness: -2}); err != nil {
		t.Fatal(err)
	}
	if Restore(path, cfg) != cfg {
		t.Fatal("invalid settings accepted")
	}
}

func TestUpdateOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "display.json")
	for _, opt := range []UpdateOptions{
		{}, {Route: 1}, {Channel: 1, Route: 2, Proxy: "https://proxy.example.org/download", NoStar: true, LastStarDay: "2026-12-23"},
	} {
		cfg := Settings{Brightness: 80, Updates: opt}
		if !cfg.Valid() {
			t.Fatal("invalid options", opt)
		}
		if err := Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		if got := Restore(path, Settings{}); got != cfg {
			t.Fatal("update preferences lost", got)
		}
	}
	for _, opt := range []UpdateOptions{{Route: 3}, {Proxy: "http://example.org"}} {
		if (Settings{Brightness: 80, Updates: opt}).Valid() {
			t.Fatal("unsafe update options", opt)
		}
	}
}
