package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/updates"
)

// Keep translatable parts separate so changes to the UI language also
// update the most recent result, without making another network request.
type updateMessage struct{ prefix, value, suffix string }

func (m updateMessage) text() string  { return tr(m.prefix) + m.value + tr(m.suffix) }
func (u *updateUI) say(prefix string) { u.message.Set(updateMessage{prefix: prefix}) }

type updateUI struct {
	current             *ui.Signal[bool]
	inApp               bool
	star                *ui.Signal[bool]
	proxy, lastStarDay  *ui.Signal[string]
	notify, notes       *ui.Signal[bool]
	channel, route      *ui.Signal[int]
	seen, notified      *ui.Signal[string]
	source              *updates.Source
	notifyDesktop       func(string) bool
	auto, busy, details *ui.Signal[bool]
	message             *ui.Signal[updateMessage]
	release             *ui.Signal[updates.Release]
	signed              *mygo.Update
	check, install      func()
}

func newUpdates(disabled bool, opt prefs.UpdateOptions) *updateUI {
	message := updateMessage{prefix: "尚未检查"}
	if !updates.Configured(updates.Repository) {
		message = updateMessage{prefix: "此构建未指定更新仓库，不会联网检查。"}
	}
	return &updateUI{
		inApp:       canInstall(),
		star:        ui.NewSignal(!opt.NoStar),
		lastStarDay: ui.NewSignal(opt.LastStarDay),
		proxy:       ui.NewSignal(opt.Proxy),
		auto:        ui.NewSignal(!disabled),
		busy:        ui.NewSignal(false),
		details:     ui.NewSignal(false),
		current:     ui.NewSignal(false),
		notify:      ui.NewSignal(!opt.NoNotify),
		notes:       ui.NewSignal(!opt.NoNotes),
		channel:     ui.NewSignal(opt.Channel),
		route:       ui.NewSignal(opt.Route),
		seen:        ui.NewSignal(opt.LastVersion),
		notified:    ui.NewSignal(opt.Notified),
		message:     ui.NewSignal(message),
		release:     ui.NewSignal(updates.Release{}),
	}
}

func (u *updateUI) showDetails(current bool) {
	if !current && u.release.Peek().Version == "" {
		return
	}
	u.current.Set(current)
	u.details.Set(true)
}

func (u *updateUI) shown() updates.Release {
	if u.current.Get() {
		return updates.Release{}
	}
	return u.release.Get()
}

func (u *updateUI) options() prefs.UpdateOptions {
	return prefs.UpdateOptions{
		NoNotify: !u.notify.Get(), NoNotes: !u.notes.Get(), NoStar: !u.star.Get(),
		Channel: u.channel.Get(), Route: u.route.Get(), Proxy: u.proxy.Get(),
		LastVersion: u.seen.Get(), Notified: u.notified.Get(), LastStarDay: u.lastStarDay.Get(),
	}
}

// The standalone download has a versioned file name and no install manifest.
// It must never apply a directory update to the user's Downloads folder.
func installed(exe string) bool {
	if !strings.EqualFold(filepath.Base(exe), "TianJiFeng-Go.exe") {
		return false
	}
	contents, err := os.ReadFile(filepath.Join(filepath.Dir(exe), ".mygo-files"))
	return err == nil && strings.TrimSpace(string(contents)) == "TianJiFeng-Go.exe"
}

func canInstall() bool {
	exe, _ := os.Executable()
	return installed(exe) && mygo.Updater.Enabled()
}

func checkRelease(ctx context.Context, source *updates.Source, beta bool) (updates.Release, *mygo.Update, error) {
	if canInstall() {
		mygo.Updater.SetSource(source)
		mygo.Updater.SetPrereleases(beta)
		up, err := mygo.Updater.Check(ctx)
		if err != nil || up == nil {
			return updates.Release{}, nil, err
		}
		if mygo.CompareUpdateVersions(up.Version, prefs.Version) <= 0 {
			return updates.Release{}, nil, nil
		}
		return updates.Release{Version: up.Version, Notes: up.Notes, Page: updates.Page(updates.Repository, "v"+up.Version)}, up, nil
	}
	release, err := updates.Channel(ctx, updates.Repository, prefs.Version, beta)
	return release, nil, err
}

func (d *dashboard) watchUpdates() {
	u := d.updates
	if d.ctx == nil || previewCheck || !updates.Configured(updates.Repository) {
		return
	}
	c := ui.Current()
	u.watchStar()
	c.After(time.Second, func() {
		old := u.seen.Peek()
		if old != "" && mygo.CompareUpdateVersions(prefs.Version, old) > 0 {
			if u.notes.Peek() {
				d.tab.Set(systemTab)
				u.showDetails(true)
			} else {
				c.Toast(tr("更新完成"))
			}
		}
		u.seen.Set(prefs.Version)
	})
	var cancelTimer func()
	schedule := func(delay time.Duration) {
		if cancelTimer != nil {
			cancelTimer()
			cancelTimer = nil
		}
		if u.auto.Peek() && d.ctx.Err() == nil {
			cancelTimer = c.After(delay, func() { u.check() })
		}
	}
	type selection struct {
		channel, route int
		proxy          string
	}
	selected := func() selection { return selection{u.channel.Get(), u.route.Get(), u.proxy.Get()} }
	u.check = func() {
		if u.busy.Peek() {
			return
		}
		u.busy.Set(true)
		u.say("正在检查更新…")
		choice := ui.Untrack(selected)
		source := &updates.Source{Repo: updates.Repository, Route: choice.route, Proxy: choice.proxy}
		go func() {
			ctx, cancel := context.WithTimeout(d.ctx, 4*time.Minute)
			defer cancel()
			rel, up, err := checkRelease(ctx, source, choice.channel == 1)
			cached := false
			if err == nil && up != nil {
				c.Post(func() { u.say("发现新版本，正在下载…") })
				cached = source.Prefetch(ctx) == nil
			}
			if d.ctx.Err() != nil {
				return
			}
			c.Post(func() {
				u.busy.Set(false)
				if choice != ui.Untrack(selected) {
					source.Clean()
					schedule(time.Minute)
					return
				}
				if err != nil {
					u.say("检查失败，请检查网络及发布仓库。")
					schedule(6 * time.Hour)
					return
				}
				changed := u.release.Peek().Version != rel.Version
				u.source = source
				u.signed = up
				u.release.Set(rel)
				switch {
				case rel.Version == "":
					if !u.current.Peek() {
						u.details.Set(false)
					}
					u.message.Set(updateMessage{"已是最新版本 · GitHub · ", time.Now().Format("01-02 15:04"), ""})
				case cached:
					u.message.Set(updateMessage{"已下载 v", rel.Version, "，确认后验签并安装。"})
				case up != nil:
					u.message.Set(updateMessage{"发现 v", rel.Version, "，后台下载失败。确认后将重新下载并验签。"})
				default:
					u.message.Set(updateMessage{"发现 v", rel.Version, "，请前往发布页下载。"})
				}
				if changed && rel.Version != "" {
					d.notice.Set(tr("发现 v") + rel.Version + tr("，请在系统设置中查看"))
				}
				if rel.Version != "" && u.notify.Peek() && u.notified.Peek() != rel.Version && u.notifyDesktop != nil && u.notifyDesktop(rel.Version) {
					u.notified.Set(rel.Version)
				}
				schedule(24 * time.Hour)
			})
		}()
	}
	u.install = func() {
		up := u.signed
		source := u.source
		if up == nil || u.busy.Peek() {
			return
		}
		u.busy.Set(true)
		u.say("正在下载并验证签名…")
		u.details.Set(false)
		go func() {
			if source != nil {
				defer source.Clean()
			}
			ctx, cancel := context.WithTimeout(d.ctx, 10*time.Minute)
			defer cancel()
			last := -1
			err := up.Install(ctx, func(done, total int64) {
				if total <= 0 {
					return
				}
				pct := int(100 * done / total)
				if pct == last {
					return
				}
				last = pct
				c.Post(func() { u.message.Set(updateMessage{"正在下载并验证签名…", fmt.Sprintf(" %d%%", pct), ""}) })
			})
			if d.ctx.Err() != nil {
				return
			}
			c.Post(func() {
				if err != nil {
					u.busy.Set(false)
					u.say("未能完成下载、验签或安装，请稍后重试。")
					schedule(6 * time.Hour)
					return
				}
				u.say("更新完成，正在重启…")
				mygo.App.Relaunch()
			})
		}()
	}
	ui.Watch(u.auto.Get, func(bool, bool) { schedule(time.Minute) })
	previous := ui.Untrack(selected)
	ui.Watch(selected, func(v, _ selection) {
		if v == previous {
			return
		}
		previous = v
		if u.source != nil {
			u.source.Clean()
			u.source = nil
		}
		u.release.Set(updates.Release{})
		if !u.current.Peek() {
			u.details.Set(false)
		}
		u.signed = nil
		u.say("尚未检查")
		schedule(time.Minute)
	})
}

func displayVersion(r updates.Release) string {
	if r.Version != "" {
		return r.Version
	}
	return prefs.Version
}
