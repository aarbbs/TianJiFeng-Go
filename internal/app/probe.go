package app

import (
	"context"
	"errors"
	"image"
	"time"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
)

func (d *dashboard) pickChecked(accept func(string)) {
	d.pickLocal(func(path string) { d.checkFile(path, func(_ *image.RGBA) { accept(path) }) })
}

// Probe with the same decoder and permissions as playback. Detach pixels
// from the player before handing them to the editor or thumbnail cache.
func firstFrame(ctx context.Context, path string) (*image.RGBA, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var p media.Player
	p.Start(ctx, prefs.Media{File: path, Once: true})
	defer p.Stop()
	select {
	case f := <-p.Frames:
		if f.Err != nil {
			return nil, f.Err
		}
		if f.Image != nil {
			dst := image.NewRGBA(f.Image.Bounds())
			copy(dst.Pix, f.Image.Pix)
			return dst, nil
		}
	case <-ctx.Done():
	}
	return nil, errors.New("无法读取首帧或已超时")
}
func (d *dashboard) checkFile(path string, accept func(*image.RGBA)) {
	if d.ctx == nil {
		return
	}
	if d.cancelProbe != nil {
		d.cancelProbe()
	}
	d.probeID++
	id := d.probeID
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelProbe = cancel
	host := ui.Current()
	d.notice.Set(tr("正在读取首帧"))
	go func() {
		img, err := firstFrame(ctx, path)
		host.Post(func() {
			defer cancel()
			if d.probeID != id || ctx.Err() != nil {
				return
			}
			d.cancelProbe = nil
			if err != nil {
				d.notice.Set(tr(err.Error()))
				return
			}
			d.notice.Set("")
			accept(img)
		})
	}()
}
