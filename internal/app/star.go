package app

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/updates"
)

func toastViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.Position(s.Absolute), s.Right(24), s.Bottom(24), s.Gap(8), s.Align(s.End))
	}, func(t ui.ToastParts) {
		t.Root.Style(row, s.Direction(s.Horizontal), s.Padding(12), s.Radius(12), s.Background(surface), s.TextColor(foreground),
			s.BorderColor(border), s.BorderWidth(1), s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.Hex("#091F3433")}))
		if t.ID == "star" {
			icon(starIcon, 20).Style(s.TextColor(accent))
		}
		width := float32(320)
		if t.ID == "star" {
			width = 134
		}
		ui.Text(t.Title).Style(s.FontSize(13), s.MaxWidth(width))
		if t.Action != "" {
			t.ActionButton().Style(control, s.Padding(0, 8), s.TextColor(accent)).Children(func() {
				ui.Text(t.Action)
				icon(launchIcon, 14)
			})
		}
		t.CloseButton().Label(tr("关闭")).Style(controlShape, s.Width(26), s.Height(26), s.Padding(0), s.TextColor(quiet), hover).Children(func() { icon(closeIcon, 16) })
	})
}

func (u *updateUI) watchStar() {
	c := ui.Current()
	active, hidden := c.WindowActive(), c.WindowHidden()
	var cancel func()
	var remind func()
	remind = func() {
		if c.FocusInOverlay() {
			cancel = c.After(20*time.Second, remind)
			return
		}
		now := time.Now()
		today := now.Format(time.DateOnly)
		if today != u.lastStarDay.Peek() {
			u.lastStarDay.Set(today)
			c.AddToast(ui.Toast{ID: "star", Title: tr("喜欢天极风 Go？欢迎给项目点个 Star。"), Action: tr("前往 GitHub"),
				Timeout: 12 * time.Second, OnAction: func() {
					if mygo.Shell.OpenExternal("https://github.com/"+updates.Repository) != nil {
						c.Toast(tr("无法打开 GitHub"))
					}
				}})
		}
		tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 20, 0, now.Location())
		cancel = c.After(tomorrow.Sub(now), remind)
	}
	ui.Watch(func() bool { return u.star.Get() && active.Get() && !hidden.Get() && !u.details.Get() }, func(ready, _ bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if ready {
			cancel = c.After(20*time.Second, remind)
		} else {
			c.CloseToast("star")
		}
	})
}
