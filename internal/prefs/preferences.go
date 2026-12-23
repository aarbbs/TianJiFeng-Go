package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"

	"tianjifeng/internal/panel"
	"tianjifeng/internal/updates"
)

const Version = "1.0.0"

// Persisted IDs remain stable across upgrades. ID 2 is retired in both sets.
const (
	Dual     = 0
	Clock    = 1
	Custom   = 3
	Overview = 4
	Stripes  = 5
	Auto     = 0
	Argus    = 1
	Native   = 3
	PawnIO   = 5
	MaxGPUs  = 8
)

type Settings struct {
	Canvas                      *Canvas `json:",omitempty"`
	Updates                     UpdateOptions
	Theme, Rotation, Brightness int
	Style                       Style
	Media                       Media
	Sensors                     Sensors
	Quality                     int
	Preferred                   string
	DisableUpdateChecks         bool
	RememberPawn                bool
	SkipPawnGuide               bool `json:",omitempty"`
	RunAsAdmin                  bool
	Language, Appearance        int
}

type UpdateOptions struct {
	NoNotify, NoNotes, NoStar bool
	Proxy, LastStarDay        string
	Channel, Route            int
	LastVersion, Notified     string
}

func (c Settings) Valid() bool {
	return c.Theme >= 0 && c.Theme <= Layers && (c.Canvas == nil || c.Canvas.Valid()) && (c.Theme != Layers || c.Canvas != nil) && c.Theme != 2 && c.Rotation >= 0 && c.Rotation < 360 && c.Rotation%90 == 0 &&
		c.Updates.Channel >= 0 && c.Updates.Channel <= 1 && c.Updates.Route >= 0 && c.Updates.Route <= updates.Automatic &&
		(c.Updates.Proxy == "" || updates.ValidPrefix(c.Updates.Proxy)) &&
		c.Brightness >= 10 && c.Brightness <= 100 && c.Style.Palette >= 0 && c.Style.Palette < 4 &&
		c.Style.Overlay >= 0 && c.Style.Overlay <= 3 && c.Style.Placement >= 0 && c.Style.Placement <= 1 &&
		c.Media.Fit >= 0 && c.Media.Fit <= 2 && c.Media.Rate >= 0 && c.Media.Rate <= 3 &&
		c.Sensors.Source >= 0 && c.Sensors.Source <= PawnIO && c.Sensors.Source != 2 && c.Sensors.Source != 4 &&
		c.Language >= 0 && c.Language <= 2 && c.Appearance >= 0 && c.Appearance <= 2 &&
		c.Sensors.GPUIndex >= 0 && c.Sensors.GPUIndex <= MaxGPUs && c.Sensors.Interval >= 0 && c.Sensors.Interval <= 2 &&
		c.Quality >= 0 && c.Quality <= 2 && (c.Preferred == "" || panel.ValidPort(c.Preferred))
}

func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "TianJiFeng-Go", "display.json")
}

func Restore(path string, fallback Settings) Settings {
	data, err := os.ReadFile(path)
	var c Settings
	if err != nil || json.Unmarshal(data, &c) != nil {
		return fallback
	}
	if c.Theme == 2 {
		c.Theme = Dual
	}
	if c.Sensors.Source == 2 || c.Sensors.Source == 4 || c.Sensors.Source == Native {
		c.Sensors.Source = Auto
	}
	if !c.Valid() {
		return fallback
	}
	return c
}

func Save(path string, c Settings) error {
	return writeJSON(path, c)
}

func writeJSON(path string, c any) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".display-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type Style struct {
	Palette, Overlay, Placement int
	HideSeconds                 bool
}

type Media struct {
	File      string
	Fit, Rate int
	Once      bool
}

func (m Media) FPS() int { return []int{5, 10, 15, 24}[m.Rate] }

type Sensors struct {
	Source, GPUIndex, Interval int
	DisableNVML                bool
}
