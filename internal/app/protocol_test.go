package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"
	"time"

	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

func TestFrames(t *testing.T) {
	r := render.New()

	for _, theme := range []int{prefs.Dual, prefs.Clock, prefs.Overview, prefs.Stripes} {
		img := r.Render(sensors.EmptySample(time.Now()), theme)
		var out bytes.Buffer
		if err := sendImage(&out, img, prefs.Settings{Theme: theme, Rotation: 270, Brightness: 80}); err != nil {
			t.Fatal(err)
		}
		b := out.Bytes()
		n := int(binary.LittleEndian.Uint32(b))
		if n > panel.MaxJPEG || n+6 != len(b) {
			t.Fatal("invalid length")
		}
		var check int
		for _, v := range b[:4+n] {
			check += int(v)
		}
		if uint16(check) != binary.LittleEndian.Uint16(b[4+n:]) {
			t.Fatal("invalid checksum")
		}
		frame, err := jpeg.Decode(bytes.NewReader(b[4 : 4+n]))
		if err != nil || frame.Bounds() != image.Rect(0, 0, 480, 480) {
			t.Fatalf("bad JPEG: %v", err)
		}
	}
}
