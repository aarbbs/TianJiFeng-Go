package app

import (
	"context"
	"log"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"tianjifeng/internal/brand"
	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

const appName = "天极风 Go"

var previewCheck bool

func memoryLimit(cfg prefs.Settings) int64 {
	const normal = 24 << 20
	if cfg.Theme == prefs.Layers && cfg.Canvas.HasText() {
		return normal + 24<<20
	}
	if cfg.Theme == prefs.Custom && media.IsMovie(cfg.Media.File) {
		// Leave room for the compressed frames without continuously forcing GC.
		return normal + media.LoopBudget
	}
	return normal
}

func ready(relaunched bool) {
	path := prefs.Path()
	cfg := prefs.Restore(path, prefs.Settings{Rotation: 270, Brightness: 100, Sensors: prefs.Sensors{Source: prefs.PawnIO}})
	login := mygo.App.WasOpenedAtLogin()
	quit, declined := requestElevation(cfg, previewCheck, windows.GetCurrentProcessToken().IsElevated(), relaunched, login, elevate)
	if quit {
		mygo.App.Quit()
		return
	}
	r := render.New()
	setLanguage(cfg.Language)
	if previewCheck {
		cfg.Theme = prefs.Dual
		cfg.Sensors.Source = prefs.Auto
	}
	debug.SetMemoryLimit(memoryLimit(cfg))
	current := cfg
	worker := newEngine(r, cfg)
	if previewCheck {
		worker.log.dir = ""
		worker.autoStart = false
		worker.open = nil
	}
	first := sensors.EmptySample(time.Now())
	d := newDashboard(cfg, status{Sample: first, Preview: r.Base})
	d.guide.declined.Set(declined)
	d.guide.elevate = func() error { return elevate(false) }
	d.guide.quit = mygo.App.Quit
	d.kernel = &worker.kernel
	d.loadLibrary(prefs.LibraryPath())
	d.loadAssets(prefs.LibraryPath())
	ctx, cancel := context.WithCancel(context.Background())
	d.ctx = ctx
	if !previewCheck {
		d.art.jobs = worker.artJobs
	}
	var win *mygo.Window
	show := func() {
		win.Show()
		if win.IsMinimized() {
			win.Restore()
		}
		win.Focus()
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: brand.PNG(32), ToolTip: appName})
	if err == nil {
		d.hide = func() { win.Hide() }
		tray.OnClick(show)
		tray.OnRightClick(func() {
			menu := mygo.NewMenu([]*mygo.MenuItem{
				{Label: tr("显示主窗口"), Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
				{Label: tr("退出"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			})
			tray.SetMenu(menu)
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
	}
	d.updates.notifyDesktop = func(version string) bool {
		if win == nil || win.IsFocused() {
			return false
		}
		n := mygo.NewNotification(mygo.NotificationOptions{Title: tr(appName), Body: tr("发现 v") + version + tr("，请在系统设置中查看")})
		n.OnClick(func() {
			show()
			d.tab.Set(systemTab)
			if !d.updates.details.Peek() {
				d.updates.showDetails(false)
			}
		})
		return n.Show() == nil
	}
	d.login = ui.NewSignal(mygo.App.OpenAtLogin())
	var cancelSave func()
	saved := cfg
	if !previewCheck && path != "" {
		d.saveNow = func(next prefs.Settings) error {
			if err := prefs.Save(path, next); err != nil {
				d.saveFailed.Set(true)
				return err
			}
			d.saveFailed.Set(false)
			current, saved = next, next
			return nil
		}
	}
	flush := func() {
		if d.saveNow != nil && current != saved {
			if err := d.saveNow(current); err != nil {
				log.Print("无法保存设置，请检查配置目录。")
			}
		}
	}
	d.change = func(cfg prefs.Settings) {
		if memoryLimit(cfg) != memoryLimit(current) {
			debug.SetMemoryLimit(memoryLimit(cfg))
		}
		current = cfg
		latest(worker.changes, displayRequest{cfg, d.candidate.Peek()})
		if cancelSave != nil {
			cancelSave()
		}
		cancelSave = ui.Current().After(600*time.Millisecond, flush)
	}
	hidden := tray != nil && login
	var displayed status
	setVisible := func(visible bool) {
		if visible == !hidden {
			return
		}
		hidden = !visible
		if hidden {
			d.releasePreview()
			displayed = status{}
		}
		latest(worker.visible, visible)
	}
	if hidden {
		d.releasePreview()
		latest(worker.visible, false)
	}
	d.request = func(a action) { worker.actions <- a }
	var done chan struct{}
	win = mygo.NewWindow(mygo.WindowOptions{
		Title: tr(appName), Hidden: hidden, Width: windowW, Height: windowH, StateKey: mainWindowKey(previewCheck),
		TitleBarStyle: mygo.TitleBarHidden, MinWidth: minWindowW, MinHeight: minWindowH,
		Content: ui.View(func() {
			d.view()
			latest(worker.details, d.tab.Peek() == sensorsTab)
			ui.Watch(func() bool { return d.tab.Get() == sensorsTab }, func(details, _ bool) {
				latest(worker.details, details)
			})
			ui.Watch(d.language.Get, func(v, _ int) {
				if win != nil {
					win.SetTitle(tr(appName))
				}
			})
			if declined {
				// A cancelled launch must not immediately trigger another UAC prompt.
				d.notice.Set(tr("未获得管理员权限，本次以普通权限运行。"))
			} else {
				d.resumeKernel()
			}
			ui.Watch(d.login.Get, func(now, previous bool) {
				if mygo.App.OpenAtLogin() == now {
					return
				}
				if err := mygo.App.SetOpenAtLogin(now); err != nil {
					d.login.Set(previous)
					d.notice.Set(tr("无法更新登录启动项"))
				}
			})
			c := ui.Current()
			// Coalesce unpainted frames if the window is hidden or busy.
			pending := make(chan status, 1)
			worker.post = func(st status) {
				select {
				case old := <-pending:
					worker.recycle(old)
					st.Completed = st.Completed || old.Completed
					pending <- st
				default:
					pending <- st
					c.Post(func() {
						next := <-pending
						if hidden || next.Preview == nil {
							d.finishSelection(next)
							if next.Completed {
								d.busy.Set(false)
							}
							return
						}
						d.update(next)
						worker.recycle(displayed)
						displayed = next
					})
				}
			}
			done = make(chan struct{})
			go func() { defer close(done); worker.run(ctx) }()
		}),
	})
	if d.hide != nil && !previewCheck {
		win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				d.hide()
			}
		})
	}
	win.OnHide(func() { setVisible(false) })
	win.OnMinimize(func() { setVisible(false) })
	win.OnShow(func() { setVisible(true) })
	win.OnRestore(func() { setVisible(true) })
	mygo.Updater.ConfirmStart()
	mygo.App.OnSecondInstance(func([]string, string) { show() })
	mygo.App.OnWindowAllClosed(mygo.App.Quit)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		cancel()
		if done != nil {
			<-done
		}
		if tray != nil {
			tray.Destroy()
		}
		flush()
	})
}

func mainWindowKey(preview bool) string {
	if preview {
		return ""
	}
	return "dashboard"
}

func Run() {
	debug.SetMemoryLimit(memoryLimit(prefs.Settings{}))
	debug.SetGCPercent(50)
	mygo.App.SetName(appName)
	if path := prefs.Path(); path != "" && !previewCheck {
		mygo.App.SetWindowStateStore(prefs.WindowStore[mygo.WindowState]{Path: filepath.Join(filepath.Dir(path), "window-state.json")})
	}
	relaunched := waitForLauncher()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.WhenReady(func() { ready(relaunched) })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
