package app

import (
	"context"
	"fmt"
	"image"
	"slices"

	"github.com/egoist/mygo/ui"

	"tianjifeng/internal/media"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

const autoPort = "自动识别"

var sources = []string{"Windows", "Argus", "", "", "", "PawnIO + Windows"}

type dashboard struct {
	lastDesign                                    int
	lastAction                                    action
	sections                                      [5]ui.Element
	settingsScroll, sensorScroll                  *ui.ScrollState
	saveFailed                                    *ui.Signal[bool]
	dialPreviews                                  map[int]*ui.Bitmap
	assets                                        *ui.Signal[[]prefs.Asset]
	assetPath                                     string
	assetsError                                   bool
	search                                        *ui.Signal[string]
	sortProfiles                                  *ui.Signal[int]
	probeID                                       int
	cancelProbe                                   context.CancelFunc
	layers                                        *layerEditor
	art                                           *artEditor
	previewImage                                  *image.RGBA
	rememberPawn                                  *ui.Signal[bool]
	guide                                         *pawnGuide
	saveNow                                       func(prefs.Settings) error
	candidate                                     *ui.Signal[*prefs.Profile]
	runAsAdmin, useNVML                           *ui.Signal[bool]
	language, appearance                          *ui.Signal[int]
	updates                                       *updateUI
	kernel                                        *sensors.KernelSession
	ctx                                           context.Context
	cancelKernel                                  context.CancelFunc
	info                                          *ui.Signal[status]
	busy, login                                   *ui.Signal[bool]
	once, hideSeconds                             *ui.Signal[bool]
	tab, theme, rotation, palette                 *ui.Signal[int]
	overlay, placement, fit, rate                 *ui.Signal[int]
	interval, quality                             *ui.Signal[int]
	media, port, source, gpu, notice, profileName *ui.Signal[string]
	brightness                                    *ui.Signal[float64]
	bitmap                                        *ui.Bitmap
	hasDecoder                                    *ui.Signal[bool]
	profiles                                      *ui.Signal[[]prefs.Profile]
	libraryPath                                   string
	libraryError                                  bool
	request                                       func(action)
	change                                        func(prefs.Settings)
	hide                                          func()
}

func gpuLabel(index int, m sensors.Sample) string {
	if index <= 0 || index > len(m.Adapters) {
		return tr("自动选择显卡")
	}
	name := m.Adapters[index-1]
	if name == "" {
		name = tr("当前来源不可用")
	}
	return fmt.Sprintf("GPU %d · %s", index-1, name)
}

func gpuIndex(label string) int {
	var n int
	if _, err := fmt.Sscanf(label, "GPU %d", &n); err != nil {
		return 0
	}
	return n + 1
}

func designTab(theme int) int {
	switch theme {
	case prefs.Custom:
		return mediaTab
	case prefs.Layers:
		return layersTab
	default:
		return builtinsTab
	}
}

func newDashboard(c prefs.Settings, st status) *dashboard {
	preview := st.Preview
	st.Preview = nil
	tab := designTab(c.Theme)
	port := c.Preferred
	if port == "" {
		port = tr(autoPort)
	}
	return &dashboard{
		lastDesign:     tab,
		settingsScroll: ui.NewScrollState(),
		sensorScroll:   ui.NewScrollState(),
		saveFailed:     ui.NewSignal(false),
		assets:         ui.NewSignalFunc([]prefs.Asset(nil), slices.Equal[[]prefs.Asset]),
		search:         ui.NewSignal(""),
		sortProfiles:   ui.NewSignal(0),
		layers:         newLayerEditor(c.Canvas),
		previewImage:   preview,
		art:            newArtEditor(),
		guide:          newPawnGuide(c.SkipPawnGuide),
		candidate:      ui.NewSignal[*prefs.Profile](nil),
		runAsAdmin:     ui.NewSignal(c.RunAsAdmin),
		useNVML:        ui.NewSignal(!c.Sensors.DisableNVML),
		rememberPawn:   ui.NewSignal(c.RememberPawn),
		language:       ui.NewSignal(c.Language),
		appearance:     ui.NewSignal(c.Appearance),
		updates:        newUpdates(c.DisableUpdateChecks, c.Updates),
		info:           ui.NewSignal(st),
		busy:           ui.NewSignal(false),
		login:          ui.NewSignal(false),
		once:           ui.NewSignal(c.Media.Once),
		hideSeconds:    ui.NewSignal(c.Style.HideSeconds),
		tab:            ui.NewSignal(tab),
		theme:          ui.NewSignal(c.Theme),
		rotation:       ui.NewSignal(c.Rotation / 90),
		brightness:     ui.NewSignal(float64(c.Brightness)),
		palette:        ui.NewSignal(c.Style.Palette),
		overlay:        ui.NewSignal(c.Style.Overlay),
		placement:      ui.NewSignal(c.Style.Placement),
		fit:            ui.NewSignal(c.Media.Fit),
		rate:           ui.NewSignal(c.Media.Rate),
		interval:       ui.NewSignal(c.Sensors.Interval),
		quality:        ui.NewSignal(c.Quality),
		port:           ui.NewSignal(port),
		media:          ui.NewSignal(c.Media.File),
		source:         ui.NewSignal(sources[c.Sensors.Source]),
		gpu:            ui.NewSignal(gpuLabel(c.Sensors.GPUIndex, st.Sample)),
		notice:         ui.NewSignal(""),
		bitmap:         ui.NewBitmap(preview),
		hasDecoder:     ui.NewSignal(media.DecoderPath() != ""),
		profiles:       ui.NewSignalFunc([]prefs.Profile(nil), slices.Equal[[]prefs.Profile]),
		profileName:    ui.NewSignal(""),
	}
}

func (d *dashboard) releasePreview() {
	d.bitmap.Update(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	d.previewImage = nil
}

func (d *dashboard) update(st status) {
	d.finishSelection(st)
	if d.info.Peek().Sample.Adapters != st.Sample.Adapters {
		d.gpu.Set(gpuLabel(gpuIndex(d.gpu.Peek()), st.Sample))
	}
	d.bitmap.Update(st.Preview)
	d.previewImage = st.Preview
	// Frame updates repaint just the bitmap. Keep the rest of the view
	// subscribed to actual sensor and connection changes.
	st.Preview = nil
	d.info.Set(st)
	if st.Completed {
		if d.busy.Peek() && d.lastAction == rescan {
			switch {
			case st.PanelError != "":
				d.notice.Set(tr(st.PanelError))
			case st.Port != "":
				d.notice.Set(tr("设备已识别") + " · " + st.Port)
			}
		}
		d.busy.Set(false)
	}
}

func (d *dashboard) do(a action) {
	if d.busy.Peek() || d.art.writing.Peek() {
		return
	}
	d.notice.Set("")
	d.lastAction = a
	d.busy.Set(true)
	d.request(a)
}

func indexOf(items []string, v string) int {
	for i, k := range items {
		if v == k {
			return i
		}
	}
	return 0
}

func (d *dashboard) config() prefs.Settings {
	port := d.port.Get()
	if port == autoPort || port == "Auto" {
		port = ""
	}
	return prefs.Settings{
		Canvas: d.layers.canvas.Get(), Updates: d.updates.options(),
		RunAsAdmin:    d.runAsAdmin.Get(),
		SkipPawnGuide: d.guide.skipped.Get(),
		RememberPawn:  d.rememberPawn.Get(), Language: d.language.Get(), Appearance: d.appearance.Get(),
		DisableUpdateChecks: !d.updates.auto.Get(),
		Theme:               d.theme.Get(), Rotation: d.rotation.Get() * 90, Brightness: int(d.brightness.Get()), Preferred: port,
		Style:   prefs.Style{Palette: d.palette.Get(), Overlay: d.overlay.Get(), Placement: d.placement.Get(), HideSeconds: d.hideSeconds.Get()},
		Media:   prefs.Media{File: d.media.Get(), Fit: d.fit.Get(), Rate: d.rate.Get(), Once: d.once.Get()},
		Sensors: prefs.Sensors{Source: indexOf(sources, d.source.Get()), GPUIndex: gpuIndex(d.gpu.Get()), Interval: d.interval.Get(), DisableNVML: !d.useNVML.Get()},
		Quality: d.quality.Get(),
	}
}
