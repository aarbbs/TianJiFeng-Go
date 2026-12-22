package media

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"tianjifeng/internal/prefs"
)

func TestGIFWithoutDecoder(t *testing.T) {
	p := color.Palette{color.Black, color.White}
	g := gif.GIF{Delay: []int{6, 6}, Disposal: []byte{gif.DisposalPrevious, gif.DisposalBackground}}
	for i := range 2 {
		img := image.NewPaletted(image.Rect(0, 0, 12, 12), p)
		for j := range img.Pix {
			img.Pix[j] = byte(i)
		}
		g.Image = append(g.Image, img)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "动画.gif")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var frames []Frame
	err := nativeGIF(t.Context(), prefs.Media{File: path, Once: true, Rate: 3}, func(f Frame) bool { frames = append(frames, f); return true })
	if err != nil || len(frames) != 3 || !frames[2].Ended || frames[1].Image.Bounds().Dx() != 480 || frames[1].Image.RGBAAt(1, 1).R != 255 {
		t.Fatal(frames, err)
	}
	b := buf.Bytes()
	if smallGIF(b[:len(b)-1]) {
		t.Fatal("truncation")
	}
	copy(b[6:10], []byte{255, 255, 255, 255})
	if smallGIF(b) {
		t.Fatal("unbounded canvas")
	}
}
