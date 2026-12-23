package media

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/winpath"
)

// Package managers may put a launcher ahead of the real decoder on PATH.
// Reproduce its inherited pipes even on machines with a direct installation.
func TestFFmpegLauncher(t *testing.T) {
	if os.Getenv("TJF_TEST_FFMPEG_LAUNCHER") != "1" {
		t.Skip("subprocess helper")
	}
	cmd := exec.Command(DecoderPath(), flag.Args()...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if cmd.Run() != nil {
		os.Exit(1)
	}
	os.Exit(0) // Do not append test output to the BMP stream.
}

func TestFFmpegPlayback(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	bin := DecoderPath()
	if bin == "" {
		t.Skip("FFmpeg not installed")
	}
	path := filepath.Join(t.TempDir(), "测试 视频.mp4")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=3840x2160:rate=5:duration=0.6", "-c:v", "mpeg4", "-threads", "2", "-movflags", "+faststart", path)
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
	t.Run("PersistentVideo", func(t *testing.T) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		opts := prefs.Media{File: path, Once: true, Fit: 1}
		target := videoCachePath(dir, opts, info)
		// A new decoder must be able to reopen the prepared video without
		// passing the 4K input to FFmpeg. Corruption triggers a fresh pass.
		for pass := range 3 {
			var starts int
			d := decoder{cacheDir: dir, startTool: func(cmd *exec.Cmd) error {
				starts++
				if pass == 1 {
					if slices.Contains(cmd.Args, path) || !slices.Contains(cmd.Args, target) {
						t.Fatal("did not reuse prepared video")
					}
				} else if !slices.Contains(cmd.Args, path) || !slices.Contains(cmd.Args, "libx264") {
					t.Fatal("missing first-pass encoder")
				}
				return winpath.StartDecoder(cmd)
			}}
			ch := make(chan Frame, 6)
			if err := d.decode(ctx, opts, ch); err != nil || len(ch) != 4 || starts != 1 {
				t.Fatal(pass, err, len(ch), starts)
			}
			want := CacheBuilding
			if pass == 1 {
				want = CacheReady
			}
			for range 3 {
				f := <-ch
				if f.Cache != want || f.Image == nil || f.Image.RGBAAt(0, 0).R > 8 {
					t.Fatal(pass, "wrong cache state or letterbox", f.Cache)
				}
			}
			if f := <-ch; !f.Ended || f.Cache != CacheReady {
				t.Fatal("missing final cache state")
			}
			if _, ok := loadVideo(target); !ok {
				t.Fatal("missing finished cache")
			}
			if pass == 1 {
				b, err := os.ReadFile(target)
				if err != nil {
					t.Fatal(err)
				}
				b[len(b)/2] ^= 1
				if os.WriteFile(target, b, 0600) != nil {
					t.Fatal("corrupt test fixture")
				}
			}
		}
	})
	t.Run("CancelBuilding", func(t *testing.T) {
		dir := t.TempDir()
		launcher, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		var p Player
		p.start(ctx, prefs.Media{File: path}, decoder{cacheDir: dir, startTool: func(cmd *exec.Cmd) error {
			cmd.Path = launcher
			cmd.Args = append([]string{launcher, "-test.run=^TestFFmpegLauncher$", "--"}, cmd.Args[1:]...)
			cmd.Env = append(os.Environ(), "TJF_TEST_FFMPEG_LAUNCHER=1")
			return winpath.StartDecoder(cmd)
		}})
		select {
		case f := <-p.Frames:
			stopped := make(chan struct{})
			go func() { p.Stop(); close(stopped) }()
			select {
			case <-stopped:
			case <-time.After(5 * time.Second):
				t.Fatal("stopping the launcher left decoder pipes open")
			}
			if f.Cache != CacheBuilding {
				t.Fatal(f.Err, f.Cache)
			}
		case <-ctx.Done():
			p.Stop()
			t.Fatal(ctx.Err())
		}
		if items, err := os.ReadDir(dir); err != nil || len(items) != 0 {
			t.Fatal("incomplete cache survived cancellation", items, err)
		}
	})
	t.Run("NoEncoder", func(t *testing.T) {
		dir := t.TempDir()
		d := decoder{cacheDir: dir, startTool: func(cmd *exec.Cmd) error {
			if i := slices.Index(cmd.Args, "libx264"); i >= 0 {
				cmd.Args[i] = "missing-encoder"
			}
			return winpath.StartDecoder(cmd)
		}}
		ch := make(chan Frame, 6)
		if err := d.decode(ctx, prefs.Media{File: path, Once: true}, ch); err != nil || len(ch) != 4 {
			t.Fatal(err, len(ch))
		}
		if f := <-ch; f.Image == nil || f.Cache != CacheUnavailable {
			t.Fatal("missing fallback")
		}
		if items, err := os.ReadDir(dir); err != nil || len(items) != 0 {
			t.Fatal("failed cache was published", err)
		}
	})
	t.Run("BufferedMP4", func(t *testing.T) {
		if _, data := inspectMP4(path, time.Second); data != nil {
			t.Fatal("short clip should use the fitted frame cache")
		}
		offset, data := inspectMP4(path, 100*time.Millisecond)
		if data == nil || offset != 0 {
			t.Fatal("fast-start clip not buffered")
		}
		input := ffmpegInput{bin: bin, video: true, buffered: data}
		d := decoder{startTool: winpath.StartDecoder}
		// Reopening the original file here would fail.
		opts := prefs.Media{File: filepath.Join(t.TempDir(), "absent.mp4")}
		var first []byte
		for range 2 {
			n := 0
			err := d.runFFmpeg(ctx, opts, input, func(f Frame) bool {
				if n == 0 {
					if first == nil {
						first = bytes.Clone(f.Image.Pix)
					} else if !bytes.Equal(first, f.Image.Pix) {
						t.Fatal("buffered clip did not rewind")
					}
				}
				n++
				return true
			})
			if err != nil || n != 3 {
				t.Fatal(err, n)
			}
		}
	})
	t.Run("CachedLoop", func(t *testing.T) {
		clip := filepath.Join(t.TempDir(), "loop.mp4")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(clip, data, 0600); err != nil {
			t.Fatal(err)
		}
		var p Player
		p.Start(ctx, prefs.Media{File: clip})
		defer p.Stop()
		var frames [3][]byte
		for i := range 8 {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case f := <-p.Frames:
				if f.Err != nil || f.Image == nil {
					t.Fatal("loop failed", f.Err)
				}
				p.Advance(f.Image)
				if i < 3 {
					frames[i] = bytes.Clone(f.Image.Pix)
				} else if !bytes.Equal(frames[i%3], f.Image.Pix) {
					t.Fatal("loop frame mismatch", i)
				}
				if i == 3 {
					if err := os.Remove(clip); err != nil {
						t.Fatal("decoder still holds source", err)
					}
				}
			}
		}
	})
	t.Run("HardwareFallback", func(t *testing.T) {
		starts := 0
		d := decoder{startTool: func(cmd *exec.Cmd) error {
			starts++
			i := slices.Index(cmd.Args, "-hwaccel")
			if starts == 1 && i >= 0 {
				cmd.Args[i+1] = "missing-accelerator"
			} else if starts != 2 || i >= 0 {
				t.Fatal("unexpected hardware retry", starts, cmd.Args)
			}
			return winpath.StartDecoder(cmd)
		}}
		count := 0
		err := d.decodeFFmpeg(ctx, prefs.Media{File: path, Once: true}, bin, true, LoopBudget+1, func(Frame) bool {
			count++
			return true
		})
		if err != nil || count != 3 || starts != 2 {
			t.Fatal(err, count, starts)
		}
	})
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
	for _, reason := range []error{errors.New("test launch failure"), windows.ERROR_NO_SUCH_LOGON_SESSION} {
		d := decoder{startTool: func(*exec.Cmd) error {
			return &os.PathError{Op: "start", Path: "private-folder/ffmpeg.exe", Err: reason}
		}}
		err := d.decodeFFmpeg(t.Context(), prefs.Media{}, "ffmpeg.exe", true, 0, nil)
		if !errors.Is(err, reason) || !strings.Contains(err.Error(), reason.Error()) || strings.Contains(err.Error(), "private-folder") {
			t.Fatal(err)
		}
	}
}
