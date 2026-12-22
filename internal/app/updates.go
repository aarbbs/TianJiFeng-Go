package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
	notify, notes       *ui.Signal[bool]
	channel, route      *ui.Signal[int]
	seen, notified      *ui.Signal[string]
	source              *updates.Source
	notifyDesktop       func(string)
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
	return &updateUI{auto: ui.NewSignal(!disabled), busy: ui.NewSignal(false), details: ui.NewSignal(false), current: ui.NewSignal(false),
		notify: ui.NewSignal(!opt.NoNotify), notes: ui.NewSignal(!opt.NoNotes), channel: ui.NewSignal(opt.Channel), route: ui.NewSignal(opt.Route),
		seen: ui.NewSignal(opt.LastVersion), notified: ui.NewSignal(opt.Notified), message: ui.NewSignal(message), release: ui.NewSignal(updates.Release{})}
}

func (u *updateUI) showDetails(current bool) { u.current.Set(current); u.details.Set(true) }
func (u *updateUI) shown() updates.Release {
	if u.current.Get() {
		return updates.Release{}
	}
	return u.release.Get()
}

func (u *updateUI) options() prefs.UpdateOptions {
	return prefs.UpdateOptions{NoNotify: !u.notify.Get(), NoNotes: !u.notes.Get(), Channel: u.channel.Get(), Route: u.route.Get(), LastVersion: u.seen.Get(), Notified: u.notified.Get()}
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

func checkRelease(ctx context.Context, source *updates.Source, beta bool) (updates.Release, *mygo.Update, error) {
	exe, _ := os.Executable()
	if installed(exe) && mygo.Updater.Enabled() {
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
	c.After(time.Second, func() {
		old := u.seen.Peek()
		if old != "" && mygo.CompareUpdateVersions(prefs.Version, old) > 0 {
			if u.notes.Peek() {
				d.tab.Set(4)
				u.showDetails(true)
			} else {
				d.notice.Set(tr("更新完成"))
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
	u.check = func() {
		if u.busy.Peek() {
			return
		}
		u.busy.Set(true)
		u.say("正在检查更新…")
		beta := u.channel.Peek() == 1
		source := &updates.Source{Repo: updates.Repository, Proxy: u.route.Peek() == 1}
		go func() {
			ctx, cancel := context.WithTimeout(d.ctx, 4*time.Minute)
			defer cancel()
			rel, up, err := checkRelease(ctx, source, beta)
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
				if beta != (u.channel.Peek() == 1) || source.Proxy != (u.route.Peek() == 1) {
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
					u.details.Set(false)
					u.message.Set(updateMessage{"已是最新版本 · GitHub · ", time.Now().Format("01-02 15:04"), ""})
				case cached:
					u.message.Set(updateMessage{"已下载 v", rel.Version, "，确认后验签并安装。"})
				case up != nil:
					u.message.Set(updateMessage{"发现 v", rel.Version, "，安装前将验证发布签名。"})
				default:
					u.message.Set(updateMessage{"发现 v", rel.Version, "，请前往发布页下载。"})
				}
				if changed && rel.Version != "" {
					d.notice.Set(tr("发现 v") + rel.Version + tr("，请在系统设置中查看"))
					if u.notify.Peek() && u.notified.Peek() != rel.Version && u.notifyDesktop != nil {
						u.notifyDesktop(rel.Version)
						u.notified.Set(rel.Version)
					}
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
	schedule(time.Minute)
	ui.Watch(u.auto.Get, func(bool, bool) { schedule(time.Minute) })
	ui.Watch(func() [2]int { return [2]int{u.channel.Get(), u.route.Get()} }, func(v, old [2]int) {
		if v == old {
			return
		}
		u.release.Set(updates.Release{})
		u.details.Set(false)
		u.signed = nil
		u.say("尚未检查")
		schedule(time.Minute)
	})
}

func (d *dashboard) updatePane() {
	u := d.updates
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(row).Children(func() {
			section(tr("软件更新"))
			ui.Text("v" + prefs.Version).Style(hint)
			ui.Spacer()
			if updates.Configured(updates.Repository) {
				ui.Button(tr("检查更新")).Disabled(u.busy.Get).OnClick(func() {
					if u.check != nil {
						u.check()
					}
				})
			}
		})
		ui.Text(func() string { return u.message.Get().text() }).Style(hint)
		if !updates.Configured(updates.Repository) {
			return
		}
		toggle(tr("自动检查更新"), u.auto)
		toggle(tr("有新版时发送通知"), u.notify)
		toggle(tr("升级后显示更新内容"), u.notes)
		choice(tr("通道"), u.channel, tr("稳定版"), tr("含测试版"))
		if exe, _ := os.Executable(); installed(exe) {
			choice(tr("下载线路"), u.route, "GitHub", "gh-proxy.com")
			ui.Show(func() bool { return u.route.Get() == 1 }, func() {
				ui.Text(tr("第三方代理可见 IP 和文件名。更新包安装前必须通过签名验证。")).Style(hint)
			})
		}
		ui.Button(tr("查看本版本更新")).OnClick(func() { u.showDetails(true) })
		ui.Show(func() bool { return u.release.Get().Version != "" }, func() {
			ui.Button(tr("查看更新内容")).Disabled(u.busy.Get).OnClick(func() { u.showDetails(false) })
		})
		ui.Dialog(u.details, func(box ui.Element) {
			box.Style(s.Width(540), s.Height(375), s.Gap(12))
			ui.Text(func() string { return tr("天极风 Go  v") + displayVersion(u.shown()) }).Style(strong)
			ui.ScrollView().Style(s.Height(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					if u.shown().Version == "" {
						return tr("新增 PawnIO 授权引导，扩展系统设置页面，减少表盘切换时的 USB 扫描。关闭主窗口后继续在托盘推屏。")
					}
					notes := []rune(strings.TrimSpace(u.release.Get().Notes))
					if len(notes) == 0 {
						return tr("发布者未提供更新说明。")
					}
					if len(notes) > 5000 {
						return string(notes[:5000]) + "…"
					}
					return string(notes)
				})
			})
			ui.Row().Style(row).Children(func() {
				ui.Button(tr("稍后")).OnClick(func() { u.details.Set(false) })
				ui.Spacer()
				ui.Button(tr("前往发布页")).OnClick(func() {
					if p := updates.Page(updates.Repository, "v"+displayVersion(u.shown())); p != "" {
						mygo.Shell.OpenExternal(p)
					}
				})
				if u.signed != nil && !u.current.Peek() {
					ui.PrimaryButton(tr("验证并重启更新")).Disabled(u.busy.Get).OnClick(func() { u.install() })
				}
			})
		})
	})
}

func displayVersion(r updates.Release) string {
	if r.Version != "" {
		return r.Version
	}
	return prefs.Version
}
