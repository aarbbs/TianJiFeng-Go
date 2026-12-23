package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"tianjifeng/internal/prefs"
)

func (d *dashboard) loadAssets(library string) {
	if library == "" {
		return
	}
	d.assetPath = filepath.Join(filepath.Dir(library), "assets.json")
	items, err := prefs.ReadAssets(d.assetPath)
	if err != nil {
		d.assetsError = true
		return
	}
	d.assets.Set(items)
}

func thumbnail(src *image.RGBA) string {
	if src == nil {
		return ""
	}
	img := image.NewRGBA(image.Rect(0, 0, 80, 80))
	xdraw.ApproxBiLinear.Scale(img, img.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	var b bytes.Buffer
	if jpeg.Encode(&b, img, &jpeg.Options{Quality: 82}) != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}
func showThumb(raw string, fallback *ui.SVG) {
	if raw != "" && len(raw) <= 32768 {
		if b, err := base64.StdEncoding.DecodeString(raw); err == nil {
			if cfg, err := jpeg.DecodeConfig(bytes.NewReader(b)); err == nil && cfg.Width == 80 && cfg.Height == 80 {
				if img, err := jpeg.Decode(bytes.NewReader(b)); err == nil {
					ui.Image(ui.NewBitmap(img)).Style(s.Width(48), s.Height(48), s.Radius(7), s.NoShrink(true))
					return
				}
			}
		}
	}
	ui.Box().Style(s.Width(48), s.Height(48), s.Background(surface), s.Radius(7), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon(fallback, 22) })
}

func (d *dashboard) saveAssets(items []prefs.Asset) bool {
	if d.assetsError {
		return false
	}
	if err := prefs.WriteAssets(d.assetPath, items); err != nil {
		d.notice.Set(tr(err.Error()))
		return false
	}
	d.assets.Set(items)
	return true
}

func (d *dashboard) importAsset(old *prefs.Asset) {
	d.pickLocal(func(path string) {
		d.checkFile(path, func(img *image.RGBA) {
			items := slices.Clone(d.assets.Peek())
			a := prefs.Asset{Name: filepath.Base(path), File: path, Thumbnail: thumbnail(img)}
			if old != nil {
				i := slices.Index(items, *old)
				if i < 0 {
					return
				}
				a.Name = old.Name
				items[i] = a
			} else {
				a.Name = uniqueName(a.Name, 80, func(v string) bool {
					return slices.ContainsFunc(items, func(x prefs.Asset) bool { return strings.EqualFold(v, x.Name) })
				})
				items = append([]prefs.Asset{a}, items...)
			}
			if d.saveAssets(items) {
				d.notice.Set(bi("已保存素材引用，原文件未改动", "Saved media reference. Original file unchanged."))
			}
		})
	})
}

func missingFile(path string) bool {
	st, err := os.Stat(path)
	return err != nil || !st.Mode().IsRegular()
}

func refers(p prefs.Profile, path string) bool {
	if p.Theme == prefs.Custom && strings.EqualFold(p.Media.File, path) {
		return true
	}
	if p.Canvas != nil {
		for _, l := range p.Canvas.Items {
			if l.Kind == prefs.MediaLayer && strings.EqualFold(l.File, path) {
				return true
			}
		}
	}
	return false
}

func (d *dashboard) nameDialog(title, initial string, limit int, ok func(string) bool) func() {
	open := ui.NewSignal(false)
	ui.Dialog(open, func(p ui.Element) {
		value := ui.NewSignal(initial)
		p.Style(s.Width(360), s.Padding(20), s.Gap(14), s.Background(surface), s.TextColor(foreground))
		ui.Text(title).Style(strong)
		failure := ui.NewSignal("")
		empty := func() bool { return strings.TrimSpace(value.Get()) == "" }
		save := func() {
			if empty() {
				return
			}
			if ok(strings.TrimSpace(value.Peek())) {
				open.Set(false)
			} else {
				failure.Set(d.notice.Peek())
			}
		}
		ui.TextInput(value).MaxLength(limit).SetTextSelection(0, len([]rune(initial))).OnSubmit(save).Label(title).AutoFocus().Style(s.Height(36))
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure.Get).Style(hint, s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(row).Children(func() {
			ui.Spacer()
			button(tr("取消")).OnClick(func() { open.Set(false) })
			primary(bi("保存名称", "Save name")).Disabled(empty).OnClick(save)
		})
	})
	return func() { open.Set(true) }
}

func (d *dashboard) assetPane() {
	rule()
	if d.assetsError {
		ui.Text(bi("素材库读取失败，已暂停写入。请检查 assets.json。", "Cannot read assets.json. Saving is disabled.")).Style(label)
		return
	}
	ui.Row().Style(row).Children(func() {
		section(bi("素材库", "Media library"))
		ui.Spacer()
		button(bi("导入素材", "Add media")).OnClick(func() { d.importAsset(nil) })
	})
	ui.Text(bi("只引用本机文件。替换或移除条目不改原文件，已保存的方案仍引用原路径。", "Files stay in place. Replacing or removing a listing leaves saved profiles linked to their original paths.")).Style(hint)
	query := ui.NewSignal("")
	visible := ui.NewMemoFunc(func() []prefs.Asset {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return d.assets.Get()
		}
		return slices.DeleteFunc(slices.Clone(d.assets.Get()), func(a prefs.Asset) bool {
			return !strings.Contains(strings.ToLower(a.Name), q) && !strings.Contains(strings.ToLower(filepath.Base(a.File)), q)
		})
	}, slices.Equal[[]prefs.Asset])
	ui.Show(func() bool { return len(d.assets.Get()) > 2 || query.Get() != "" }, func() {
		name := bi("搜索素材或文件名", "Search media or filename")
		ui.Row().Style(row).Children(func() {
			ui.TextInput(query).Label(name).Placeholder(name).Style(s.Width(0), s.Grow(1), s.Height(34))
			iconButton(bi("清空搜索", "Clear search"), closeIcon, func() { query.Set("") }).Disabled(func() bool { return query.Get() == "" })
		})
		ui.Show(func() bool { return len(visible.Get()) == 0 }, func() { ui.Text(bi("没有匹配的素材", "No matching media")).Style(label) })
	})
	ui.For(visible.Get, func(a prefs.Asset) string { return a.Name }, d.assetRow)
}
func (d *dashboard) assetRow(a prefs.Asset) {
	remove := ui.NewSignal(false)
	mutate := func(del bool, name string) bool {
		items := slices.Clone(d.assets.Peek())
		i := slices.Index(items, a)
		if i < 0 {
			return false
		}
		if del {
			items = slices.Delete(items, i, i+1)
		} else {
			items[i].Name = name
		}
		return d.saveAssets(items)
	}
	rename := d.nameDialog(bi("重命名素材", "Rename media"), a.Name, 80, func(v string) bool { return mutate(false, v) })
	ui.AlertDialog(remove, bi("移除素材", "Remove media"), bi("仅删除素材库记录，原文件和方案会保留。", "Only the listing will be removed. Files and profiles will be kept."), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: tr("确认删除"), Destructive: true, OnClick: func() { mutate(true, "") }})
	ui.Column().Style(s.Padding(10), s.Gap(8), s.Background(soft), s.Radius(10)).Children(func() {
		ui.Row().Style(row).Children(func() {
			showThumb(a.Thumbnail, photoIcon)
			ui.Column().Style(s.Gap(3), s.Width(0), s.Grow(1)).Children(func() {
				ui.Text(a.Name).Tooltip(a.File).Style(strong, s.SingleLine(true))
				desc := strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.File), "."))
				if missingFile(a.File) {
					desc = bi("文件缺失", "Missing file")
				}
				ui.Text(func() string {
					count := 0
					for _, p := range d.profiles.Get() {
						if refers(p, a.File) {
							count++
						}
					}
					return fmt.Sprintf(bi("%s · %d 个方案引用", "%s · %d profiles"), desc, count)
				}).Style(hint)
			})
		})
		ui.Row().Style(row, s.Gap(5), s.Wrap(true)).Children(func() {
			action := func(label string, f func()) { button(label).Style(s.Padding(0, 7)).OnClick(f) }
			action(tr("应用"), func() { d.chooseFile(a.File) })
			action(bi("加到图层", "Layer"), func() {
				d.checkFile(a.File, func(_ *image.RGBA) { l := prefs.NewLayer(prefs.MediaLayer); l.File = a.File; d.addLayer(l) })
			})
			action(bi("重命名", "Rename"), rename)
			action(bi("替换", "Replace"), func() { d.importAsset(&a) })
			action(bi("移除", "Remove"), func() { remove.Set(true) })
		})
	})
}

func uniqueName(stem string, limit int, exists func(string) bool) string {
	runes := []rune(strings.TrimSpace(stem))
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf(" (%d)", n)
		}
		v := string(runes[:min(len(runes), limit-len(suffix))]) + suffix
		if !exists(v) {
			return v
		}
	}
}
