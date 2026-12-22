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
