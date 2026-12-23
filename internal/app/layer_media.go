package app

import (
	"context"
	"image"
	"time"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
)

type layerPlayer struct {
	media.Player
	failed bool
}
type layerSources struct {
	players map[prefs.Media]*layerPlayer
	timer   *time.Ticker
	next    <-chan time.Time
	canvas  *prefs.Canvas
}

func (s *session) stopLayers() {
	for _, p := range s.layers.players {
		p.Stop()
	}
	if s.layers.timer != nil {
		s.layers.timer.Stop()
	}
	s.layers = layerSources{}
	s.renderer.Images = nil
	s.st.layerError = false
}

func (s *session) syncLayers(ctx context.Context, pause bool) {
	c := s.cfg.Canvas
	if pause || s.cfg.Theme != prefs.Layers || c == nil {
		if s.layers.canvas != nil {
			s.stopLayers()
		}
		return
	}
	a := &s.layers
	if a.canvas == c && !s.retry {
		return
	}
	if s.retry {
		s.stopLayers()
	}
	a.canvas = c
	keep := map[prefs.Media]bool{}
	s.st.layerError = false
	for _, l := range c.Items {
		if l.Kind != prefs.MediaLayer || l.Hidden || l.Opacity == 0 {
			continue
		}
		if l.File == "" {
			s.st.layerError = true
			continue
		}
		key := l.Media()
		keep[key] = true
		if p := a.players[key]; p != nil {
			s.st.layerError = s.st.layerError || p.failed
			continue
		}
		if a.players == nil {
			a.players = make(map[prefs.Media]*layerPlayer)
			s.renderer.Images = make(map[prefs.Media]*image.RGBA)
		}
		p := new(layerPlayer)
		a.players[key] = p
		p.Start(ctx, key)
	}
	for key, p := range a.players {
		if !keep[key] {
			p.Stop()
			delete(a.players, key)
			delete(s.renderer.Images, key)
		}
	}
	if len(a.players) > 0 && a.timer == nil {
		a.timer = time.NewTicker(time.Second / 30)
		a.next = a.timer.C
	}
}

func (s *session) pollLayers() bool {
	changed, pending := false, false
	for key, p := range s.layers.players {
		if p.failed || p.Last != nil && !media.IsMovie(key.File) {
			continue
		}
		select {
		case f := <-p.Frames:
			if f.Err != nil {
				p.failed = true
				s.st.layerError = true
				changed = true
				continue
			}
			if f.Image != nil {
				p.Advance(f.Image)
				s.renderer.Images[key] = p.Last
				changed = true
			}
		default:
		}
		pending = pending || p.Last == nil || media.IsMovie(key.File)
	}
	if !pending {
		s.layers.timer.Stop()
		s.layers.timer = nil
		s.layers.next = nil
	}
	return changed
}
