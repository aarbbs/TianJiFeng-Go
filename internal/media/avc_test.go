package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"testing"
	"tianjifeng/internal/prefs"
	"time"
)

func TestAVCRecovery(t *testing.T) {
	times := make([]byte, 8)
	binary.BigEndian.PutUint32(times, 2820)
	binary.BigEndian.PutUint32(times[4:], 1500)
	if sampleTime(times, 2820, 90000) != 47*time.Second+time.Millisecond || sampleTime(times, 3000, 90000) != 0 {
		t.Fatal("timing")
	}
	if avcStart(bytes.NewReader(nil), []byte{255, 255, 255, 255, 1, 1, 1, 1}) != 0 {
		t.Fatal("truncation")
	}
	if path := os.Getenv("TJF_DAMAGED_VIDEO"); path != "" {
		offset, _ := inspectMP4(path, 0)
		if offset < 46*time.Second || offset > 48*time.Second {
			t.Fatal(offset)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		var p Player
		p.Start(ctx, prefs.Media{File: path, Fit: 1, Rate: 3})
		defer p.Stop()
		for range 36 {
			select {
			case f := <-p.Frames:
				if f.Err != nil || f.Image == nil || f.Skipped != offset {
					t.Fatal(f.Err, f.Skipped)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
		t.Log(offset)
	}
}
