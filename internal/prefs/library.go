package prefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Profile deliberately excludes hardware settings and process options.
type Profile struct {
	Thumbnail         string  `json:",omitempty"`
	Canvas            *Canvas `json:",omitempty"`
	Name              string
	Theme, Brightness int
	Style             Style
	Media             Media
}

func LibraryPath() string {
	if p := Path(); p != "" {
		return filepath.Join(filepath.Dir(p), "profiles.json")
	}
	return ""
}

func Snapshot(name string, c Settings) Profile {
	p := Profile{Name: strings.TrimSpace(name), Theme: c.Theme, Brightness: c.Brightness, Style: c.Style, Media: c.Media}
	if c.Theme == Layers {
		p.Canvas = c.Canvas
	}
	if c.Theme != Custom {
		p.Media = Media{}
		p.Style.Overlay, p.Style.Placement = 0, 0
	}
	return p
}

func checkLibrary(list []Profile) error {
	names := map[string]bool{}
	for _, p := range list {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if len(p.Thumbnail) > 32768 || key == "" || utf8.RuneCountInString(key) > 40 || strings.ContainsAny(p.Name, "\r\n\t") {
			return errors.New("方案名称需为 1 至 40 个字符")
		}
		if names[key] {
			return errors.New("名称已存在，请换个名字或更新已有方案")
		}
		names[key] = true
		if p.Theme == Custom && p.Media.File == "" {
			return errors.New("请先选择媒体文件")
		}
		if !(Settings{Canvas: p.Canvas, Theme: p.Theme, Brightness: p.Brightness, Style: p.Style, Media: p.Media}).Valid() {
			return errors.New("方案参数超出范围")
		}
	}
	return nil
}

func ReadLibrary(path string) ([]Profile, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []Profile
	if err = json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	if err = checkLibrary(items); err != nil {
		return nil, err
	}
	return items, nil
}

func WriteLibrary(path string, items []Profile) error {
	if err := checkLibrary(items); err != nil {
		return err
	}
	if path == "" || writeJSON(path, items) != nil {
		return errors.New("无法保存方案，请检查配置目录")
	}
	return nil
}
