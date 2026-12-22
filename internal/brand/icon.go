// Package brand draws the same impeller at taskbar, tray and desktop sizes.
package brand

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

func pixel(x, y float64) color.NRGBA {
	dx, dy := max(0, math.Abs(x)-0.52), max(0, math.Abs(y)-0.52)
	if dx*dx+dy*dy > 0.48*0.48 {
		return color.NRGBA{}
	}
	r := math.Hypot(x, y)
	a := math.Atan2(y, x) + math.Pi*3
	phase := math.Mod(a+1.33*r, math.Pi/2)
	if r < 0.112 || r > 0.165 && r < 0.78 && phase > 0.18 && phase < 1.3 && (r < 0.6 || phase < 1.3-(r-0.6)*4.3) {
		t := (x - y + 2) / 4
		return color.NRGBA{uint8(52 + 182*t), uint8(219 + 35*t), uint8(188 + 53*t), 255}
	}
	return color.NRGBA{uint8(10 + 6*(1-y)), uint8(27 + 17*(1-y)), uint8(36 + 14*(1-y)), 255}
}

func Icon(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			var red, green, blue, alpha int
			for sy := range 4 {
				for sx := range 4 {
					c := pixel((float64(4*x+sx)+0.5)/float64(2*n)-1, (float64(4*y+sy)+0.5)/float64(2*n)-1)
					red += int(c.R)
					green += int(c.G)
					blue += int(c.B)
					alpha += int(c.A)
				}
			}
			img.SetRGBA(x, y, color.RGBA{uint8(red / 16), uint8(green / 16), uint8(blue / 16), uint8(alpha / 16)})
		}
	}
	return img
}

func PNG(size int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, Icon(size)); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
