package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"io"
	"os"
	"time"

	"tianjifeng/internal/prefs"
)

// DecodeAll retains every paletted frame. Bound the canvas, frame count and
// total decompressed pixels before letting it allocate a single frame.
func smallGIF(b []byte) bool {
	if len(b) < 13 || string(b[:3]) != "GIF" {
		return false
	}
	size := func(p []byte) int { return int(binary.LittleEndian.Uint16(p)) * int(binary.LittleEndian.Uint16(p[2:])) }
	table := func(v byte) int {
		if v&0x80 == 0 {
			return 0
		}
		return 6 << uint(v&7)
	}
	if n := size(b[6:]); n == 0 || n > 2_000_000 {
		return false
	}
	pos, frames, pixels := 13+table(b[10]), 0, 0
	for pos < len(b) {
		switch b[pos] {
		case 0x3b:
			return frames > 0
		case 0x21:
			pos += 2
		case 0x2c:
			if pos+10 > len(b) {
				return false
			}
			frames++
			pixels += size(b[pos+5:])
			if frames > 600 || pixels > 16_000_000 {
				return false
			}
			pos += 11 + table(b[pos+9])
		default:
			return false
		}
		for {
			if pos >= len(b) {
				return false
			}
			n := int(b[pos])
			pos += 1 + n
			if n == 0 {
				break
			}
		}
	}
	return false
}

func nativeGIF(ctx context.Context, m prefs.Media, push func(Frame) bool) error {
	f, err := os.Open(m.File)
	if err != nil {
		return errors.New("无法打开 GIF")
	}
	data, err := io.ReadAll(io.LimitReader(f, 16<<20))
	f.Close()
	if err != nil || !smallGIF(data) {
		return errors.New("GIF 过大或格式异常，请检查文件或安装 FFmpeg")
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return errors.New("GIF 解码失败")
	}
	canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var previous *image.RGBA
	interval := time.Second / time.Duration(m.FPS())

	for {
		clear(canvas.Pix)
		for i, frame := range g.Image {
			if ctx.Err() != nil {
				return nil
			}
			if g.Disposal[i] == gif.DisposalPrevious {
				if previous == nil {
					previous = image.NewRGBA(canvas.Bounds())
				}
				copy(previous.Pix, canvas.Pix)
			}
			draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
			now := time.Now()
			if !push(Frame{Image: FitImage(canvas, m.Fit)}) {
				return nil
			}
			if len(g.Image) == 1 || m.Once && i == len(g.Image)-1 {
				push(Frame{Ended: true})
				return nil
			}
			delay := time.Duration(g.Delay[i]) * 10 * time.Millisecond
			if delay < 20*time.Millisecond {
				delay = 100 * time.Millisecond
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(max(0, max(delay, interval)-time.Since(now))):
			}
			switch g.Disposal[i] {
			case gif.DisposalPrevious:
				copy(canvas.Pix, previous.Pix)
			case gif.DisposalBackground:
				draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
			}
		}
	}
}
