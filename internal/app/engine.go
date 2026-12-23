package app

import (
	"context"
	"image"
	"io"
	"runtime/debug"
	"strings"
	"time"

	"tianjifeng/internal/media"
	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/render"
	"tianjifeng/internal/sensors"
)

type status struct {
	layerError, missingFont             bool
	tried                               *prefs.Profile
	trialError                          string
	reusable                            bool
	VideoCache                          media.CacheState
	Skipped                             time.Duration
	Sample                              sensors.Sample
	Port, Ports, PanelError, MediaError string
	Live, Completed, Waiting, Ended     bool
	Preview                             *image.RGBA
}

type action int

const (
	toggleLive action = iota
	rescan
	replay
)

// All device and renderer state belongs to this worker. Sensors and media
// decoding run independently and never queue more than one frame.
type engine struct {
	recycled  chan *image.RGBA
	kernel    sensors.KernelSession
	renderer  *render.Renderer
	initial   prefs.Settings
	autoStart bool
	actions   chan action
	artJobs   chan artJob
	changes   chan displayRequest
	visible   chan bool
	details   chan bool
	post      func(status)
	scan      func() ([]panel.Device, error)
	open      func(string) (io.WriteCloser, error)
	log       eventLog
}

func newEngine(r *render.Renderer, cfg prefs.Settings) *engine {
	return &engine{artJobs: make(chan artJob, 1), renderer: r, recycled: make(chan *image.RGBA, 1), initial: cfg, autoStart: true, actions: make(chan action, 1), changes: make(chan displayRequest, 1),
		visible: make(chan bool, 1), details: make(chan bool, 1), scan: panel.Discover, open: panel.Connect, log: eventLog{dir: logDirectory()}}
}

// Only return owned previews after Bitmap.Update detaches them.
// Never reuse the renderer background or a decoder-owned frame.
func (e *engine) recycle(st status) {
	if st.reusable && st.Preview != nil {
		select {
		case e.recycled <- st.Preview:
		default:
		}
	}
}

// Each mailbox has exactly one producer.
func latest[T any](ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	ch <- v
}

type encoder struct {
	panel.Encoder
	scratch *image.RGBA
}

func sendImage(w io.Writer, img *image.RGBA, cfg prefs.Settings) error {
	return new(encoder).send(w, img, cfg)
}

func (e *encoder) send(w io.Writer, img *image.RGBA, cfg prefs.Settings) error {
	frame := render.Transform(e.scratch, img, cfg.Rotation, cfg.Brightness)
	if frame != img {
		e.scratch = frame
	}
	packet, err := e.EncodeJPEG(frame, []int{90, 75, 95}[cfg.Quality])
	if err != nil {
		return err
	}
	return panel.WritePacket(w, packet)
}

type session struct {
	layers        layerSources
	lastLayerSend time.Time
	hiddenFrame   *image.RGBA
	*engine
	cfg           prefs.Settings
	st            status
	port          io.WriteCloser
	identity      string
	wanted, shown bool
	inspectingGPU bool
	media         media.Player
	pending       media.Player
	candidate     *prefs.Profile
	requested     prefs.Media
	retry         bool

	polls     chan sensors.Request
	lastPoll  sensors.Request
	polling   bool
	encoder   encoder
	lastPaint time.Time
	openError string
}

func (s *session) record(event string) { s.log.record(time.Now(), event) }

func (s *session) closePort() {
	if s.port != nil {
		s.port.Close()
		s.port = nil
		s.record("停止推屏")
	}
	s.st.Live = false
	s.hiddenFrame = nil
	s.encoder = encoder{}
}

func (s *session) lost() {
	s.closePort()
	s.st.PanelError = "连接中断，等待原设备"
	s.record("写入中断")
}

func (s *session) discover() {
	if s.port != nil {
		return
	}
	items, err := s.scan()
	names := make([]string, 0, len(items))
	for _, d := range items {
		names = append(names, d.Port)
	}
	s.st.Ports = strings.Join(names, "\n")
	d, pickErr := panel.Choose(items, s.cfg.Preferred, s.identity)
	s.st.Port = d.Port
	if err != nil {
		s.st.PanelError = "无法读取 USB 端口"
		return
	}
	if pickErr != nil {
		s.st.PanelError = pickErr.Error()
		return
	}
	s.st.PanelError = s.openError
	if !s.wanted {
		return
	}
	if s.cfg.Theme == prefs.Custom && s.media.Last == nil {
		return
	}
	s.st.PanelError = ""
	if s.open == nil {
		s.wanted = false
		return
	}
	port, err := s.open(d.Port)
	if err != nil {
		s.st.PanelError = err.Error()
		s.record("屏幕连接或握手失败")
		// Only reconnect a previously verified device. A user can retry an
		// unsuccessful first connection after fixing a busy or incompatible port.
		if s.identity == "" {
			s.wanted = false
			s.openError = err.Error()
		}
		return
	}
	if err = panel.WritePacket(port, panel.LiveCommand()); err != nil {
		port.Close()
		s.st.PanelError = "无法切换实时显示模式"
		s.wanted = false
		return
	}
	s.port = port
	s.identity = d.ID
	s.st.Live = true
	s.record("开始推屏")
}

func (s *session) syncSources(ctx context.Context) {
	pause := !s.shown && s.port == nil
	s.syncLayers(ctx, pause)
	// A plain media frame or clock overlay has no sensor consumers in the tray.
	mediaOnly := s.cfg.Theme == prefs.Custom && (s.cfg.Style.Overlay == 0 || s.cfg.Style.Overlay == 2)
	// Only the sensors page and overview dial display advanced GPU metrics.
	req := sensors.Request{
		Sensors:  s.cfg.Sensors,
		Pause:    pause || (!s.shown && mediaOnly),
		BasicGPU: s.cfg.Theme != prefs.Overview && s.cfg.Theme != prefs.Layers && !(s.shown && s.inspectingGPU),
	}
	if !s.polling || req != s.lastPoll {
		latest(s.polls, req)
		s.lastPoll = req
		s.polling = true
	}
	// An explicit file choice borrows the pending player, without changing
	// the dial, sensor demand, active player or persisted file until ready.
	if s.candidate != nil && s.st.tried != s.candidate {
		return
	}
	opts := s.cfg.Media
	if s.cfg.Theme != prefs.Custom || (pause && (!s.wanted || s.st.Port == "")) || opts.File == "" {
		s.pending.Stop()
		s.requested = prefs.Media{}
		s.retry = false
		if s.media.Active() {
			s.media.Stop()
		}
		s.st.MediaError = ""
		s.st.VideoCache = media.CacheOff
		s.st.Ended = false
		return
	}
	if opts != s.requested || s.retry {
		s.pending.Stop()
		s.requested = opts
		s.st.MediaError = ""
		s.st.VideoCache = media.CacheOff
		if opts != s.media.Options || s.st.Ended || s.retry {
			s.pending.Start(ctx, opts)
		}
		s.retry = false
	}
}

// Keep the current player running until the replacement produces a frame.
func (s *session) acceptPending(frame media.Frame) {
	if frame.Err == nil && frame.Image == nil {
		return
	}
	choosing := s.candidate != nil && s.st.tried != s.candidate
	if choosing {
		s.st.tried = s.candidate
	}
	if frame.Err != nil {
		s.pending.Stop()
		s.record("媒体读取失败")
		if choosing {
			s.st.trialError = frame.Err.Error()
			return
		}
		s.st.MediaError = frame.Err.Error()
		if s.media.Last == nil && s.port == nil {
			s.wanted = false
		}
		return
	}
	if choosing {
		s.cfg = withMedia(s.cfg, s.candidate)
		s.requested = s.cfg.Media
		s.retry = false
	}
	s.media.Stop()
	s.media, s.pending = s.pending, media.Player{}
	s.media.Advance(frame.Image)
	s.st.VideoCache = frame.Cache
	s.st.Skipped = frame.Skipped
	s.st.Ended = false
	s.st.MediaError = ""
	if s.wanted && s.port == nil {
		s.discover()
	}
}

func (s *session) paint(send bool) {
	if !s.shown && (s.port == nil || !send) {
		return
	}
	m := s.st.Sample
	if time.Since(m.Time) > time.Duration([]int{1, 2, 5}[s.cfg.Sensors.Interval]+5)*time.Second {
		m = sensors.EmptySample(time.Now())
		m.Source = "等待数据"
		s.st.Sample = m
	}
	m.Time = time.Now()
	var img, spare *image.RGBA
	if s.shown {
		select {
		case spare = <-s.recycled:
		default:
		}
	}
	if s.cfg.Theme == prefs.Custom && s.media.Last == nil {
		img = s.renderer.Base
		send = false
	} else if !s.shown {
		img = s.renderer.ComposeInto(s.hiddenFrame, m, s.cfg, s.media.Last)
		if img != s.media.Last {
			s.hiddenFrame = img
		}
	} else {
		s.hiddenFrame = nil
		img = s.renderer.ComposeInto(spare, m, s.cfg, s.media.Last)
	}
	s.st.missingFont = s.renderer.MissingFont && s.cfg.Theme == prefs.Layers
	if s.port != nil && send && s.cfg.Theme == prefs.Layers {
		// The UI may submit pointer changes much faster than the panel can accept JPEGs.
		if time.Since(s.lastLayerSend) < time.Second/15 {
			send = false
		} else {
			s.lastLayerSend = time.Now()
		}
	}
	if s.port != nil && send {
		if err := s.encoder.send(s.port, img, s.cfg); err != nil {
			s.lost()
		}
	}
	if s.shown {
		s.st.Waiting = s.wanted && !s.st.Live
		if img != s.media.Last && img != s.renderer.Base {
			// After encoding, a private image can be dimmed in place without rotation.
			spare = img
		}
		if img == s.media.Last && s.cfg.Brightness == 100 && media.IsMovie(s.media.Options.File) {
			// The next frame releases Last to the decoder. Give the UI its own
			// reusable buffer even when no overlay or dimming made a copy.
			if spare == nil {
				spare = image.NewRGBA(img.Bounds())
			}
			copy(spare.Pix, img.Pix)
			s.st.Preview = spare
		} else {
			s.st.Preview = render.Transform(spare, img, 0, s.cfg.Brightness)
		}
		s.st.reusable = s.st.Preview != s.media.Last && s.st.Preview != s.renderer.Base
		s.post(s.st)
		s.lastPaint = time.Now()
		s.st.Preview = nil
		s.st.Completed = false
	}
}

func (s *session) setShown(shown bool) {
	s.shown = shown
	if shown {
		s.hiddenFrame = nil
		return
	}
	select {
	case spare := <-s.recycled:
		if s.port != nil && (s.cfg.Theme != prefs.Custom || s.cfg.Style.Overlay != 0) {
			s.hiddenFrame = spare
		}
	default:
	}
}

func (e *engine) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	s := session{engine: e, cfg: e.initial, shown: true, wanted: e.autoStart, polls: make(chan sensors.Request, 1)}
	select {
	case visible := <-e.visible:
		s.setShown(visible)
	default:
	}
	select {
	case s.inspectingGPU = <-e.details:
	default:
	}
	s.st.Sample = sensors.EmptySample(time.Now())
	s.st.Sample.Source = "等待数据"
	s.record("启动 " + prefs.Version)
	samples := make(chan sensors.Sample, 1)
	done := make(chan struct{})
	go func() { defer close(done); sensors.Poll(ctx, s.polls, samples, &e.kernel) }()

	defer func() {
		cancel()
		e.kernel.Stop()
		s.stopLayers()
		s.closePort()
		s.pending.Stop()
		s.media.Stop()
		<-done
		s.record("退出")
	}()
	clock := time.NewTicker(time.Second)
	scan := time.NewTicker(6 * time.Second)
	heartbeat := time.NewTicker(1500 * time.Millisecond)
	defer clock.Stop()
	defer scan.Stop()
	defer heartbeat.Stop()
	s.discover()
	s.syncSources(ctx)
	s.paint(true)
	for {
		send := true
		select {
		case <-ctx.Done():
			return
		case <-scan.C:
			s.record("")
			if s.port != nil || !s.shown && !s.wanted {
				continue
			}
			s.discover()
		case <-heartbeat.C:
			if s.port == nil {
				continue
			}
			if err := panel.WritePacket(s.port, panel.LiveCommand()); err == nil {
				continue
			}
			s.lost()
		case <-clock.C:
			if s.cfg.Theme == prefs.Custom && s.media.Last != nil && media.IsMovie(s.media.Options.File) && !s.st.Ended {
				continue
			}
			if s.cfg.Theme == prefs.Custom && s.cfg.Style.Overlay == 0 {
				send = false
			}
		case m := <-samples:
			if s.st.Sample.Source != m.Source {
				s.record("数据源 " + m.Source)
			}
			s.st.Sample = m
			if s.shown && time.Since(s.lastPaint) > 700*time.Millisecond {
				s.paint(false)
			}
			continue
		case <-s.layers.next:
			if !s.pollLayers() {
				continue
			}
		case frame := <-s.pending.Frames:
			s.acceptPending(frame)
			if !s.shown && s.st.tried != nil {
				// The UI still needs the result if minimized mid-selection.
				s.post(s.st)
			}
			send = frame.Image != nil
		case frame := <-s.media.Frames:
			if s.requested == s.media.Options {
				s.st.VideoCache = frame.Cache
			}
			if frame.Err != nil {
				s.st.MediaError = frame.Err.Error()
				s.st.Ended = true
				s.record("媒体读取失败")
				send = false
			}
			if frame.Ended {
				s.st.Ended = true
				send = false
			}
			if frame.Image != nil {
				s.st.Skipped = frame.Skipped
				s.media.Advance(frame.Image)
			}
		case s.inspectingGPU = <-e.details:
			s.syncSources(ctx)
			continue
		case visible := <-s.visible:
			s.setShown(visible)
			send = false
			if !visible {
				go debug.FreeOSMemory()
			}
		case req := <-s.changes:
			if !req.Valid() {
				continue
			}
			cfg := s.selectMedia(ctx, req)
			changedPort := s.cfg.Preferred != cfg.Preferred
			// Only leaving media can unblock a connection waiting for its first frame.
			leftMedia := s.cfg.Theme == prefs.Custom && cfg.Theme != prefs.Custom
			s.cfg = cfg
			if changedPort && !s.st.Live {
				s.openError = ""
				s.identity = ""
				s.discover()
			} else if leftMedia && s.wanted && s.port == nil {
				s.discover()
			}
		case job := <-s.artJobs:
			s.runArt(ctx, job)
			continue
		case a := <-s.actions:
			s.st.Completed = true
			switch a {
			case rescan:
				s.openError = ""
				s.discover()
			case replay:
				s.retry = true
			case toggleLive:
				s.openError = ""
				if s.wanted || s.port != nil {
					s.closePort()
					s.wanted = false
					s.identity = ""
					s.st.PanelError = ""
					s.discover()
				} else {
					s.wanted = true
					s.retry = s.st.MediaError != ""
					s.discover()
					heartbeat.Reset(1500 * time.Millisecond)
				}
			}
		}
		s.syncSources(ctx)
		s.paint(send)
	}
}
