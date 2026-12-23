// Package deviceart prepares and sends only the two LCD media slots.
// No firmware, controller or operating-system settings are part of a job.
package deviceart

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/winpath"
)

type Slot byte

const (
	Startup Slot = 0x12
	Standby Slot = 0x13
	// Stay within one vendor transfer. The free-block counter is not a reliable capacity.
	MaxBytes = 40 * 1024
)

type Options struct {
	Slot                  Slot
	File                  string
	Frames, Fit, Rotation int
}
type Clip struct {
	slot   Slot
	data   []byte
	frames []image.Image
}

func (c *Clip) Slot() Slot              { return c.slot }
func (c *Clip) Bytes() int              { return len(c.data) }
func (c *Clip) Frames() int             { return len(c.frames) }
func (c *Clip) Frame(i int) image.Image { return c.frames[i] }

func (o Options) valid() bool {
	return (o.Slot == Startup && o.Frames == 1 || o.Slot == Standby && o.Frames >= 1 && o.Frames <= 5) && o.Fit >= 0 && o.Fit <= 2 && o.Rotation >= 0 && o.Rotation < 360 && o.Rotation%90 == 0
}

var errEncoding = errors.New("无法生成兼容的 MJPEG，请检查文件及 FFmpeg 版本")
var errLarge = errors.New("样片超过 40 KiB，请减少帧数或使用更简单的画面")

// Prepare never opens a port. Only the in-memory bytes that passed validation
// and were shown to the user can be committed, even if the input changes.
func Prepare(parent context.Context, o Options) (*Clip, error) {
	if !o.valid() || !filepath.IsAbs(o.File) {
		return nil, errEncoding
	}
	if f, err := os.Stat(o.File); err != nil || !f.Mode().IsRegular() {
		return nil, errors.New("文件不存在或不可读")
	}
	bin := media.DecoderPath()
	if bin == "" {
		return nil, errors.New("未检测到 ffmpeg.exe")
	}
	dir, err := os.MkdirTemp("", "tjf-art-*")
	if err != nil {
		return nil, errors.New("无法创建临时目录")
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	filter := []string{"crop='min(iw,ih)':'min(iw,ih)',scale=480:480", "scale=480:480:force_original_aspect_ratio=decrease,pad=480:480:(ow-iw)/2:(oh-ih)/2:black", "scale=480:480"}[o.Fit]
	if o.Frames > 1 && media.IsMovie(o.File) {
		filter = "fps=5:round=up," + filter
	}
	filter += []string{"", ",transpose=1", ",hflip,vflip", ",transpose=2"}[o.Rotation/90] + ",setsar=1"
	for _, q := range []string{"12", "20", "30"} {
		path := filepath.Join(dir, q+".mp4")
		args := []string{"-nostdin", "-loglevel", "error", "-n", "-xerror", "-protocol_whitelist", "file,pipe", "-threads", "2", "-filter_threads", "1", "-i", o.File, "-map", "0:v:0", "-an", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1", "-vf", filter, "-r", "5", "-frames:v", fmt.Sprint(o.Frames), "-c:v", "mjpeg", "-q:v", q, "-huffman", "default", "-pix_fmt", "yuvj420p", "-threads", "1", "-fs", "131072", path}
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.WaitDelay = time.Second
		err = winpath.StartDecoder(cmd)
		if errors.Is(err, windows.ERROR_BAD_IMPERSONATION_LEVEL) && ctx.Err() == nil {
			cmd = exec.CommandContext(ctx, bin, args...)
			cmd.WaitDelay = time.Second
			err = winpath.StartRestrictedDecoder(cmd)
		}
		if err != nil {
			var pathErr *os.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return nil, fmt.Errorf("无法启动 FFmpeg：%w", err)
		}
		err = cmd.Wait()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, errEncoding
		}
		data, err := readSmall(path)
		if errors.Is(err, errLarge) {
			continue
		}
		if err != nil {
			return nil, errEncoding
		}
		return decode(o, data)
	}
	return nil, errLarge
}

func readSmall(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if len(data) > MaxBytes {
		return nil, errLarge
	}
	return data, err
}

// Accept only the self-contained, one-track layout emitted above. Extract
// actual packet boundaries from stsz, never from byte patterns inside JPEGs.
func box(data []byte, name string) []byte {
	for len(data) >= 8 {
		n := int(binary.BigEndian.Uint32(data))
		if n < 8 || n > len(data) {
			return nil
		}
		if string(data[4:8]) == name {
			return data[8:n]
		}
		data = data[n:]
	}
	return nil
}

func decode(o Options, b []byte) (*Clip, error) {
	if !o.valid() || len(b) > MaxBytes || box(b, "ftyp") == nil {
		return nil, errEncoding
	}
	tab := b
	for _, k := range []string{"moov", "trak", "mdia", "minf", "stbl"} {
		tab = box(tab, k)
	}
	size := box(tab, "stsz")
	if len(size) < 12 {
		return nil, errEncoding
	}
	n := int(binary.BigEndian.Uint32(size[8:]))
	fixed := int(binary.BigEndian.Uint32(size[4:]))
	if n < 1 || n > o.Frames || fixed == 0 && len(size) != 12+4*n {
		return nil, errEncoding
	}
	data := box(b, "mdat")
	c := &Clip{slot: o.Slot, data: b}
	for i := range n {
		count := fixed
		if count == 0 {
			count = int(binary.BigEndian.Uint32(size[12+i*4:]))
		}
		if count < 4 || count > len(data) {
			return nil, errEncoding
		}
		pkt := data[:count]
		data = data[count:]
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(pkt))
		if err != nil || cfg.Width != panel.Side || cfg.Height != panel.Side || !baseline(pkt) {
			return nil, errEncoding
		}
		f, err := jpeg.Decode(bytes.NewReader(pkt))
		if err != nil {
			return nil, errEncoding
		}
		c.frames = append(c.frames, f)
	}
	if len(data) != 0 {
		return nil, errEncoding
	}
	return c, nil
}

func baseline(p []byte) bool {
	if !bytes.HasPrefix(p, []byte{255, 216}) || !bytes.HasSuffix(p, []byte{255, 217}) {
		return false
	}
	sof, dht := false, 0
	for p = p[2:]; len(p) >= 4 && p[0] == 255; {
		n := int(binary.BigEndian.Uint16(p[2:])) + 2
		if n < 4 || n > len(p) {
			return false
		}
		switch p[1] {
		case 0xc0:
			sof = n == 19 && p[4] == 8 && p[11] == 0x22 && p[14] == 0x11 && p[17] == 0x11
		case 0xc4:
			dht += n - 4
		case 0xda:
			return sof && dht == 416
		}
		p = p[n:]
	}
	return false
}
