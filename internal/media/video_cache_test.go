package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tianjifeng/internal/prefs"
)

func TestVideoCacheIdentity(t *testing.T) {
	dir := t.TempDir()
	m := prefs.Media{File: filepath.Join(dir, "片段.mp4")}
	if err := os.WriteFile(m.File, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	key := func(m prefs.Media) string {
		t.Helper()
		info, err := os.Stat(m.File)
		if err != nil {
			t.Fatal(err)
		}
		return videoCachePath(dir, m, info)
	}
	path := key(m)
	m.Once = true
	if key(m) != path || !videoName.MatchString(filepath.Base(path)) {
		t.Fatal("repeat mode changed the output identity")
	}
	if key(prefs.Media{File: m.File, Fit: 1}) == path || key(prefs.Media{File: m.File, Rate: 3}) == path {
		t.Fatal("different fitting modes or frame rates collided")
	}
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(m.File, then, then); err != nil || key(m) == path {
		t.Fatal("modification did not invalidate cache", err)
	}
	path = key(m)
	if err := os.WriteFile(m.File, []byte("abcd"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(m.File, then, then); err != nil || key(m) == path {
		t.Fatal("size did not invalidate cache", err)
	}
}

func TestVideoCacheEviction(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "v1-"+strings.Repeat("a", 64)+".mp4")
	b := filepath.Join(dir, "v1-"+strings.Repeat("b", 64)+".mp4")
	c := filepath.Join(dir, "v1-"+strings.Repeat("c", 64)+".mp4")
	other := filepath.Join(dir, "original.mp4")
	for i, path := range []string{a, b, c, other} {
		when := time.Unix(int64(i+1)*3600, 0)
		for _, name := range []string{path, path + ".json"} {
			if err := os.WriteFile(name, []byte("a"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(name, when, when); err != nil {
				t.Fatal(err)
			}
		}
	}
	pruneVideos(dir, a, 2)
	for _, path := range []string{a, b, c, other} {
		for _, name := range []string{path, path + ".json"} {
			_, err := os.Stat(name)
			if (path == b) != os.IsNotExist(err) {
				t.Fatal("wrong eviction", name, err)
			}
		}
	}
}
