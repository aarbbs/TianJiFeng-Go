package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/sys/windows"

	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/winpath"
)

func toolsDirectory() string {
	if p := prefs.Path(); p != "" {
		return filepath.Join(filepath.Dir(p), "tools")
	}
	return ""
}

func EnsureTools() (string, error) {
	dir := toolsDirectory()
	return dir, os.MkdirAll(dir, 0700)
}

func DecoderPath() string {
	if dir := toolsDirectory(); dir != "" {
		path := filepath.Join(dir, "ffmpeg.exe")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	if bin, err := exec.LookPath("ffmpeg.exe"); err == nil && filepath.IsAbs(bin) {
		return bin
	}
	path := winpath.ProgramFile(`ffmpeg\bin\ffmpeg.exe`)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func IsMovie(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gif", ".mp4", ".mkv", ".mov", ".webm", ".avi", ".m4v":
		return true
	}
	return false
}

// Central crop, letterbox or stretch. Geometry is resolved before a frame
// reaches the JPEG encoder. All supported panels report 480 by 480.
func FitImage(src image.Image, mode int) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, panel.Side, panel.Side))
	dst := out.Bounds()
	w, h := b.Dx(), b.Dy()
	if mode == 0 {
		edge := min(w, h)
		x, y := b.Min.X+(w-edge)/2, b.Min.Y+(h-edge)/2
		b = image.Rect(x, y, x+edge, y+edge)
	} else if mode == 1 {
		width, height := max(1, w*panel.Side/max(w, h)), max(1, h*panel.Side/max(w, h))
		x, y := (panel.Side-width)/2, (panel.Side-height)/2
		dst = image.Rect(x, y, x+width, y+height)
	}
	draw.Draw(out, out.Bounds(), image.Black, image.Point{}, draw.Src)
	xdraw.BiLinear.Scale(out, dst, src, b, draw.Over, nil)
	return out
}

func filter(m prefs.Media, video bool) string {
	size := fmt.Sprintf("%d:%d", panel.Side, panel.Side)
	// Do the crop before scaling widescreen recordings. Keep chroma and
	// range conversion in swscale, and pad only after conversion to RGB.
	scale := "scale=" + size + ":flags=bicubic+accurate_rnd+full_chroma_int:out_range=full"
	filter := []string{
		"crop='min(iw,ih)':'min(iw,ih)'," + scale + ",format=bgr24",
		scale + ":force_original_aspect_ratio=decrease,format=bgr24,pad=" + size + ":(ow-iw)/2:(oh-ih)/2:black",
		scale + ",format=bgr24",
	}[m.Fit]
	if video {
		filter = fmt.Sprintf("fps=%d,", m.FPS()) + filter
	}
	return filter + ",setsar=1"
}

// Each frame is an uncompressed, self-describing 24-bit BMP. The row
// length is already a multiple of four for the supported 480px panel.
const frameBytes = 54 + panel.Side*panel.Side*3

func readFrame(r io.Reader, buf []byte) (*image.RGBA, error) {
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	u32 := binary.LittleEndian.Uint32
	if len(buf) != frameBytes || string(buf[:2]) != "BM" || u32(buf[2:]) != frameBytes ||
		u32(buf[10:]) != 54 || u32(buf[14:]) != 40 || u32(buf[18:]) != panel.Side ||
		u32(buf[22:]) != panel.Side || u32(buf[26:]) != 24<<16|1 || u32(buf[30:]) != 0 {
		return nil, errors.New("视频帧格式异常")
	}
	img, err := bmp.Decode(bytes.NewReader(buf))
	rgba, ok := img.(*image.RGBA)
	if err != nil || !ok {
		return nil, errors.New("视频帧损坏")
	}
	return rgba, nil
}

type Frame struct {
	Skipped time.Duration
	Image   *image.RGBA
	Err     error
	Ended   bool
}

func Still(path string, fit int) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("图片无法打开，请重新选择")
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("图片格式无法识别")
	}
	// A full decode of a large photo can dwarf the final panel image.
	if cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 12_000_000 {
		return nil, nil
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, errors.New("图片读取失败")
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, errors.New("图片解码失败")
	}
	return FitImage(img, fit), nil
}

type decoder struct {
	startTool func(*exec.Cmd) error
}

func Decode(ctx context.Context, m prefs.Media, out chan<- Frame) error {
	return decoder{startTool: winpath.StartDecoder}.decode(ctx, m, out)
}

func (d decoder) decode(ctx context.Context, m prefs.Media, out chan<- Frame) error {
	if !filepath.IsAbs(m.File) || strings.HasPrefix(m.File, `\\`) {
		return errors.New("请选择本地媒体文件")
	}
	stat, err := os.Stat(m.File)
	if err != nil || !stat.Mode().IsRegular() {
		return errors.New("媒体文件不存在，请重新选择")
	}
	push := func(frame Frame) bool {
		select {
		case <-ctx.Done():
			return false
		case out <- frame:
			return true
		}
	}
	video := IsMovie(m.File)
	if !video {
		img, err := Still(m.File, m.Fit)
		if err != nil {
			return err
		}
		if img != nil {
			push(Frame{Image: img})
			return nil
		}
	}
	gif := strings.EqualFold(filepath.Ext(m.File), ".gif")
	if gif {
		err := nativeGIF(ctx, m, push)
		if !errors.Is(err, errGIFNeedsDecoder) || ctx.Err() != nil {
			return err
		}
	}
	bin := DecoderPath()
	if bin == "" {
		if gif {
			return errGIFNeedsDecoder
		}
		return errors.New("视频和超大图片需要 FFmpeg，请到媒体页查看")
	}
	offset := recoveryPoint(m.File)
	for ctx.Err() == nil {
		if err := d.decodeFFmpeg(ctx, m, bin, video, offset, push); err != nil {
			return err
		}
		if offset == 0 || m.Once || !video {
			break
		}
	}
	if ctx.Err() == nil && video {
		push(Frame{Ended: true})
	}
	return nil
}

// Drain stderr throughout playback without retaining an unbounded error log.
type decoderLog []byte

func (l *decoderLog) Write(p []byte) (int, error) {
	*l = append(*l, p[:min(len(p), 2048-len(*l))]...)
	return len(p), nil
}

func (d decoder) decodeFFmpeg(ctx context.Context, m prefs.Media, bin string, video bool, offset time.Duration, push func(Frame) bool) error {
	args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe", "-fflags", "+discardcorrupt", "-threads", "2", "-filter_threads", "1"}
	if offset > 0 {
		args = append(args, "-probesize", "32768", "-analyzeduration", "10000", "-ss", fmt.Sprintf("%.3f", offset.Seconds()))
	} else if video && !m.Once {
		args = append(args, "-stream_loop", "-1")
	}
	args = append(args, "-i", m.File, "-map", "0:v:0", "-an", "-sn", "-dn", "-vf", filter(m, video))
	if !video {
		args = append(args, "-frames:v", "1")
	}
	args = append(args, "-threads", "1", "-c:v", "bmp", "-pix_fmt", "bgr24", "-f", "image2pipe", "pipe:1")
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stderr decoderLog
	var cmd *exec.Cmd
	var pipe io.ReadCloser
	var err error
	// A failed Cmd.Start closes its pipes. Rebuild both for the single retry.
	for attempt, start := range []func(*exec.Cmd) error{d.startTool, winpath.StartRestrictedDecoder} {
		cmd = exec.CommandContext(childCtx, bin, args...)
		cmd.Stderr = &stderr
		pipe, err = cmd.StdoutPipe()
		if err != nil {
			return errors.New("无法创建解码管道")
		}
		if err = start(cmd); err == nil {
			break
		}
		pipe.Close()
		if attempt == 0 && errors.Is(err, windows.ERROR_BAD_IMPERSONATION_LEVEL) && ctx.Err() == nil {
			continue
		}
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return fmt.Errorf("无法启动 FFmpeg：%w", err)
	}
	// Pipe backpressure bounds CPU and RAM even for 4K input. No full-resolution
	// video frame crosses the process boundary.
	frames := 0
	buf := make([]byte, frameBytes)
	period := time.Second / time.Duration(m.FPS())
	var next time.Time
	for {
		var img *image.RGBA
		img, err = readFrame(pipe, buf)
		if err != nil {
			if err != io.EOF {
				cancel() // Do not wait on a producer blocked by an unread pipe.
			}
			break
		}
		if wait := time.Until(next); wait > 0 {
			select {
			case <-ctx.Done():
				cancel()
			case <-time.After(wait):
			}
		}
		if !push(Frame{Image: img, Skipped: offset}) || ctx.Err() != nil {
			cancel()
			break
		}
		frames++
		// Never burst several overdue frames into the device after a stall.
		now := time.Now()
		if next.IsZero() || now.Sub(next) > period/2 {
			next = now
		}
		next = next.Add(period)
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil && err != io.EOF {
		return errors.New("视频帧不完整或格式异常，已暂停播放")
	}
	if frames == 0 && cmd.ProcessState != nil && uint32(cmd.ProcessState.ExitCode()) == uint32(windows.STATUS_DLL_INIT_FAILED) {
		return errors.New("FFmpeg 初始化失败 (0xc0000142)，请保留所选视频，从托盘退出后双击程序重新启动")
	}
	if frames == 0 || waitErr != nil || err != io.EOF {
		detail := strings.TrimSpace(strings.ToValidUTF8(string(stderr), "�"))
		detail = strings.ReplaceAll(detail, m.File, filepath.Base(m.File))
		if waitErr != nil {
			detail = strings.TrimSpace(waitErr.Error() + " " + detail)
		}
		if detail == "" {
			detail = "0 frames"
		}
		return fmt.Errorf("FFmpeg 解码失败：%s", detail)
	}
	return nil
}

type Player struct {
	Options prefs.Media
	Frames  chan Frame
	cancel  context.CancelFunc
	done    chan struct{}
	Last    *image.RGBA
}

func (p *Player) Stop() {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
	*p = Player{}
}

func (p *Player) Start(ctx context.Context, m prefs.Media) {
	p.start(ctx, m, decoder{startTool: winpath.StartDecoder})
}

func (p *Player) start(ctx context.Context, m prefs.Media, d decoder) {
	p.Stop()
	child, cancel := context.WithCancel(ctx)
	ch := make(chan Frame, 1)
	done := make(chan struct{})
	*p = Player{Options: m, Frames: ch, cancel: cancel, done: done}
	go func() {
		defer close(done)
		if err := d.decode(child, m, ch); err != nil {
			select {
			case <-child.Done():
			case ch <- Frame{Err: err}:
			}
		}
	}()
}

func (p *Player) Active() bool { return p.cancel != nil }
