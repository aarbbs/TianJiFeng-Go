package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
)

var titles = map[int]string{prefs.Layers: "图层画布", prefs.Dual: "双环仪表", prefs.Clock: "数字时钟", prefs.Overview: "性能方格", prefs.Stripes: "负载条", prefs.Custom: "媒体表盘"}

func (d *dashboard) loadLibrary(path string) {
	items, err := prefs.ReadLibrary(path)
	if err != nil {
		d.libraryError = true
		return
	}
	d.libraryPath = path
	d.profiles.Set(items)
}

func (d *dashboard) saveProfiles(items []prefs.Profile, message string) bool {
	if d.libraryError {
		return false
	}
	if err := prefs.WriteLibrary(d.libraryPath, items); err != nil {
		d.notice.Set(tr(err.Error()))
		return false
	}
	d.profiles.Set(items)
	d.notice.Set(message)
	d.profileName.Set("")
	return true
}

func (d *dashboard) applyProfile(p prefs.Profile) {
	d.candidate.Set(nil)
	d.theme.Set(p.Theme)
	if p.Theme == prefs.Layers {
		d.layers.set(p.Canvas, -1)
		d.tab.Set(layersTab)
	}
	if p.Theme == prefs.Custom {
		d.media.Set(p.Media.File)
		d.fit.Set(p.Media.Fit)
		d.rate.Set(p.Media.Rate)
		d.once.Set(p.Media.Once)
		if p.Name == "" {
			return
		}
		d.overlay.Set(p.Style.Overlay)
		d.placement.Set(p.Style.Placement)
	}
	d.brightness.Set(float64(p.Brightness))
	d.palette.Set(p.Style.Palette)
	d.hideSeconds.Set(p.Style.HideSeconds)
	d.notice.Set(tr("已应用「") + p.Name + tr("」"))
}

func (d *dashboard) snapshot(name string) prefs.Profile {
	p := prefs.Snapshot(name, d.config())
	p.Thumbnail = thumbnail(d.previewImage)
	return p
}
func profileMissing(p prefs.Profile) bool {
	if p.Theme == prefs.Custom {
		return missingFile(p.Media.File)
	}
	if p.Canvas != nil {
		for _, l := range p.Canvas.Items {
			if l.Kind == prefs.MediaLayer && (l.File == "" || missingFile(l.File)) {
				return true
			}
		}
	}
	return false
}
func (d *dashboard) newProfile(blank bool) {
	name := strings.TrimSpace(d.profileName.Peek())
	if name == "" {
		name = bi("画面副本", "Copy")
		if blank {
			name = bi("空白画布", "Blank canvas")
		}
		name = uniqueName(name, 40, func(v string) bool {
			return slices.ContainsFunc(d.profiles.Peek(), func(p prefs.Profile) bool { return strings.EqualFold(p.Name, v) })
		})
	}
	p := d.snapshot(name)
	if blank {
		cfg := d.config()
		cfg.Theme = prefs.Layers
		cfg.Canvas = &prefs.Canvas{Version: 1}
		p = prefs.Snapshot(name, cfg)
	}
	if d.saveProfiles(append([]prefs.Profile{p}, d.profiles.Peek()...), bi("已创建方案", "Profile created")) {
		d.search.Set("")
		if blank {
			d.applyProfile(p)
		}
	}
}
func (d *dashboard) profileList() []prefs.Profile {
	query := strings.ToLower(strings.TrimSpace(d.search.Get()))
	list := slices.Clone(d.profiles.Get())
	if query != "" {
		list = slices.DeleteFunc(list, func(p prefs.Profile) bool { return !strings.Contains(strings.ToLower(p.Name), query) })
	}
	mode := d.sortProfiles.Get()
	if mode != 0 {
		slices.SortStableFunc(list, func(a, b prefs.Profile) int {
			if mode == 2 && a.Theme != b.Theme {
				return a.Theme - b.Theme
			}
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	return list
}

func (d *dashboard) saveAs(name string) bool {
	p := d.snapshot(name)
	if !d.saveProfiles(append([]prefs.Profile{p}, d.profiles.Peek()...), tr("已保存「")+p.Name+tr("」")) {
		return false
	}
	d.search.Set("")
	return true
}

func (d *dashboard) quickSave() {
	title := bi("保存方案", "Save profile")
	open := ui.NewSignal(false)
	show := func() {
		if !d.libraryError {
			open.Set(true)
		} else {
			d.tab.Set(profilesTab)
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyS, show)
	actionButton(title, bookIcon).Tooltip(title + "  Ctrl+S").OnClick(show).Style(s.TextColor(accent))
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(22), s.Gap(14), s.Background(surface), s.TextColor(foreground))
		section(tr("保存当前画面"))
		name := ui.NewSignal(uniqueName(tr(titles[d.theme.Peek()]), 40, func(v string) bool {
			return slices.ContainsFunc(d.profiles.Peek(), func(p prefs.Profile) bool { return strings.EqualFold(p.Name, v) })
		}))
		failed := ui.NewSignal("")
		empty := func() bool { return strings.TrimSpace(name.Get()) == "" }
		save := func() {
			if empty() {
				return
			}
			if d.saveAs(name.Peek()) {
				open.Set(false)
			} else {
				failed.Set(d.notice.Peek())
			}
		}
		ui.TextInput(name).MaxLength(40).SetTextSelection(0, len([]rune(name.Peek()))).OnSubmit(save).Label(tr("方案名称")).Placeholder(tr("输入方案名称")).AutoFocus().Style(s.Height(36))
		ui.Text(tr("保存样式、亮度和本机媒体路径，保留设备设置。")).Style(hint)
		ui.Show(func() bool { return failed.Get() != "" }, func() { ui.Text(failed.Get).Style(label, s.TextColor(s.Palette.Danger)) })
		ui.Row().Style(row, s.Justify(s.End)).Children(func() {
			button(tr("取消")).OnClick(func() { open.Set(false) })
			primary(tr("另存为")).Disabled(empty).OnClick(save)
		})
	})
}

func (d *dashboard) libraryPane() {
	pane(func() {
		if d.libraryError {
			ui.Text(tr("方案文件读取失败。为保护已有内容，已暂停写入。请检查 profiles.json。")).Style(label)
			return
		}
		ui.Row().Style(row, s.Wrap(true), s.Gap(6)).Children(func() {
			section(tr("保存当前画面"))
			ui.Spacer()
			button(bi("新建空白", "New canvas")).OnClick(func() { d.newProfile(true) })
			button(bi("复制当前", "Duplicate")).OnClick(func() { d.newProfile(false) })
		})
		ui.Row().Style(row).Children(func() {
			save := func() {
				if strings.TrimSpace(d.profileName.Peek()) != "" {
					d.saveAs(d.profileName.Peek())
				}
			}
			ui.TextInput(d.profileName).MaxLength(40).OnSubmit(save).Placeholder(tr("输入方案名称")).Label(tr("方案名称")).Style(s.Grow(1), s.Width(0), s.Height(34), s.FontSize(13))
			primary(tr("另存为")).Disabled(func() bool { return strings.TrimSpace(d.profileName.Get()) == "" }).OnClick(save)
		})
		ui.Text(tr("保存样式、亮度和本机媒体路径，保留设备设置。")).Style(hint)
		rule()
		ui.Text(func() string { return fmt.Sprintf(tr("已保存  ·  %d"), len(d.profiles.Get())) }).Style(strong)
		ui.Show(func() bool { return len(d.profiles.Get()) == 0 }, func() {
			ui.Column().Style(s.Background(soft), s.Padding(24, 12), s.Gap(10), s.Radius(12), s.Align(s.Center)).Children(func() {
				icon(layersIcon, 30).Style(s.TextColor(accent))
				ui.Text(tr("还没有保存方案")).Style(strong)
				ui.Text(tr("在表盘或媒体页调好画面，再为它命名。")).Style(hint)
			})
		})
		ui.Show(func() bool { return len(d.profiles.Get()) > 0 }, func() {
			ui.Row().Style(row).Children(func() {
				ui.TextInput(d.search).Placeholder(bi("搜索方案", "Search profiles")).Label(bi("搜索方案", "Search profiles")).Style(s.Width(0), s.Grow(1), s.Height(34))
				optionDropdown(bi("排序", "Sort"), d.sortProfiles, bi("保存顺序", "Saved order"), bi("按名称", "Name"), bi("按类型", "Type")).Style(s.Width(115))
			})
		})
		visible := ui.NewMemoFunc(d.profileList, slices.Equal[[]prefs.Profile])
		ui.Show(func() bool { return len(d.profiles.Get()) > 0 && len(visible.Get()) == 0 }, func() {
			ui.Text(bi("没有匹配的方案", "No matching profiles")).Style(label)
			button(bi("清空搜索", "Clear search")).OnClick(func() { d.search.Set("") })
		})
		ui.For(visible.Get, func(p prefs.Profile) string { return p.Name }, d.profileRow)
	})
}

func (d *dashboard) profileRow(p prefs.Profile) {
	updating, removing := ui.NewSignal(false), ui.NewSignal(false)
	rename := d.nameDialog(bi("重命名方案", "Rename profile"), p.Name, 40, func(name string) bool {
		items := slices.Clone(d.profiles.Peek())
		i := slices.Index(items, p)
		if i < 0 {
			return false
		}
		items[i].Name = name
		return d.saveProfiles(items, bi("方案已重命名", "Profile renamed"))
	})
	edit := func(remove bool) {
		items := slices.Clone(d.profiles.Peek())
		i := slices.Index(items, p)
		if i < 0 {
			return
		}
		if remove {
			d.saveProfiles(slices.Delete(items, i, i+1), tr("已删除方案"))
			return
		}
		items[i] = d.snapshot(p.Name)
		d.saveProfiles(items, tr("已更新「")+p.Name+tr("」"))
	}
	ui.AlertDialog(updating, tr("更新方案"), tr("用当前画面覆盖「")+p.Name+tr("」？"), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: tr("确认更新"), Destructive: true, OnClick: func() { edit(false) }})
	ui.AlertDialog(removing, tr("删除方案"), tr("删除「")+p.Name+tr("」？媒体原文件会保留。"), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: tr("确认删除"), Destructive: true, OnClick: func() { edit(true) }})
	ui.Column().Style(s.Padding(12), s.Background(soft), s.Radius(10), s.Gap(9)).Children(func() {
		ui.Row().Style(row).Children(func() {
			showThumb(p.Thumbnail, layersIcon)
			ui.Text(p.Name).Tooltip(p.Name).Style(strong, s.SingleLine(true), s.Width(0), s.Grow(1))
			ui.Text(func() string {
				if p.Matches(d.config()) {
					return tr("当前画面")
				}
				return ""
			}).Style(hint, s.TextColor(accent))
		})
		detail := fmt.Sprintf("%s  ·  %d%%  ·  %s", tr(titles[p.Theme]), p.Brightness, []string{tr("薄荷"), tr("冰橙"), tr("日落"), tr("黑白")}[p.Style.Palette])
		if p.Theme == prefs.Layers && p.Canvas != nil {
			detail += fmt.Sprintf(bi(" · %d 层", " · %d layers"), len(p.Canvas.Items))
		}
		if p.Theme == prefs.Custom {
			detail += " · " + filepath.Base(p.Media.File)
		}
		if profileMissing(p) {
			ui.Text(bi("有素材缺失，请重新关联后更新方案", "Missing media. Relink and update this profile.")).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		}
		ui.Text(detail).Tooltip(detail).Style(hint, s.SingleLine(true))
		ui.Row().Style(row).Children(func() {
			button(tr("应用")).Style(s.Padding(0, 7)).OnClick(func() {
				if p.Theme == prefs.Custom {
					d.tab.Set(mediaTab)
					d.tryMedia(p)
					return
				}
				d.applyProfile(p)
			})
			button(tr("更新")).Style(s.Padding(0, 7)).OnClick(func() { updating.Set(true) })
			button(bi("重命名", "Rename")).Style(s.Padding(0, 6)).OnClick(rename)
			ui.Spacer()
			button(tr("删除")).Style(s.Padding(0, 7), s.TextColor(s.Palette.Danger)).OnClick(func() { removing.Set(true) })
		})
	})
}
