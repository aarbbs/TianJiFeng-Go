package media

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"

	"tianjifeng/internal/panel"
)

func TestLoopFramesAndBudget(t *testing.T) {
	c := loopCache{remaining: LoopBudget}
	img := image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 17)
	}
	first := bytes.Clone(img.Pix)
	c.add(img, time.Millisecond)
	img.Pix[0]++
	c.add(img, 2*time.Millisecond)
	if len(c.frames) != 2 || c.frames[0].delay != time.Millisecond || c.frames[1].delay != 2*time.Millisecond {
		t.Fatal("frame timing lost")
	}
	var seen int
	clock := playback{push: func(f Frame) bool {
		want := first
		if seen%2 == 1 {
			want = img.Pix
		}
		if !bytes.Equal(want, f.Image.Pix) || f.Skipped != time.Second {
			t.Fatalf("incorrect replay at frame %d", seen)
		}
		clear(f.Image.Pix)
		seen++
		return seen < 5
	}}
	if err := c.replay(t.Context(), &clock, nil, time.Second); err != nil || seen != 5 {
		t.Fatal(err, seen)
	}
	for _, remaining := range []int{0, 1} {
		c := loopCache{frames: []loopFrame{{}}, remaining: remaining}
		c.add(img, time.Second)
		c.add(img, time.Second)
		if c.frames != nil || c.scratch != nil {
			t.Fatal("over-budget clip retained a partial loop")
		}
	}
	c = loopCache{frames: make([]loopFrame, maxLoopFrames), remaining: LoopBudget}
	c.add(img, time.Second)
	if len(c.frames) != 0 {
		t.Fatal("frame count not bounded")
	}
}

func TestPlaybackCancelDuringDelay(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p := playback{next: time.Now().Add(time.Hour)}
	if p.show(ctx, Frame{}, time.Second) {
		t.Fatal("sent a frame after cancellation")
	}
}

func TestPlayerFrameOwnership(t *testing.T) {
	p := Player{pool: make(framePool, 1)}
	first, second := p.pool.get(), p.pool.get()
	p.Advance(first)
	p.Advance(first)
	if len(p.pool) != 0 {
		t.Fatal("recycled the current frame")
	}
	p.Advance(second)
	if p.pool.get() != first {
		t.Fatal("did not reuse detached frame")
	}
}
