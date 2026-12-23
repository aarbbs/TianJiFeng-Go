package media

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"os/exec"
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
	d := decoder{startTool: func(*exec.Cmd) error { t.Fatal("small GIF launched FFmpeg"); return nil }}
	frames := make(chan Frame, 3)
	err := d.decode(t.Context(), prefs.Media{File: path, Once: true, Rate: 3}, frames)
	if err != nil || len(frames) != 3 {
		t.Fatal(len(frames), err)
	}
	first, second, end := <-frames, <-frames, <-frames
	if first.Image.Bounds().Dx() != 480 || second.Image.RGBAAt(1, 1).R != 255 || !end.Ended {
		t.Fatal("unexpected GIF frames")
	}
	b := buf.Bytes()
	if indexGIF(b[:len(b)-1]) != nil {
		t.Fatal("truncation")
	}
	copy(b[6:10], []byte{255, 255, 255, 255})
	if indexGIF(b) != nil {
		t.Fatal("unbounded canvas")
	}
}

func TestLargeGIFStreamsWithoutFFmpeg(t *testing.T) {
	palette := color.Palette{color.Black, color.White}
	black := image.NewPaletted(image.Rect(0, 0, 800, 600), palette)
	white := image.NewPaletted(black.Bounds(), palette)
	for i := range white.Pix {
		white.Pix[i] = 1
	}
	g := gif.GIF{}
	for i := range 48 {
		g.Image = append(g.Image, []*image.Paletted{black, white}[i%2])
		g.Delay = append(g.Delay, 4)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "大动画.gif")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := (decoder{}).nativeGIF(t.Context(), prefs.Media{File: path, Rate: 3, Fit: 2}, func(f Frame) bool {
		if f.Image == nil || f.Image.RGBAAt(0, 0).R != byte(n%2*255) {
			t.Fatalf("incorrect frame %d", n)
		}
		n++
		return n < 49
	})
	if err != nil || n != 49 {
		t.Fatal(n, err)
	}
}
