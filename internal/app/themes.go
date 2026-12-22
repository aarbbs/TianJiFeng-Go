package app

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
)

// Share presentation choices only. Importing a theme must never open another
// person's media path, change startup settings or enable device access.
type themeFile struct {
	Version int
	Theme   int
	Style   prefs.Style
	Fit     int
}

func applyTheme(data []byte, cfg prefs.Settings) (prefs.Settings, error) {
	var file themeFile
	if json.Unmarshal(data, &file) != nil || file.Version != 1 {
		return cfg, errors.New(tr("不支持的主题文件"))
	}
	next := cfg
	next.Theme = file.Theme
	next.Style = file.Style
	next.Media.Fit = file.Fit
	if !next.Valid() {
		return cfg, errors.New(tr("主题参数超出范围"))
	}
	return next, nil
}

func (d *dashboard) pickMedia() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: tr("选择本地图片或视频"), Filters: []mygo.FileFilter{
		{Name: tr("图片和视频"), Extensions: []string{"jpg", "jpeg", "png", "bmp", "webp", "mp4", "mov", "mkv", "webm", "avi", "m4v", "gif"}},
	}})
	if err != nil {
		d.notice.Set(tr("无法打开媒体选择器"))
		return
	}
	if len(paths) == 0 {
		return
	}
	d.hasDecoder.Set(media.DecoderPath() != "")
	if !d.hasDecoder.Peek() && media.IsMovie(paths[0]) && !strings.EqualFold(filepath.Ext(paths[0]), ".gif") {
		d.notice.Set(tr("播放视频需要 FFmpeg，已保留当前画面"))
		return
	}
	d.notice.Set("")
	d.media.Set(paths[0])
	d.theme.Set(prefs.Custom)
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
	data, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(data) > 16384 {
		d.notice.Set(tr("主题文件过大或无法读取"))
		return
	}
	c, err := applyTheme(data, d.config())
	if err != nil {
		d.notice.Set(err.Error())
		return
	}
	d.theme.Set(c.Theme)
	d.palette.Set(c.Style.Palette)
	d.overlay.Set(c.Style.Overlay)
	d.hideSeconds.Set(c.Style.HideSeconds)
	d.placement.Set(c.Style.Placement)
	d.fit.Set(c.Media.Fit)
	d.tab.Set(builtinsTab)
	d.notice.Set(tr("主题已导入"))
	if c.Theme == prefs.Custom {
		d.tab.Set(mediaTab)
		d.notice.Set(tr("样式已导入，请检查本机媒体选择。"))
	}
}

func (d *dashboard) exportTheme() {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: tr("导出主题样式"), DefaultPath: "theme.json", Filters: themeFilters})
	if err != nil || path == "" {
		return
	}
	c := d.config()
	data, err := json.MarshalIndent(themeFile{1, c.Theme, c.Style, c.Media.Fit}, "", "  ")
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
