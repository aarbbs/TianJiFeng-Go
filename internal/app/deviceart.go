package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/deviceart"
	"tianjifeng/internal/panel"
)

func bi(zh, en string) string {
	if useEnglish.Load() {
		return en
	}
	return zh
}

type artJob struct {
	device   panel.Device
	clip     *deviceart.Clip
	progress func(deviceart.Stage)
	finish   func(error)
	ctx      context.Context
}

func (s *session) runArt(ctx context.Context, j artJob) {
	if s.port != nil || s.wanted || s.open == nil || ctx.Err() != nil || s.cfg.Preferred != "" && s.cfg.Preferred != j.device.Port {
		j.finish(errors.New("请先停止推屏并确认端口"))
		return
	}
	j.finish(deviceart.Run(j.ctx, j.device, j.clip, j.progress))
}

type artEditor struct {
	enabled, encoding, writing, confirm *ui.Signal[bool]
	slot, frames, fit, rotation         *ui.Signal[int]
	file, message                       *ui.Signal[string]
	clip                                *ui.Signal[*deviceart.Clip]
	cancel                              context.CancelFunc
	jobs                                chan artJob
	lookup                              func(string) (panel.Device, error)
	target                              panel.Device
	prepared                            *deviceart.Clip
}

func newArtEditor() *artEditor {
	return &artEditor{
		lookup:  deviceart.Target,
		enabled: ui.NewSignal(false), encoding: ui.NewSignal(false), writing: ui.NewSignal(false), confirm: ui.NewSignal(false),
		slot: ui.NewSignal(0), frames: ui.NewSignal(4), fit: ui.NewSignal(0), rotation: ui.NewSignal(0), file: ui.NewSignal(""), message: ui.NewSignal(""), clip: ui.NewSignal[*deviceart.Clip](nil),
	}
}
func (a *artEditor) busy() bool { return a.encoding.Get() || a.writing.Get() }
func (a *artEditor) reset() {
	a.clip.Set(nil)
	a.message.Set("")
	a.prepared = nil
	a.target = panel.Device{}
	a.confirm.Set(false)
}
func (a *artEditor) prepare(parent context.Context) {
	if a.busy() || parent == nil || !a.enabled.Peek() {
		return
	}
	a.reset()
	opts := deviceart.Options{Slot: deviceart.Startup, Frames: 1, File: a.file.Peek(), Fit: a.fit.Peek(), Rotation: a.rotation.Peek() * 90}
	if a.slot.Peek() == 1 {
		opts.Slot = deviceart.Standby
		opts.Frames = 1 + a.frames.Peek()
	}
	ctx, cancel := context.WithCancel(parent)
	a.cancel = cancel
	a.encoding.Set(true)
	a.message.Set(bi("正在转码并检查每一帧…", "Encoding and checking frames…"))
	host := ui.Current()
	go func() {
		c, err := deviceart.Prepare(ctx, opts)
		host.Post(func() {
			defer cancel()
			a.encoding.Set(false)
			a.message.Set("")
			if ctx.Err() != nil || !a.enabled.Peek() {
				return
			}
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					a.message.Set(bi("转码超时，请换用短片", "Encoding timed out. Try a shorter file."))
				} else {
					a.message.Set(tr(err.Error()))
				}
				return
			}
			a.clip.Set(c)
		})
	}()
}

func (d *dashboard) askArt(clip *deviceart.Clip) {
	a := d.art
	if !d.artIdle() || a.jobs == nil {
		return
	}
	dev, err := a.lookup(d.config().Preferred)
	if err != nil {
		a.message.Set(tr(err.Error()))
		return
	}
	if dev.Port != d.info.Peek().Port {
		a.message.Set(tr("屏幕已变化，请重新检测并确认端口"))
		return
	}
	a.target = dev
	a.prepared = clip
	a.confirm.Set(true)
}
func (d *dashboard) artIdle() bool {
	st := d.info.Get()
	return d.art.enabled.Get() && !d.art.busy() && !d.busy.Get() && !st.Live && !st.Waiting && st.Port != ""
}
func (d *dashboard) startArt() {
	a := d.art
	if !a.confirm.Peek() {
		return
	}
	a.confirm.Set(false)
	if !d.artIdle() || a.jobs == nil || a.target.Port != d.info.Peek().Port || d.ctx == nil {
		a.message.Set(tr("屏幕已变化，请重新检测并确认端口"))
		return
	}
	clip := a.prepared
	if clip != nil && clip != a.clip.Peek() {
		return
	}
	host := ui.Current()
	ctx, cancel := context.WithCancel(d.ctx)
	a.cancel = cancel
	a.writing.Set(true)
	a.message.Set(bi("核对端口、型号和固件…", "Checking port, model and firmware…"))
	a.jobs <- artJob{device: a.target, clip: clip, ctx: ctx, progress: func(stage deviceart.Stage) {
		host.Post(func() {
			switch stage {
			case deviceart.Requesting:
				a.message.Set(bi("1/3 请求写入，请勿断电", "1/3 Requesting write. Keep power connected."))
			case deviceart.Sending:
				a.message.Set(bi("2/3 正在发送素材", "2/3 Sending media"))
			case deviceart.Restarting:
				prefix := ""
				if clip != nil {
					prefix = "3/3 "
				}
				a.message.Set(prefix + bi("正在重启屏幕…", "Restarting the display…"))
			}
		})
	}, finish: func(err error) {
		host.Post(func() {
			defer cancel()
			a.writing.Set(false)
			a.reset()
			switch {
			case errors.Is(err, context.Canceled):
				a.message.Set(tr("已取消"))
			case err != nil:
				a.message.Set(tr(err.Error()) + " · " + bi("请检查屏幕和连接。无法启动时请联系厂商恢复。", "Check the display and cable. Contact the vendor if it cannot start."))
			case clip == nil:
				a.message.Set(bi("已请求屏幕重启，推屏保持停止。", "Display restart acknowledged. Streaming remains off."))
			default:
				a.message.Set(bi("屏幕已确认接收并重启。请观察画面，推屏保持停止。", "Transfer and restart acknowledged. Check the screen. Streaming remains off."))
			}
		})
	}}
}

func (d *dashboard) deviceArtPane() {
	a := d.art
	warning := bi("会覆盖设备内置素材，无法备份或恢复原厂内容。异常断电可能使屏幕无法使用。", "Overwrites display media without a factory backup or restore option. Power loss can disable the display.")
	setting(displayIcon, bi("开机图与待机动画", "Startup & standby"), warning, func() {
		ui.Switch(a.enabled, "").Label(bi("启用实验写入", "Enable experimental writes")).Disabled(a.busy)
	})
	ui.Show(a.enabled.Get, func() {
		ui.Column().Style(s.Background(surface), s.Radius(10), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(bi("仅承影 4 英寸 · 固件 3.2。写入前可取消，开始传输后请勿退出或断电。", "ChengYing 4″ firmware 3.2 only. Cancel before transfer. Keep the app open and power connected during transfer.")).Style(label)
			ui.Show(func() bool { return !a.busy() }, func() {
				segments(bi("媒体位置", "Media slot"), a.slot, bi("开机图", "Startup image"), bi("待机动画", "Standby loop"))
				ui.Text(func() string {
					if a.slot.Get() == 0 {
						return bi("取文件首帧。是否能看到独立开机画面尚未确认。", "Uses the first frame. A distinct startup image has not been verified.")
					}
					return bi("截取文件开头，标称 5 FPS。真机可能更快。", "Uses the start of the file at 5 FPS. Device playback may be faster.")
				}).Style(hint)
				ui.Row().Style(row).Children(func() {
					button(tr("选择文件")).OnClick(func() { d.pickLocal(func(path string) { a.reset(); a.file.Set(path) }) })
					ui.Text(func() string {
						if path := a.file.Get(); path != "" {
							return filepath.Base(path)
						}
						return bi("尚未选择文件", "No file selected")
					}).Tooltip(a.file.Get).Style(label, s.Grow(1), s.Width(0), s.SingleLine(true))
					primary(bi("生成样片", "Prepare clip")).Disabled(func() bool { return a.file.Get() == "" }).OnClick(func() { a.prepare(d.ctx) })
				})
				ui.Show(func() bool { return a.slot.Get() == 1 }, func() { choice(bi("最多帧数", "Frames"), a.frames, "1", "2", "3", "4", "5") })
				choice(tr("画面适配"), a.fit, tr("居中裁切"), tr("完整显示"), tr("拉伸"))
				choice(bi("素材旋转", "Rotate"), a.rotation, "0°", "90°", "180°", "270°")
				ui.Text(bi("需要 FFmpeg。自动调整压缩质量，实验上限 40 KiB。", "Requires FFmpeg. Compression adapts to a 40 KiB experimental limit.")).Style(hint)
			})
			ui.Show(a.encoding.Get, func() { button(tr("取消")).OnClick(func() { a.cancel() }) })
			ui.Show(func() bool { return a.clip.Get() != nil }, func() {
				clip := a.clip.Peek()
				if clip == nil {
					return
				}
				ui.Row().Style(row, s.Gap(16)).Children(func() {
					d.clipPreview(clip)
					ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(8)).Children(func() {
						ui.Text(fmt.Sprintf(bi("%d 帧 · %d 字节", "%d frame(s) · %d bytes"), clip.Frames(), clip.Bytes())).Style(strong)
						ui.Text(bi("停止推屏后，确认下方端口再写入。", "Stop streaming and verify the port before writing.")).Style(label)
						primary(bi("核对写入", "Review write")).Disabled(func() bool { return !d.artIdle() }).OnClick(func() { d.askArt(clip) })
					})
				})
			})
			ui.Row().Style(row).Children(func() {
				ui.Text(func() string {
					port := d.info.Get().Port
					if port == "" {
						port = tr("未连接")
					}
					return tr("设备端口") + " · " + port
				}).Style(strong)
				ui.Spacer()
				ui.Show(func() bool { return d.info.Get().Live || d.info.Get().Waiting }, func() {
					button(tr("停止推屏")).Disabled(func() bool { return d.busy.Get() || a.busy() }).OnClick(func() { d.do(toggleLive) })
				}, func() {
					button(bi("仅重启屏幕", "Restart display only")).Disabled(func() bool { return !d.artIdle() }).OnClick(func() { d.askArt(nil) })
				})
			})
			ui.Show(func() bool { return a.message.Get() != "" }, func() { ui.Text(a.message.Get).Style(label) })
		})
	})
	ui.Dialog(a.confirm, func(p ui.Element) {
		p.Style(s.Width(440), s.Padding(22), s.Gap(14), s.Background(surface), s.TextColor(foreground))
		op := bi("仅重启屏幕", "Restart display only")
		if c := a.prepared; c != nil {
			op = bi("覆盖开机图", "Replace startup image")
			if c.Slot() == deviceart.Standby {
				op = bi("覆盖待机动画", "Replace standby loop")
			}
		}
		ui.Text(op + " · " + a.target.Port).Style(strong)
		if c := a.prepared; c != nil {
			ui.Text(filepath.Base(a.file.Peek()) + fmt.Sprintf(" · %d B", c.Bytes())).Style(label)
			ui.Text(warning).Style(s.TextColor(s.Palette.Danger))
		}
		ui.Text(bi("屏幕将断开并重新连接。请关闭其他控制软件。", "The display will disconnect and reconnect. Close other controllers.")).Style(label)
		ui.Row().Style(row).Children(func() {
			ui.Spacer()
			button(tr("取消")).OnClick(func() { a.confirm.Set(false) })
			primary(bi("确认执行", "Confirm")).OnClick(d.startArt)
		})
	})
}

// Only invalidate a verified clip when its inputs change. Navigating to
// another page or switching UI languages must not discard the preview.
func (a *artEditor) watchInputs() {
	ui.Watch(func() [5]int {
		return [5]int{a.slot.Get(), a.fit.Get(), a.rotation.Get(), a.frames.Get(), boolInt(a.enabled.Get())}
	}, func(_, _ [5]int) { a.reset() })
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
func (d *dashboard) clipPreview(clip *deviceart.Clip) {
	img := ui.NewBitmap(clip.Frame(0))
	ui.Image(img).Style(s.Width(132), s.Height(132), s.Radius(8))
	if clip.Frames() < 2 {
		return
	}
	c := ui.Current()
	i := 0
	var cancel func()
	var tick func()
	tick = func() {
		i = (i + 1) % clip.Frames()
		img.Update(clip.Frame(i))
		cancel = c.After(200*time.Millisecond, tick)
	}
	cancel = c.After(200*time.Millisecond, tick)
	ui.OnCleanup(func() { cancel() })
}
