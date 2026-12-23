package deviceart

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tianjifeng/internal/media"
)

type port struct {
	input  bytes.Buffer
	writes [][]byte
}

func (p *port) Quiet() bool                { return true }
func (p *port) Read(b []byte) (int, error) { return p.input.Read(b[:1]) }
func (p *port) Write(b []byte) (int, error) {
	p.writes = append(p.writes, bytes.Clone(b))
	return len(b), nil
}
func TestTransaction(t *testing.T) {
	for _, slot := range []Slot{Startup, Standby} {
		id := byte(slot)
		ackOK := []byte{85, 170, 8, 0, id, 0, id + 7, 1}
		bad := bytes.Clone(ackOK)
		bad[6]++
		nack := bytes.Clone(ackOK)
		nack[5] = 3
		nack[6] += 3
		reset := []byte{85, 170, 8, 0, 1, 0, 8, 1}
		for _, tt := range []struct {
			replies [][]byte
			count   int
			ok      bool
		}{
			{nil, 2, false}, {[][]byte{bad}, 2, false}, {[][]byte{nack}, 2, false}, {[][]byte{reset}, 2, false},
			{[][]byte{ackOK, bad}, 3, false}, {[][]byte{ackOK, nack}, 3, false}, {[][]byte{ackOK, ackOK}, 4, false}, {[][]byte{ackOK, ackOK, reset}, 4, true},
		} {
			p := new(port)
			for _, b := range tt.replies {
				p.input.Write(b)
			}
			c := &Clip{slot, make([]byte, 8711), []image.Image{nil}}
			err := transmit(t.Context(), p, c, func(Stage) {}, func(time.Duration) {})
			if tt.ok != (err == nil) || len(p.writes) != tt.count {
				t.Fatalf("%v %d", err, len(p.writes))
			}
			if !bytes.Equal(p.writes[0], []byte{255, 217, 255, 217}) || !bytes.Equal(p.writes[1], []byte{85, 170, 11, 0, id, 7, 34, 0, 0, 51 + id, 1}) {
				t.Fatal("bad header")
			}
			if tt.ok && (!bytes.Equal(p.writes[2], c.data) || !bytes.Equal(p.writes[3], []byte{85, 170, 7, 0, 1, 7, 1})) {
				t.Fatal("bad payload or restart")
			}
		}
	}
	var p port
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(transmit(ctx, &p, nil, func(Stage) {}, time.Sleep), context.Canceled) || len(p.writes) != 0 {
		t.Fatal("cancel")
	}
	if !errors.Is(ack(&p, 18, 0), errTimeout) {
		t.Fatal("timeout")
	}
}

type noisyPort struct{ port }

func (p *noisyPort) Quiet() bool { return len(p.writes) < 2 }

func TestTransferBoundaries(t *testing.T) {
	clip := &Clip{Standby, []byte("movie"), []image.Image{nil}}
	progress := func(Stage) {}
	wait := func(time.Duration) {}
	ack := []byte{85, 170, 8, 0, 0x13, 0, 26, 1}
	reset := []byte{85, 170, 8, 0, 1, 0, 8, 1}
	t.Run("restart only", func(t *testing.T) {
		p := new(port)
		p.input.Write(reset)
		if err := transmit(t.Context(), p, nil, progress, wait); err != nil || len(p.writes) != 1 || !bytes.Equal(p.writes[0], packet(1, 0)) {
			t.Fatal("expected only a soft restart", err)
		}
	})
	t.Run("duplicate acknowledgement", func(t *testing.T) {
		p := new(noisyPort)
		p.input.Write(ack)
		p.input.Write(ack)
		if err := transmit(t.Context(), p, clip, progress, wait); !errors.Is(err, errReply) || len(p.writes) != 2 {
			t.Fatal("unexpected payload after stray data", err)
		}
	})
	t.Run("cancel before header", func(t *testing.T) {
		p := new(port)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		err := transmit(ctx, p, clip, progress, func(time.Duration) { cancel() })
		if !errors.Is(err, context.Canceled) || len(p.writes) != 1 {
			t.Fatal("sent header after cancellation", err)
		}
	})
	t.Run("shutdown after header", func(t *testing.T) {
		p := new(port)
		for _, reply := range [][]byte{ack, ack, reset} {
			p.input.Write(reply)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		err := transmit(ctx, p, clip, func(stage Stage) {
			if stage == Sending {
				cancel()
			}
		}, wait)
		if err != nil || len(p.writes) != 4 || !bytes.Equal(p.writes[2], clip.data) {
			t.Fatal("shutdown interrupted committed transfer", err)
		}
	})
}

func TestEncode(t *testing.T) {
	if media.DecoderPath() == "" {
		t.Skip("no local FFmpeg")
	}
	dir := t.TempDir()
	var movie gif.GIF
	for n := range 5 {
		p := color.Palette{color.RGBA{byte(50 * n), 128, 240, 255}, color.Black}
		movie.Image = append(movie.Image, image.NewPaletted(image.Rect(0, 0, 80, 40), p))
		movie.Delay = append(movie.Delay, 20)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &movie); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "moving.gif")
	if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Prepare(t.Context(), Options{Standby, input, 5, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	if c.Frames() != 5 || c.Bytes() > MaxBytes || c.Slot() != Standby {
		t.Fatal("unexpected clip")
	}
	var previous uint32
	for i := range c.Frames() {
		r, _, _, _ := c.Frame(i).At(120, 120).RGBA()
		if i > 0 && r <= previous {
			t.Fatal("out of order or repeated frame", i)
		}
		previous = r
	}
	mp4 := filepath.Join(dir, "moving.mp4")
	if err := os.WriteFile(mp4, c.data, 0600); err != nil {
		t.Fatal(err)
	}
	fromVideo, err := Prepare(t.Context(), Options{Startup, mp4, 1, 2, 90})
	if err != nil || fromVideo.Frames() != 1 {
		t.Fatal("video startup", err)
	}
	b.Reset()
	if err := png.Encode(&b, movie.Image[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0.png"), b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []Slot{Startup, Standby} {
		c, err := Prepare(t.Context(), Options{slot, filepath.Join(dir, "0.png"), 1, 1, 270})
		if err != nil || c.Frames() != 1 || c.Bytes() > MaxBytes {
			t.Fatal(err)
		}
		if _, err = decode(Options{Slot: slot, Frames: 1}, c.data[:len(c.data)/2]); err == nil {
			t.Fatal("accepted truncation")
		}
	}
	if _, err := Prepare(t.Context(), Options{Startup, filepath.Join(dir, "0.png"), 2, 0, 0}); err == nil {
		t.Fatal("multiple startup frames")
	}
}
