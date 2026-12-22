package render

import (
	"fmt"
	"image"
	"image/color"

	"tianjifeng/internal/sensors"
)

func (r *Renderer) overview(dst *image.RGBA, m sensors.Sample, p [2]color.RGBA, clock string) {
	r.text(dst, 240, 61, -33, m.Time.Format(clock), snow)
	labels := [4]string{"CPU LOAD", "GPU LOAD", "RAM USED", "UPTIME"}
	values := [4]string{Value(m.CPU, "%"), Value(m.GPU, "%"), Value(m.Memory, "%"), fmt.Sprintf("%dh%02d", m.UptimeMinutes/60, m.UptimeMinutes%60)}
	extra := [4]string{Value(m.CPUTemp, "°C"), Value(m.GPUTemp, "°C"), "", m.Time.Format("02 Jan")}
	if m.RAMTotal > 0 {
		extra[2] = fmt.Sprintf("%.1f / %.1f GiB", float64(m.RAMUsed)/1024, float64(m.RAMTotal)/1024)
	}
	if m.VRAMTotal > 0 && m.VRAMUsed >= 0 {
		labels[3] = "VRAM USED"
		values[3] = Value(m.VRAMUsed*100/m.VRAMTotal, "%")
		extra[3] = fmt.Sprintf("%.1f / %.1f GiB", float64(m.VRAMUsed)/1024, float64(m.VRAMTotal)/1024)
	}
	if m.GPU < 0 && m.GPUTemp < 0 {
		labels[1] = "DATE"
		values[1] = m.Time.Format("01/02")
		extra[1] = m.Time.Format("Monday")
	}
	for i := range labels {
		x, y := 20+224*(i%2), 87+189*(i/2)
		c := p[(i+i/2)%2]
		Fill(dst, x, y, 216, 180, color.RGBA{22, 34, 47, 255})
		Fill(dst, x, y, 216, 4, c)
		r.text(dst, x+108, y+42, -18, labels[i], c)
		size := -57
		if len(values[i]) > 4 {
			size = -42
		}
		if len(values[i]) > 7 {
			size = -30
		}
		r.text(dst, x+108, y+111, size, values[i], snow)
		if extra[i] != "--" {
			r.text(dst, x+108, y+151, 18, extra[i], muted)
		}
	}
}

func (r *Renderer) stripes(dst *image.RGBA, m sensors.Sample, p [2]color.RGBA, clock string) {
	r.text(dst, 240, 63, -20, m.Time.Format("Mon  ·  2006.01.02"), p[0])
	r.text(dst, 240, 153, -74, m.Time.Format(clock), snow)
	for i, n := range []int{m.CPU, m.GPU, m.Memory} {
		y := 220 + 83*i
		c := []color.RGBA{p[0], p[1], snow}[i]
		r.text(dst, 72, y, -23, []string{"CPU", "GPU", "RAM"}[i], c)
		r.text(dst, 394, y, -27, Value(n, "%"), snow)
		if i < 2 {
			v := []int{m.CPUTemp, m.GPUTemp}[i]
			if v >= 0 {
				r.text(dst, 156, y, 21, Value(v, "°C"), muted)
			}
		}
		for j := range 40 {
			col := track
			if j*100 < n*40 {
				col = c
			}
			Fill(dst, 42+j*10, y+14, 7, 18, col)
		}
	}
}
