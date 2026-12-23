package render

import (
	"image"
	"image/color"
	"testing"

	"tianjifeng/internal/panel"
)

func TestRotate(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	src.SetRGBA(0, 0, color.RGBA{200, 0, 0, 255})
	for i, pt := range []image.Point{{0, 0}, {479, 0}, {479, 479}, {0, 479}} {
		dst := PrepareFrame(src, i*90, 50)
		if dst.RGBAAt(pt.X, pt.Y).R != 100 {
			t.Fatal(i)
		}
	}
}

func TestPrepareFrameAvoidsCopy(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	if PrepareFrame(img, 0, 100) != img {
		t.Fatal("unmodified frame was copied")
	}
	dst := image.NewRGBA(img.Bounds())
	if Transform(dst, img, 270, 100) != dst {
		t.Fatal("rotation scratch buffer not reused")
	}
}

func TestTransformStridesAndBrightness(t *testing.T) {
	const side = panel.Side
	rect := image.Rect(0, 0, side, side)
	src := image.NewRGBA(rect.Inset(-3)).SubImage(rect).(*image.RGBA)
	dst := image.NewRGBA(rect.Inset(-7)).SubImage(rect).(*image.RGBA)
	for y := range side {
		for x := range side {
			src.SetRGBA(x, y, color.RGBA{byte(x), byte(y), byte(x * y), 255})
		}
	}
	for i, rotation := range []int{0, 90, 180, 270} {
		for _, brightness := range []int{65, 100} {
			got := Transform(dst, src, rotation, brightness)
			for y := range side {
				for x := range side {
					pt := [...]image.Point{{x, y}, {side - 1 - y, x}, {side - 1 - x, side - 1 - y}, {y, side - 1 - x}}[i]
					dim := func(v int) byte { return byte(int(byte(v)) * brightness / 100) }
					want := color.RGBA{dim(x), dim(y), dim(x * y), 255}
					if got.RGBAAt(pt.X, pt.Y) != want {
						t.Fatal(rotation, brightness, x, y)
					}
				}
			}
		}
	}
	if Transform(src, src, 0, 50).RGBAAt(1, 42).G != 21 {
		t.Fatal("in-place brightness")
	}
}
