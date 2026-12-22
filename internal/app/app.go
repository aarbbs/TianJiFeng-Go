package app

import (
	"context"
	"log"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/brand"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

const appName = "天极风 Go"

var previewCheck bool

func ready() {
	r := render.New()
	path := prefs.Path()
	cfg := prefs.Restore(path, prefs.Settings{Rotation: 270, Brightness: 100, Sensors: prefs.Sensors{Source: prefs.PawnIO}})
	setLanguage(cfg.Language)
	if previewCheck {
		cfg.Theme = prefs.Dual
		cfg.Sensors.Source = prefs.Auto
	}
	current := cfg
	worker := newEngine(r, cfg)
	if previewCheck {
		worker.log.dir = ""
		worker.autoStart = false
		worker.open = nil
	}
	first := sensors.EmptySample(time.Now())
	d := newDashboard(cfg, status{Sample: first, Preview: r.Render(first, 0)})
	d.kernel = &worker.kernel
	d.loadLibrary(prefs.LibraryPath())
	ctx, cancel := context.WithCancel(context.Background())
	d.ctx = ctx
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
	d.updates.notifyDesktop = func(version string) {
		if win == nil || win.IsFocused() {
			return
		}
		n := mygo.NewNotification(mygo.NotificationOptions{Title: tr(appName), Body: tr("发现 v") + version + tr("，请在系统设置中查看")})
		n.OnClick(func() { show(); d.tab.Set(4); d.updates.showDetails(false) })
		_ = n.Show()
	}
	d.login = ui.NewSignal(mygo.App.OpenAtLogin())
	var cancelSave func()
	saved := cfg
	flush := func() {
		if !previewCheck && path != "" && current != saved {
			if err := prefs.Save(path, current); err != nil {
				log.Print(err)
				return
			}
			saved = current
		}
	}
	d.change = func(cfg prefs.Settings) {
		current = cfg
		latest(worker.changes, cfg)
		if cancelSave != nil {
			cancelSave()
		}
		cancelSave = ui.Current().After(600*time.Millisecond, flush)
	}
	hidden := tray != nil && mygo.App.WasOpenedAtLogin()
	if hidden {
		latest(worker.visible, false)
	}
	d.request = func(a action) { worker.actions <- a }
	var done chan struct{}
	win = mygo.NewWindow(mygo.WindowOptions{
		Title: tr(appName), Hidden: hidden, Width: windowW, Height: windowH, StateKey: mainWindowKey(previewCheck),
		TitleBarStyle: mygo.TitleBarHidden, MinWidth: minWindowW, MinHeight: minWindowH,
		Content: ui.View(func() {
			d.view()
			ui.Watch(d.language.Get, func(v, _ int) {
				if win != nil {
					win.SetTitle(tr(appName))
				}
			})
			d.resumeKernel()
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
			var displayed status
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
	win.OnHide(func() { latest(worker.visible, false) })
	win.OnMinimize(func() { latest(worker.visible, false) })
	win.OnShow(func() { latest(worker.visible, true) })
	win.OnRestore(func() { latest(worker.visible, true) })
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
	debug.SetMemoryLimit(24 << 20)
	debug.SetGCPercent(50)
	mygo.App.SetName(appName)
	if path := prefs.Path(); path != "" && !previewCheck {
		mygo.App.SetWindowStateStore(prefs.WindowStore[mygo.WindowState]{Path: filepath.Join(filepath.Dir(path), "window-state.json")})
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.WhenReady(ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
