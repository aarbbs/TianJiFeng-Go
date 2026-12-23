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

	xdraw "golang.org/x/image/draw"

	"tianjifeng/internal/prefs"
)

// Keep the global palette and each image's preceding control extensions.
// Decode large animations one frame at a time instead of retaining all pixels.
type gifIndex struct {
	header []byte
	blocks [][]byte
	pixels int
}

func indexGIF(b []byte) *gifIndex {
	if len(b) < 13 || string(b[:3]) != "GIF" {
		return nil
	}
	size := func(p []byte) int { return int(binary.LittleEndian.Uint16(p)) * int(binary.LittleEndian.Uint16(p[2:])) }
	table := func(v byte) int {
		if v&0x80 == 0 {
			return 0
		}
		return 6 << uint(v&7)
	}
	if n := size(b[6:]); n == 0 || n > 2_000_000 {
		return nil
	}
	pos := 13 + table(b[10])
	if pos >= len(b) {
		return nil
	}
	idx := &gifIndex{header: b[:pos]}
	start := pos
	for pos < len(b) {
		isImage := b[pos] == 0x2c
		switch b[pos] {
		case 0x3b:
			if len(idx.blocks) == 0 {
				return nil
			}
			return idx
		case 0x21:
			pos += 2
		case 0x2c:
			if pos+10 > len(b) {
				return nil
			}
			n := size(b[pos+5:])
			if n == 0 || n > 2_000_000 || len(idx.blocks) >= 600 {
				return nil
			}
			idx.pixels += n
			pos += 11 + table(b[pos+9])
		default:
			return nil
		}
		for {
			if pos >= len(b) {
				return nil
			}
			n := int(b[pos])
			pos += 1 + n
			if n == 0 {
				break
			}
		}
		if isImage {
			idx.blocks = append(idx.blocks, b[start:pos])
			start = pos
		}
	}
	return nil
}

var errGIFNeedsDecoder = errors.New("GIF 过大或格式异常，请检查文件或安装 FFmpeg")

func (d decoder) nativeGIF(ctx context.Context, m prefs.Media, push func(Frame) bool) error {
	f, err := os.Open(m.File)
	if err != nil {
		return errors.New("无法打开 GIF")
	}
	data, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
	f.Close()
	if err != nil || len(data) > 16<<20 {
		return errGIFNeedsDecoder
	}
	idx := indexGIF(data)
	if idx == nil {
		return errGIFNeedsDecoder
	}
	cfg, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errGIFNeedsDecoder
	}
	var cached *gif.GIF
	if idx.pixels <= 16_000_000 {
		cached, err = gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return errGIFNeedsDecoder
		}
	}
	canvas := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	src, dst := fitRects(canvas.Bounds(), m.Fit)
	scale := xdraw.BiLinear.NewScaler(dst.Dx(), dst.Dy(), src.Dx(), src.Dy())
	var previous *image.RGBA
	interval := time.Second / time.Duration(m.FPS())
	p := playback{push: push}
	var cache loopCache
	if !m.Once && len(idx.blocks) > 1 {
		cache.remaining = LoopBudget
	}

	for {
		clear(canvas.Pix)
		for i, block := range idx.blocks {
			if ctx.Err() != nil {
				return nil
			}
			g, j := cached, i
			if g == nil {
				g, err = gif.DecodeAll(io.MultiReader(bytes.NewReader(idx.header), bytes.NewReader(block), bytes.NewReader([]byte{0x3b})))
				if err != nil || len(g.Image) != 1 {
					if i == 0 {
						return errGIFNeedsDecoder
					}
					return errors.New("GIF 解码失败")
				}
				j = 0
			}
			frame := g.Image[j]
			if g.Disposal[j] == gif.DisposalPrevious {
				if previous == nil {
					previous = image.NewRGBA(canvas.Bounds())
				}
				copy(previous.Pix, canvas.Pix)
			}
			draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
			img := d.pool.get()
			draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
			scale.Scale(img, dst, canvas, src, draw.Over, nil)
			delay := time.Duration(g.Delay[j]) * 10 * time.Millisecond
			if delay < 20*time.Millisecond {
				delay = 100 * time.Millisecond
			}
			delay = max(delay, interval)
			cache.add(img, delay)
			if !p.show(ctx, Frame{Image: img}, delay) {
				return nil
			}
			if len(idx.blocks) == 1 || m.Once && i == len(idx.blocks)-1 {
				push(Frame{Ended: true})
				return nil
			}
			switch g.Disposal[j] {
			case gif.DisposalPrevious:
				copy(canvas.Pix, previous.Pix)
			case gif.DisposalBackground:
				draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
			}
		}
		if len(cache.frames) > 0 {
			return cache.replay(ctx, &p, d.pool, 0)
		}
	}
}
