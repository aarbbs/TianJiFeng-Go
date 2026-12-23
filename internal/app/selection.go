package app

import (
	"context"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
)

// Only Settings is persisted. Each explicit selection gets its own identity,
// including retries of the same file. A late result cannot commit a newer edit.
type displayRequest struct {
	prefs.Settings
	candidate *prefs.Profile
}

func (d *dashboard) displayRequest() displayRequest {
	return displayRequest{d.config(), d.candidate.Get()}
}

func (r displayRequest) Valid() bool {
	p := r.candidate
	return r.Settings.Valid() && (p == nil || p.Theme == prefs.Custom && p.Media.File != "" && withMedia(r.Settings, p).Valid())
}

func (d *dashboard) chooseFile(path string) {
	m := d.config().Media
	m.File = path
	d.tryMedia(prefs.Profile{Theme: prefs.Custom, Media: m})
}

func (d *dashboard) tryMedia(p prefs.Profile) {
	d.notice.Set("")
	d.hasDecoder.Set(media.DecoderPath() != "")
	d.candidate.Set(&p)
}

// A file selection keeps the current style. A named profile also supplies
// brightness and overlays. Neither can change the port or startup options.
func withMedia(cfg prefs.Settings, p *prefs.Profile) prefs.Settings {
	cfg.Theme, cfg.Media = prefs.Custom, p.Media
	if p.Name != "" {
		cfg.Style, cfg.Brightness = p.Style, p.Brightness
	}
	return cfg
}

func (s *session) selectMedia(ctx context.Context, req displayRequest) prefs.Settings {
	p := req.candidate
	if p != s.candidate {
		if s.pending.Active() && (p != nil || s.st.tried == nil) {
			s.pending.Stop()
			s.requested = prefs.Media{}
		}
		s.candidate, s.st.tried, s.st.trialError = p, nil, ""
		if p != nil {
			s.pending.Start(ctx, p.Media)
		}
	}
	// Keep a successful switch while the UI acknowledges the first frame.
	if p != nil && s.st.tried == p && s.st.trialError == "" {
		return withMedia(req.Settings, p)
	}
	return req.Settings
}

func (d *dashboard) finishSelection(st status) {
	if p := st.tried; p != nil && p == d.candidate.Peek() && st.trialError == "" {
		d.applyProfile(*p)
	}
}

func (d *dashboard) mediaError() string {
	st := d.info.Get()
	if p := d.candidate.Get(); p != nil {
		if p == st.tried {
			return st.trialError
		}
		return ""
	}
	return st.MediaError
}

func (d *dashboard) retryMedia() {
	if p := d.candidate.Peek(); p != nil {
		d.tryMedia(*p)
	} else if d.theme.Peek() == prefs.Custom {
		d.do(replay)
	}
}
