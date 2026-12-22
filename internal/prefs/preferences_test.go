package prefs

import (
	"path/filepath"
	"testing"
)

func TestPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "display.json")
	cfg := Settings{Theme: Clock, Rotation: 270, Brightness: 80}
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
