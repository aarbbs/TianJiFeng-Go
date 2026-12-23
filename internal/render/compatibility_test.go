package render

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/sensors"
)

// Golden RGBA buffers from v1.0.0 (df669fd), before output rotation/dimming.
// Use fixed readings and the built-in gradient as a reproducible media frame.
func TestLegacyPixels(t *testing.T) {
	r := New()
	m := sensors.Sample{
		Time: time.Date(2026, 12, 22, 16, 8, 25, 0, time.UTC),
		CPU:  27, GPU: 43, Memory: 32, CPUTemp: 44, GPUTemp: 52,
		RAMUsed: 10240, RAMTotal: 32768, VRAMUsed: 3072, VRAMTotal: 16384,
	}
	for _, tc := range []struct {
		name  string
		theme int
		style prefs.Style
		want  string
	}{
		{"dual", prefs.Dual, prefs.Style{}, "933e582bd40184ee27a665aaa58fc0d8cd271cb8d52974cc6946f6356e3517bf"},
		{"clock", prefs.Clock, prefs.Style{Palette: 1}, "1892bf4df99f894111e593219f06552d44b8e8c0fc5c477809105a83397e94b0"},
		{"overview", prefs.Overview, prefs.Style{Palette: 2}, "8af192469401293fa8c4bee82200faca9dcf7ff8db180ed6d67e3f6f704b2cc5"},
		{"stripes", prefs.Stripes, prefs.Style{Palette: 3, HideSeconds: true}, "2f0576b5eb6d97c7a03764a6d04d838deba454aca3539c55371c1bcfa6cfdbb3"},
		{"media", prefs.Custom, prefs.Style{}, "6ac9de5a13ed8f12735e7eeebe04f91df738d6e70d11808462ac7ee99b08991d"},
		{"temperature", prefs.Custom, prefs.Style{Overlay: 1}, "3a66dc3ffb7e3092d54a8b5474604cac975e8a39466d9546a73e7d222087955a"},
		{"time", prefs.Custom, prefs.Style{Overlay: 2, Placement: 1, HideSeconds: true}, "7d8cb256fa494717794b087de9ad2cb13d10a1b051c6f36ecd5e7489645e34ac"},
		{"load", prefs.Custom, prefs.Style{Overlay: 3, Palette: 1}, "4ac0e8f0e15e2173226a39f6514344c18be989ce71c2573cc83f3f6f5a058793"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := prefs.Settings{Theme: tc.theme, Style: tc.style, Rotation: 270, Brightness: 80}
			frame := r.Compose(m, cfg, r.Base)
			if got := fmt.Sprintf("%x", sha256.Sum256(frame.Pix)); got != tc.want {
				t.Errorf("pixel checksum %s", got)
			}
		})
	}
}
