package media

import (
	"context"
	"errors"
	"image"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/winpath"
)

func TestFFmpegPlayback(t *testing.T) {
	bin := DecoderPath()
	if bin == "" {
		t.Skip("FFmpeg not installed")
	}
	path := filepath.Join(t.TempDir(), "测试 视频.mp4")
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=3840x2160:rate=5:duration=0.6", "-c:v", "mpeg4", "-threads", "2", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	// Hosted Windows runners may have no linked user token. In that case
	// exercise playback with the same FFmpeg used to create this fixture.
	// TestToolPrivileges separately checks that the app refuses the launch.
	d := decoder{startTool: func(child *exec.Cmd) error {
		if child.Path != bin {
			return errors.New("unexpected decoder path")
		}
		err := winpath.StartTool(child)
		if errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) && child.Process == nil {
			return child.Start()
		}
		return err
	}}
	for mode := range 3 {
		opts := prefs.Media{File: path, Once: true, Fit: mode}
		ch := make(chan Frame, 12)
		if err := d.decode(ctx, opts, ch); err != nil {
			t.Fatal(err)
		}
		if len(ch) < 2 {
			t.Fatal("no frames")
		}
		frame := (<-ch).Image
		if frame.Bounds() != image.Rect(0, 0, 480, 480) {
			t.Fatal(frame.Bounds())
		}
		if mode == 1 && frame.RGBAAt(2, 2).R > 8 {
			t.Fatal("missing letterbox")
		}
		var p Player
		opts.Once = false
		p.start(ctx, opts, d)
		for i := 0; i < 4; i++ {
			select {
			case f := <-p.Frames:
				if f.Err != nil || f.Ended {
					p.Stop()
					t.Fatal(f.Err)
				}
			case <-ctx.Done():
				p.Stop()
				t.Fatal(errors.New("loop timeout"))
			}
		}
		p.Stop()
	}
}
