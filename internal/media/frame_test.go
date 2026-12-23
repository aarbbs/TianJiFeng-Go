package media

import (
	"bytes"
	"image"
	"image/color"
	"io"
	"testing"

	"golang.org/x/image/bmp"
	"tianjifeng/internal/panel"
)

func TestFrameBoundariesAndColor(t *testing.T) {
	original := image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	for y := range panel.Side {
		for x := range panel.Side {
			original.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 31, 255})
		}
	}
	var data bytes.Buffer
	if err := bmp.Encode(&data, original); err != nil {
		t.Fatal(err)
	}
	if data.Len() != frameBytes {
		t.Fatal(data.Len())
	}
	buf := make([]byte, frameBytes)
	readFrame := framePool(nil).readFrame
	frames := io.MultiReader(bytes.NewReader(data.Bytes()[:13]), bytes.NewReader(data.Bytes()[13:]), bytes.NewReader(data.Bytes()))
	for range 2 {
		frame, err := readFrame(frames, buf)
		if err != nil || !bytes.Equal(frame.Pix, original.Pix) {
			t.Fatal("color, orientation or frame alignment", err)
		}
	}
	if _, err := readFrame(frames, buf); err != io.EOF {
		t.Fatal(err)
	}
	if _, err := readFrame(bytes.NewReader(data.Bytes()[:100]), buf); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
	for _, pos := range []int{0, 2, 10, 14, 18, 22, 26, 28, 30} {
		bad := bytes.Clone(data.Bytes())
		bad[pos] ^= 1
		if _, err := readFrame(bytes.NewReader(bad), buf); err == nil {
			t.Fatal(pos)
		}
	}
}
