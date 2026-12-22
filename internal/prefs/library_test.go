package prefs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRetiredIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "display.json")
	if err := os.WriteFile(path, []byte(`{"Theme":2,"Rotation":90,"Brightness":75,"Sensors":{"Source":2,"Interval":2}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c := Restore(path, Settings{})
	if c.Theme != Dual || c.Rotation != 90 || c.Brightness != 75 || c.Sensors.Source != Auto || c.Sensors.Interval != 2 {
		t.Fatal(c)
	}
}

func TestProfilesPreserveLastValidData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	c := Settings{Theme: Custom, Brightness: 75, Style: Style{Overlay: 1}, Media: Media{File: "电影.mp4", Rate: 2, Fit: 1}}
	video := Snapshot("电影", c)
	c.Theme = Overview
	dial := Snapshot("读数", c)
	if dial.Style.Overlay != 0 || dial.Media.File != "" {
		t.Fatal("inactive media saved in dial")
	}
	list := []Profile{video, dial}
	if err := WriteLibrary(path, list); err != nil {
		t.Fatal(err)
	}
	if err := WriteLibrary(path, append(list, dial)); err == nil {
		t.Fatal("duplicate allowed")
	}
	got, err := ReadLibrary(path)
	if err != nil || !slices.Equal(got, list) {
		t.Fatal(got, err)
	}
}
