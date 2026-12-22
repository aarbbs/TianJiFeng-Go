package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func tone(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }

var (
	foreground = tone("#172C36", "#E7F1F4")
	quiet      = tone("#576B76", "#A1B5C1")
	accent     = tone("#007664", "#6EE2C7")
	surface    = tone("#FFFFFF", "#212A32")
	border     = tone("#DEE7EA", "#37424B")
	soft       = tone("#EFF5F6", "#2B3641")
	selected   = tone("#E4F7F0", "#173F3B")
	hover      = s.Hover(s.Background(soft))
	row        = s.Of(s.Align(s.Center), s.Gap(10))
	label      = s.Of(s.FontSize(13), s.TextColor(quiet))
	hint       = s.Of(s.FontSize(12), s.TextColor(quiet))
	strong     = s.Of(s.FontSize(14), s.FontWeight(s.Semibold))
)

func followWindows(mode *ui.Signal[int], native bool) {
	light, dark := *ui.LightTheme(), *ui.DarkTheme()
	light.Accent, light.AccentHover, light.AccentPressed = s.Hex("#007966"), s.Hex("#006954"), s.Hex("#005844")
	light.Surface, light.SurfaceHover, light.SurfacePressed = s.Hex("#FFFFFF"), s.Hex("#F0F8F6"), s.Hex("#E0F1EC")
	light.Text, light.TextMuted, light.Border = s.Hex("#172C36"), s.Hex("#576B76"), s.Hex("#D2DFE2")
	light.Scrollbar = s.Hex("#56718069")
	dark.Surface, dark.SurfaceHover, dark.SurfacePressed = s.Hex("#303E49"), s.Hex("#394B55"), s.Hex("#263A42")
	dark.Text, dark.TextMuted, dark.Border = s.Hex("#E7F1F4"), s.Hex("#A1B5C1"), s.Hex("#455460")
	dark.Scrollbar = s.Hex("#B0C8D475")
	light.AccentText = s.Hex("#FFFFFF")
	dark.Accent, dark.AccentHover, dark.AccentPressed = s.Hex("#6EE2C7"), s.Hex("#82EBD3"), s.Hex("#4CCAB0")
	dark.AccentText = s.Hex("#0D2825")
	for _, t := range []*ui.Theme{&light, &dark} {
		t.FontSize = 14
		t.Radius = 7
		t.ScrollbarWidth = 5
		t.Focus = t.Accent
		t.DisabledOpacity = 0.55
	}
	c := ui.Current()
	apply := func(value int) {
		switch value {
		case 1:
			c.SetTheme(&light)
		case 2:
			c.SetTheme(&dark)
		default:
			c.SetThemes(&light, &dark)
		}
		if native {
			mygo.Theme.SetSource([]mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}[value])
		}
	}
	apply(mode.Peek())
	ui.Watch(mode.Get, func(v, _ int) { apply(v) })
}

func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="#000" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var (
	chevronIcon  = glyph("M6 9l6 6 6-6")
	shieldIcon   = glyph("M12 2l8 3v6c0 5-4 9-8 11-4-2-8-6-8-11V5Z M8 12l3 3 5-6")
	globeIcon    = glyph("M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M2 12h20 M12 2c6 5 6 15 0 20-6-5-6-15 0-20Z")
	themeIcon    = glyph("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 3v18 M15 6v12 M18 8v8")
	starIcon     = glyph("M12 2l3 6.4 7 1-5 4.9 1.2 7L12 18l-6.2 3.3 1.2-7-5-4.9 7-1Z")
	bellIcon     = glyph("M5 10a7 7 0 0 1 14 0v4l2 3H3l2-3Z M10 20q2 3 4 0")
	notesIcon    = glyph("M6 3h12q2 0 2 2v14q0 2-2 2H6q-2 0-2-2V5q0-2 2-2Z M8 8h8 M8 12h8 M8 16h4")
	routeIcon    = glyph("M7 4v16m-4-4 4 4 4-4M17 20V4m-4 4 4-4 4 4")
	powerIcon    = glyph("M12 2v10 M6 5a9 9 0 1 0 12 0")
	folderIcon   = glyph("M3 5h7l2 3h9v11H3Z M3 11h18")
	launchIcon   = glyph("M14 4h6v6 M20 4l-10 10 M10 5H4v15h15v-6")
	closeIcon    = glyph("M6 6l12 12 M18 6L6 18")
	gridIcon     = glyph("M3 3h7v7H3Z M14 3h7v7h-7Z M3 14h7v7H3Z M14 14h7v7h-7Z")
	barsIcon     = glyph("M4 5h16M4 12h11M4 19h14M19 12h1")
	gaugeIcon    = glyph("M4 18a10 10 0 1 1 16 0H4Z M12 14l4-6 M7 11l-1-1 M12 7V6 M17 11l1-1")
	photoIcon    = glyph("M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2Z M3 17l5-5 4 4 5-6 4 5 M9 8a1 1 0 1 0-2 0 1 1 0 0 0 2 0")
	pulseIcon    = glyph("M2 12h5l3-9 4 18 3-9h5")
	settingsIcon = glyph("M3 7h3m6 0h9M3 17h9m6 0h3 M12 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0 M18 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0")
	refreshIcon  = glyph("M20 9A8.5 8.5 0 1 0 20 16M20 4v5h-5")
	trayIcon     = glyph("M3 16v2q0 2 2 2h14q2 0 2-2v-2M12 3v12m-5-5 5 5 5-5")
	displayIcon  = glyph("M5 3h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2V5q0-2 2-2Z M12 17v4m-4 0h8")
	saveIcon     = glyph("M3 8q0-2 2-2h3l2-3h4l2 3h3q2 0 2 2v10q0 2-2 2H5q-2 0-2-2Z M16 13a4 4 0 1 1-8 0 4 4 0 1 1 8 0")
	inIcon       = glyph("M4 14v5q0 1 1 1h14q1 0 1-1v-5M12 3v12m-5-5 5 5 5-5")
	outIcon      = glyph("M4 14v5q0 1 1 1h14q1 0 1-1v-5M12 15V3M7 8l5-5 5 5")
	clockIcon    = glyph("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 7v5l4 2")
	layersIcon   = glyph("M2 8l10-5 10 5-10 5Z M2 12l10 5 10-5M2 16l10 5 10-5")
)

func icon(g *ui.SVG, n float32) ui.Element {
	return ui.Icon(g).Style(s.Width(n), s.Height(n))
}

func iconButton(name string, g *ui.SVG, f func()) ui.Element {
	return ui.ButtonBase().Label(name).Tooltip(name).OnClick(f).Style(control, s.Width(32), s.Height(32), s.Padding(0), s.TextColor(quiet)).Children(func() { icon(g, 18) })
}

func rule() { ui.Box().Style(s.Height(1), s.Background(border)) }
