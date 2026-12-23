package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayerConfigAndProfile(t *testing.T) {
	dir := t.TempDir()
	c := Settings{Theme: Layers, Brightness: 77, Canvas: &Canvas{Version: 1, Items: []Layer{NewLayer(TextLayer), NewLayer(MediaLayer)}}}
	c.Canvas.Items[0].Text = "今天"
	c.Canvas.Items[1].File = "missing.png"
	if !c.Valid() {
		t.Fatal("valid canvas")
	}
	p := Snapshot("工作", c)
	next := c.Canvas.Clone()
	next.Items[0].Text = "changed"
	if p.Canvas.Items[0].Text != "今天" {
		t.Fatal("mutated snapshot")
	}
	path := filepath.Join(dir, "display.json")
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	got := Restore(path, Settings{})
	if !p.Matches(got) {
		t.Fatal(got)
	}
	path = filepath.Join(dir, "profiles.json")
	p.Thumbnail = "abc"
	if WriteLibrary(path, []Profile{p}) != nil {
		t.Fatal("save")
	}
	list, err := ReadLibrary(path)
	if err != nil || len(list) != 1 || !list[0].Matches(got) {
		t.Fatal(err)
	}
	for _, bad := range []func(*Layer){func(l *Layer) { l.Metric = MetricCount }, func(l *Layer) { l.X = -1 }, func(l *Layer) { l.Y = 478 }, func(l *Layer) { l.W = 0 }, func(l *Layer) { l.Opacity = 101 }, func(l *Layer) { l.Kind = 5 }, func(l *Layer) { l.Size = 0 }, func(l *Layer) { l.File = "not allowed" }} {
		b := c.Canvas.Clone()
		bad(&b.Items[0])
		if b.Valid() {
			t.Fatal(b)
		}
	}
}
func TestAssetListing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assets.json")
	a := Asset{Name: "Cover", File: "a.png"}
	if err := WriteAssets(path, []Asset{a}); err != nil {
		t.Fatal(err)
	}
	b := a
	b.Name = "  cover "
	if WriteAssets(path, []Asset{a, b}) == nil {
		t.Fatal("duplicate")
	}
	got, err := ReadAssets(path)
	if err != nil || len(got) != 1 || got[0] != a {
		t.Fatal(got, err)
	}
	os.WriteFile(path, []byte("{"), 0600)
	if _, err := ReadAssets(path); err == nil {
		t.Fatal("bad json")
	}
}
