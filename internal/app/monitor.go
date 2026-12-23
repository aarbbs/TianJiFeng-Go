package app

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func capacity(used, total int) string {
	if total <= 0 || used < 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f / %.1f GiB", float64(used)/1024, float64(total)/1024)
}

func (d *dashboard) readings(name string, values func(sensors.Sample) string) {
	read := func() string { return values(d.info.Get().Sample) }
	ui.Row().Style(row).Children(func() {
		ui.Text(name).Style(label)
		ui.Spacer()
		ui.Text(read).Tooltip(read).Style(s.FontSize(13), s.Shrink(1), s.SingleLine(true))
	})
}

func (d *dashboard) sensorPane() {
	pane(func() {
		field(tr("数据源"), func() {
			stringDropdown(tr("数据源"), d.source, func() []string { return []string{sources[prefs.Auto], sources[prefs.PawnIO], sources[prefs.Argus]} }).Style(s.Grow(1), s.Width(0))
		})
		ui.Show(func() bool { return d.source.Get() == sources[prefs.PawnIO] }, d.kernelPane, func() {
			button(tr("采集权限设置")).OnClick(d.guide.manual)
		})
		choice(tr("采样间隔"), d.interval, tr("1 秒"), tr("2 秒"), tr("5 秒"))
		ui.Column().Style(s.Background(soft), s.Padding(12), s.Gap(7), s.Radius(10)).Children(func() {
			ui.Text(func() string {
				m := d.info.Get().Sample
				return fmt.Sprintf(tr("实际来源   %s    ·    %s"), tr(m.Source), m.Time.Format("15:04:05"))
			}).Style(label, s.TextColor(accent))
			ui.Text(func() string {
				m := d.info.Get().Sample
				if d.source.Get() == sources[prefs.PawnIO] && m.TemperatureSource != "PawnIO" {
					if m.KernelInfo != "" {
						return tr(m.KernelInfo)
					}
					return tr("正在等待 PawnIO 数据。")
				}
				if m.CPUTemp >= 0 && m.TemperatureSource != "" {
					return tr("CPU 封装温度来自 ") + m.TemperatureSource + tr("。")
				}
				return tr("CPU 温度不可用，表盘显示负载。可选择 PawnIO 直接采集，或手动选择 Argus。")
			}).Style(hint)
		})
		ui.Column().Style(s.Gap(8)).Children(func() {
			section(tr("处理器"))
			model := func() string {
				v := d.info.Get().Sample.Processor
				if v == "" {
					return tr("系统处理器")
				}
				return v
			}
			ui.Text(model).Tooltip(model).Style(hint, s.SingleLine(true))
			d.readings(tr("负载  /  温度"), func(m sensors.Sample) string {
				return render.Value(m.CPU, "%") + "   /   " + render.Value(m.CPUTemp, " °C")
			})
			d.readings(tr("频率  /  功耗"), func(m sensors.Sample) string {
				return render.Value(m.CPUMHz, " MHz") + "   /   " + render.Value(m.CPUWatts, " W")
			})
			optionalReading(d, tr("最忙逻辑处理器"), func(m sensors.Sample) int { return m.BusiestThread }, " %")
		})
		rule()
		ui.Column().Style(s.Gap(9)).Children(func() {
			section(tr("监测显卡"))
			toggle(tr("使用 NVIDIA NVML"), d.useNVML)
			ui.Show(func() bool { return !d.useNVML.Get() }, func() {
				ui.Text(tr("Windows 仅使用 WDDM，部分显卡读数可能不可用。")).Style(hint)
			})
			stringDropdown(tr("监测显卡"), d.gpu, func() []string {
				m := d.info.Get().Sample
				a := []string{gpuLabel(0, m)}
				for i, name := range m.Adapters {
					if name != "" || gpuIndex(d.gpu.Get()) == i+1 {
						a = append(a, gpuLabel(i+1, m))
					}
				}
				return a
			}).Style(s.Width(s.Fill))
			model := func() string {
				m := d.info.Get().Sample
				if m.Adapter == "" {
					return tr("未检测到可用显卡数据")
				}
				return m.Adapter
			}
			ui.Text(model).Tooltip(model).Style(hint, s.SingleLine(true))
			d.readings(tr("负载  /  温度"), func(m sensors.Sample) string {
				return render.Value(m.GPU, "%") + "   /   " + render.Value(m.GPUTemp, " °C")
			})
			d.readings(tr("显存  /  功耗"), func(m sensors.Sample) string {
				return capacity(m.VRAMUsed, m.VRAMTotal) + "   /   " + render.Value(m.GPUWatts, " W")
			})
			optionalReading(d, tr("显卡核心频率"), func(m sensors.Sample) int { return m.GPUMHz }, " MHz")
			optionalReading(d, tr("显卡风扇"), func(m sensors.Sample) int { return m.GPUFan }, " %")
			optionalReading(d, tr("显卡热点"), func(m sensors.Sample) int { return m.GPUHotspot }, " °C")
			optionalReading(d, tr("显存温度"), func(m sensors.Sample) int { return m.VRAMTemp }, " °C")
		})
		rule()
		ui.Column().Style(s.Gap(9)).Children(func() {
			section(tr("内存与系统"))
			d.readings(tr("已用  /  总计"), func(m sensors.Sample) string { return capacity(m.RAMUsed, m.RAMTotal) })
			d.readings(tr("内存最高温度"), func(m sensors.Sample) string { return render.Value(m.RAMTemp, " °C") })
			optionalReading(d, tr("缓存内存"), func(m sensors.Sample) int { return m.RAMCached }, " MiB")
			d.readings(tr("已运行"), func(m sensors.Sample) string {
				return fmt.Sprintf(tr("%d 小时 %d 分"), m.UptimeMinutes/60, m.UptimeMinutes%60)
			})
		})
		ui.Text(tr("未提供的读数显示为 --。显卡编号随数据源变化，切换后请核对型号。")).Style(hint)
	})
}

func optionalReading(d *dashboard, name string, read func(sensors.Sample) int, unit string) {
	ui.Show(func() bool { return read(d.info.Get().Sample) >= 0 }, func() {
		d.readings(name, func(m sensors.Sample) string { return render.Value(read(m), unit) })
	})
}

func (d *dashboard) stopKernel() {
	d.guide.busy.Set(false)
	if d.cancelKernel != nil {
		d.cancelKernel()
		d.cancelKernel = nil
	}
	if d.kernel != nil {
		d.kernel.Stop()
	}
}

func (d *dashboard) kernelPane() {
	ui.Column().Style(s.Gap(8), s.Background(soft), s.Radius(10), s.Padding(12)).Children(func() {
		section(tr("CPU 内核传感器"))
		ui.Row().Style(row).Children(func() {
			button(tr("采集权限设置")).OnClick(d.guide.manual)
			ui.Show(func() bool { return d.info.Get().Sample.KernelActive }, func() {
				button(tr("停止采集")).OnClick(func() {
					d.stopKernel()
					d.rememberPawn.Set(false)
				})
			})
		})
		ui.Show(func() bool { return d.rememberPawn.Get() || d.info.Get().Sample.KernelActive }, func() {
			toggle(tr("启动时自动请求采集权限"), d.rememberPawn)
		})
	})
}

func (d *dashboard) resumeKernel() {
	if previewCheck || d.kernel == nil || d.ctx == nil || !d.rememberPawn.Peek() || d.source.Peek() != sources[prefs.PawnIO] {
		return
	}
	c := ui.Current()
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelKernel = cancel
	go func() {
		v := sensors.InspectKernel()
		if !v.Driver || !v.Module || ctx.Err() != nil {
			return
		}
		if err := d.kernel.Start(ctx); err != nil && ctx.Err() == nil {
			c.Post(func() { d.notice.Set(err.Error()) })
		}
	}()
}
