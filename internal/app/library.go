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

var titles = map[int]string{prefs.Dual: "双环仪表", prefs.Clock: "数字时钟", prefs.Overview: "性能方格", prefs.Stripes: "负载条", prefs.Custom: "媒体表盘"}

func (d *dashboard) loadLibrary(path string) {
	items, err := prefs.ReadLibrary(path)
	if err != nil {
		d.libraryError = true
		return
	}
	d.libraryPath = path
	d.profiles.Set(items)
}

func (d *dashboard) saveProfiles(items []prefs.Profile, message string) {
	if err := prefs.WriteLibrary(d.libraryPath, items); err != nil {
		d.notice.Set(err.Error())
		return
	}
	d.profiles.Set(items)
	d.notice.Set(message)
	d.profileName.Set("")
}

func (d *dashboard) applyProfile(p prefs.Profile) {
	d.theme.Set(p.Theme)
	d.brightness.Set(float64(p.Brightness))
	d.palette.Set(p.Style.Palette)
	d.hideSeconds.Set(p.Style.HideSeconds)
	if p.Theme == prefs.Custom {
		d.media.Set(p.Media.File)
		d.fit.Set(p.Media.Fit)
		d.rate.Set(p.Media.Rate)
		d.once.Set(p.Media.Once)
		d.overlay.Set(p.Style.Overlay)
		d.placement.Set(p.Style.Placement)
	}
	d.notice.Set(tr("已应用「") + p.Name + tr("」"))
}

func (d *dashboard) libraryPane() {
	pane(func() {
		if d.libraryError {
			ui.Text(tr("方案文件读取失败。为保护已有内容，已暂停写入。请检查 profiles.json。")).Style(label)
			return
		}
		section(tr("保存当前画面"))
		ui.Row().Style(row).Children(func() {
			ui.TextInput(d.profileName).Placeholder(tr("输入方案名称")).Label(tr("方案名称")).Style(s.Grow(1), s.Width(0), s.Height(34), s.FontSize(13))
			primary(tr("另存为")).Disabled(func() bool { return strings.TrimSpace(d.profileName.Get()) == "" }).OnClick(func() {
				p := prefs.Snapshot(d.profileName.Peek(), d.config())
				d.saveProfiles(append([]prefs.Profile{p}, d.profiles.Peek()...), tr("已保存「")+p.Name+tr("」"))
			})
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
		ui.For(d.profiles.Get, func(p prefs.Profile) string { return p.Name }, d.profileRow)
	})
}

func (d *dashboard) profileRow(p prefs.Profile) {
	updating, removing := ui.NewSignal(false), ui.NewSignal(false)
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
		items[i] = prefs.Snapshot(p.Name, d.config())
		d.saveProfiles(items, tr("已更新「")+p.Name+tr("」"))
	}
	ui.AlertDialog(updating, tr("更新方案"), tr("用当前画面覆盖「")+p.Name+tr("」？"), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: tr("确认更新"), Destructive: true, OnClick: func() { edit(false) }})
	ui.AlertDialog(removing, tr("删除方案"), tr("删除「")+p.Name+tr("」？媒体原文件会保留。"), ui.AlertButton{Label: tr("取消")}, ui.AlertButton{Label: tr("确认删除"), Destructive: true, OnClick: func() { edit(true) }})
	ui.Column().Style(s.Padding(12), s.Background(soft), s.Radius(10), s.Gap(9)).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(p.Name).Tooltip(p.Name).Style(strong, s.SingleLine(true), s.Width(0), s.Grow(1))
			ui.Text(func() string {
				if prefs.Snapshot(p.Name, d.config()) == p {
					return tr("当前画面")
				}
				return ""
			}).Style(hint, s.TextColor(accent))
		})
		detail := fmt.Sprintf("%s  ·  %d%%  ·  %s", tr(titles[p.Theme]), p.Brightness, []string{tr("薄荷"), tr("冰橙"), tr("日落"), tr("黑白")}[p.Style.Palette])
		if p.Theme == prefs.Custom {
			detail += "  ·  " + filepath.Base(p.Media.File)
		}
		ui.Text(detail).Tooltip(detail).Style(hint, s.SingleLine(true))
		ui.Row().Style(row).Children(func() {
			button(tr("应用")).OnClick(func() { d.applyProfile(p) })
			button(tr("更新")).OnClick(func() { updating.Set(true) })
			ui.Spacer()
			button(tr("删除")).Style(s.TextColor(s.Palette.Danger)).OnClick(func() { removing.Set(true) })
		})
	})
}
