package prefs

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Layers    = 6
	MaxLayers = 64
)
const (
	TextLayer = iota
	DataLayer
	MediaLayer
	ShapeLayer
)

const (
	MetricCPU = iota
	MetricGPU
	MetricRAM
	MetricCPUTemp
	MetricGPUTemp
	MetricCPUWatts
	MetricGPUWatts
	MetricCPUMHz
	MetricGPUMHz
	MetricGPUFan
	MetricRAMUsed
	MetricRAMTotal
	MetricVRAMUsed
	MetricVRAMTotal
	MetricRAMTemp
	MetricHotspot
	MetricVRAMTemp
	MetricThread
	MetricRAMCached
	MetricUptime
	MetricClock
	MetricDate
	MetricCount
)

// Canvases are immutable snapshots shared with the worker and saved profiles.
// Never mutate Items in place after publishing a snapshot.
type Canvas struct {
	Version int
	Items   []Layer
}

type Layer struct {
	Kind           int
	X, Y, W, H     int
	Opacity        int
	Hidden         bool
	RGB            uint32
	Text           string `json:",omitempty"`
	Size, Align    int
	Bold           bool
	Metric, Format int
	Shape          int
	File           string `json:",omitempty"`
	Fit            int
}

func (l Layer) Media() Media          { return Media{File: l.File, Fit: l.Fit, Rate: 2} }
func (l Layer) Rect() image.Rectangle { return image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H) }
func (c *Canvas) Clone() *Canvas {
	if c == nil {
		return &Canvas{Version: 1}
	}
	return &Canvas{Version: c.Version, Items: slices.Clone(c.Items)}
}

func (c *Canvas) Equal(b *Canvas) bool {
	return c == b || c != nil && b != nil && c.Version == b.Version && slices.Equal(c.Items, b.Items)
}

func (c *Canvas) HasText() bool {
	if c != nil {
		for _, l := range c.Items {
			if !l.Hidden && l.Opacity > 0 && (l.Kind == DataLayer || l.Kind == TextLayer && l.Text != "") {
				return true
			}
		}
	}
	return false
}

func (c *Canvas) Valid() bool {
	if c == nil || c.Version != 1 || len(c.Items) > MaxLayers {
		return false
	}
	mediaCount := 0
	for _, l := range c.Items {
		if l.Kind == MediaLayer {
			mediaCount++
			if mediaCount > 4 {
				return false
			}
		}
		if l.Kind < TextLayer || l.Kind > ShapeLayer || l.W < 1 || l.W > 480 || l.H < 1 || l.H > 480 ||
			l.X < 0 || l.Y < 0 || l.X > 480-l.W || l.Y > 480-l.H || l.Opacity < 0 || l.Opacity > 100 || l.RGB > 0xffffff ||
			l.Size < 0 || l.Size > 240 || ((l.Kind == TextLayer || l.Kind == DataLayer) && l.Size == 0) ||
			l.Align < 0 || l.Align > 2 || l.Metric < 0 || l.Metric >= MetricCount || l.Format < 0 || l.Format > 3 ||
			l.Shape < 0 || l.Shape > 2 || l.Fit < 0 || l.Fit > 2 || utf8.RuneCountInString(l.Text) > 256 ||
			strings.ContainsAny(l.Text, "\r\n\x00") || strings.ContainsRune(l.File, 0) || len(l.File) > 32767 ||
			l.File != "" && l.Kind != MediaLayer {
			return false
		}
	}
	return true
}

func (p Profile) Matches(cfg Settings) bool {
	other := Snapshot(p.Name, cfg)
	if !p.Canvas.Equal(other.Canvas) {
		return false
	}
	p.Thumbnail = ""
	p.Canvas, other.Canvas = nil, nil
	return other == p
}

func NewLayer(kind int) Layer {
	l := Layer{Kind: kind, X: 80, Y: 205, W: 320, H: 70, Opacity: 100, Size: 36, Align: 1, RGB: 0xeff8ff}
	switch kind {
	case TextLayer:
		l.Text = "Hello"
	case DataLayer:
		l.Bold = true
		l.Format = 3
		l.RGB = 0x5cebc7
	case MediaLayer:
		l.X, l.Y, l.W, l.H = 0, 0, 480, 480
	case ShapeLayer:
		l.W, l.H, l.X, l.Y = 180, 12, 150, 234
		l.RGB = 0x5cebc7
	}
	return l
}
