package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"time"

	"github.com/klauspost/compress/s2"

	"tianjifeng/internal/panel"
)

// Cache only a complete loop, at panel resolution, before any live overlays.
// Limit frame count as well as bytes for long videos with nearly blank frames.
const (
	LoopBudget    = 32 << 20
	maxLoopFrames = 600
)

type loopFrame struct {
	pixels []byte
	delay  time.Duration
}

type loopCache struct {
	frames    []loopFrame
	scratch   []byte
	remaining int
}

func (c *loopCache) add(img *image.RGBA, delay time.Duration) {
	if c.remaining == 0 && len(c.frames) == 0 {
		return
	}
	c.scratch = s2.Encode(c.scratch, img.Pix)
	if len(c.frames) >= maxLoopFrames || len(c.scratch) > c.remaining {
		*c = loopCache{}
		return
	}
	c.frames = append(c.frames, loopFrame{bytes.Clone(c.scratch), delay})
	c.remaining -= len(c.scratch)
}

// The player returns only frames no longer used by either the panel or the UI.
type framePool chan *image.RGBA

func (p framePool) get() *image.RGBA {
	select {
	case img := <-p:
		return img
	default:
		return image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	}
}

type playback struct {
	push func(Frame) bool
	next time.Time
}

// Keep one presentation clock across the transition from decoding to replay.
// Don't send bursts of overdue frames after a stall.
func (p *playback) show(ctx context.Context, frame Frame, delay time.Duration) bool {
	if wait := time.Until(p.next); wait > 0 {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
	}
	if ctx.Err() != nil || !p.push(frame) {
		return false
	}
	now := time.Now()
	if p.next.IsZero() || now.Sub(p.next) > delay/2 {
		p.next = now
	}
	p.next = p.next.Add(delay)
	return true
}

func (c *loopCache) replay(ctx context.Context, p *playback, pool framePool, offset time.Duration) error {
	c.scratch = nil
	for ctx.Err() == nil && len(c.frames) > 0 {
		for _, cached := range c.frames {
			img := pool.get()
			pix, err := s2.Decode(img.Pix, cached.pixels)
			if err != nil || len(pix) != len(img.Pix) {
				return errors.New("视频帧损坏")
			}
			if !p.show(ctx, Frame{Image: img, Skipped: offset}, cached.delay) {
				return nil
			}
		}
	}
	return nil
}
