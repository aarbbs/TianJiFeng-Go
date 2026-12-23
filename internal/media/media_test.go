package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := winpath.StartDecoder(cmd); errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) {
		t.Skip("no interactive user for decoder on this runner")
	} else if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err, stderr.String())
	}
	t.Run("DecoderDiagnostics", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.mp4")
		d := decoder{startTool: winpath.StartDecoder}
		err := d.decodeFFmpeg(ctx, prefs.Media{File: missing, Once: true}, bin, true, 0, nil)
		if err == nil || !strings.Contains(err.Error(), "exit status") || !strings.Contains(err.Error(), "missing.mp4") {
			t.Fatal(err)
		}
	})
	t.Run("IdentificationToken", func(t *testing.T) {
		var current, ident windows.Token
		if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &current); err != nil {
			t.Fatal(err)
		}
		defer current.Close()
		if err := windows.DuplicateTokenEx(current, windows.MAXIMUM_ALLOWED, nil, windows.SecurityIdentification, windows.TokenImpersonation, &ident); err != nil {
			t.Fatal(err)
		}
		defer ident.Close()
		var firstErr error
		d := decoder{startTool: func(cmd *exec.Cmd) error {
			cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(ident), HideWindow: true}
			firstErr = cmd.Start()
			return firstErr
		}}
		ch := make(chan Frame, 12)
		err := d.decode(ctx, prefs.Media{File: path, Once: true}, ch)
		if !errors.Is(firstErr, windows.ERROR_BAD_IMPERSONATION_LEVEL) {
			t.Fatalf("expected Windows error 1346, got %v", firstErr)
		}
		if errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) {
			t.Skip("no interactive token")
		}
		if err != nil || len(ch) < 2 || (<-ch).Image == nil {
			t.Fatal("decoder retry failed", err)
		}
	})
	for mode := range 3 {
		opts := prefs.Media{File: path, Once: true, Fit: mode}
		ch := make(chan Frame, 12)
		if err := Decode(ctx, opts, ch); err != nil {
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
		p.Start(ctx, opts)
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

func TestDecoderStartError(t *testing.T) {
	reason := errors.New("test launch failure")
	d := decoder{startTool: func(*exec.Cmd) error { return reason }}
	err := d.decodeFFmpeg(t.Context(), prefs.Media{}, "ffmpeg.exe", true, 0, nil)
	if !errors.Is(err, reason) {
		t.Fatal(err)
	}
}
