package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"tianjifeng/internal/prefs"
)

// Share presentation choices only. Importing a theme must never open another
// person's media path, change startup settings or enable device access.
const maxThemeBytes = 256 << 10

type themeFile struct {
	Canvas  *prefs.Canvas `json:",omitempty"`
	Version int
	Theme   int
	Style   prefs.Style
	Fit     int
}

func applyTheme(data []byte, cfg prefs.Settings) (prefs.Settings, error) {
	var file themeFile
	if len(data) > maxThemeBytes || json.Unmarshal(data, &file) != nil || file.Version != 1 && file.Version != 2 {
		return cfg, errors.New(tr("不支持的主题文件"))
	}
	next := cfg
	if file.Version == 2 {
		// Version 2 has no extension fields. Reject any foreign settings or media
		// reference rather than allowing data from an imported file to open a path.
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if dec.Decode(&file) != nil || file.Theme != prefs.Layers || !file.Canvas.Valid() {
			return cfg, errors.New(tr("不支持的主题文件"))
		}
		for _, l := range file.Canvas.Items {
			if l.File != "" {
				return cfg, errors.New(tr("主题不能包含本机路径"))
			}
		}
		next.Canvas = file.Canvas
	} else if file.Canvas != nil || file.Theme == prefs.Layers {
		return cfg, errors.New(tr("不支持的主题文件"))
	}
	next.Theme = file.Theme
	next.Style = file.Style
	next.Media.Fit = file.Fit
	if !next.Valid() {
		return cfg, errors.New(tr("主题参数超出范围"))
	}
	return next, nil
}

var mediaExtensions = []string{"jpg", "jpeg", "png", "bmp", "webp", "mp4", "mov", "mkv", "webm", "avi", "m4v", "gif"}

// File drops follow the same first-frame check as the native file picker.
// Reject ambiguous batches and non-local paths before passing a file on.
func (d *dashboard) dropMedia(files []string) {
	if len(files) != 1 {
		d.notice.Set(bi("请一次拖入一个文件", "Drop one file at a time"))
		return
	}
	path := files[0]
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || !slices.Contains(mediaExtensions, strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")) {
		d.notice.Set(bi("请选择本机图片、GIF 或视频", "Choose a local image, GIF or video"))
		return
	}
	d.chooseFile(path)
}

func (d *dashboard) pickMedia() { d.pickLocal(d.chooseFile) }
func (d *dashboard) pickLocal(accept func(string)) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: tr("选择本地图片或视频"), Filters: []mygo.FileFilter{
		{Name: tr("图片和视频"), Extensions: mediaExtensions},
	}})
	if err != nil {
		d.notice.Set(tr("无法打开媒体选择器"))
		return
	}
	if len(paths) == 0 {
		return
	}
	accept(paths[0])
}

var themeFilters = []mygo.FileFilter{{Name: "天极风 Go 主题", Extensions: []string{"json"}}}

func (d *dashboard) importTheme() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: tr("导入主题"), Filters: themeFilters})
	if err != nil || len(paths) == 0 {
		return
	}
	f, err := os.Open(paths[0])
	if err != nil {
		d.notice.Set(tr("无法打开主题"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxThemeBytes+1))
	if err != nil || len(data) > maxThemeBytes {
		d.notice.Set(tr("主题文件过大或无法读取"))
		return
	}
	c, err := applyTheme(data, d.config())
	if err != nil {
		d.notice.Set(err.Error())
		return
	}
	d.candidate.Set(nil)
	d.theme.Set(c.Theme)
	d.palette.Set(c.Style.Palette)
	d.overlay.Set(c.Style.Overlay)
	d.hideSeconds.Set(c.Style.HideSeconds)
	d.placement.Set(c.Style.Placement)
	d.fit.Set(c.Media.Fit)
	d.tab.Set(builtinsTab)
	d.notice.Set(tr("主题已导入"))
	if c.Theme == prefs.Layers {
		d.layers.set(c.Canvas, -1)
		d.tab.Set(layersTab)
		for _, l := range c.Canvas.Items {
			if l.Kind == prefs.MediaLayer {
				d.notice.Set(bi("请为媒体图层选择本机文件", "Relink media layers to local files"))
				break
			}
		}
	}
	if c.Theme == prefs.Custom {
		d.tab.Set(mediaTab)
		d.notice.Set(tr("样式已导入，请检查本机媒体选择。"))
	}
}

func marshalTheme(c prefs.Settings) ([]byte, error) {
	file := themeFile{Version: 1, Theme: c.Theme, Style: c.Style, Fit: c.Media.Fit}
	if c.Theme == prefs.Layers {
		if !c.Canvas.Valid() {
			return nil, errors.New(tr("主题参数超出范围"))
		}
		file.Version = 2
		file.Canvas = c.Canvas.Clone()
		for i := range file.Canvas.Items {
			file.Canvas.Items[i].File = ""
		}
	}
	return json.MarshalIndent(file, "", "  ")
}
func (d *dashboard) exportTheme() {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: tr("导出主题样式"), DefaultPath: "theme.json", Filters: themeFilters})
	if err != nil || path == "" {
		return
	}
	c := d.config()
	data, err := marshalTheme(c)
	if err != nil || os.WriteFile(path, data, 0600) != nil {
		d.notice.Set(tr("无法保存主题"))
		return
	}
	d.notice.Set(tr("已导出样式，不含本地文件和路径。"))
}

func (d *dashboard) exportPreview() {
	if d.previewImage == nil {
		return
	}
	// The native save dialog may dispatch another frame while open.
	img := image.NewRGBA(d.previewImage.Bounds())
	copy(img.Pix, d.previewImage.Pix)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: tr("保存正向预览图"), DefaultPath: "preview.png", Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}}})
	if err != nil || path == "" {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		d.notice.Set(tr("无法保存预览"))
		return
	}
	err = png.Encode(f, img)
	if f.Close() != nil || err != nil {
		d.notice.Set(tr("预览保存失败"))
		return
	}
	d.notice.Set(tr("已保存 480 × 480 预览图"))
}
