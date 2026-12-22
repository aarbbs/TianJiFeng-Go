package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	controlShape = s.Of(s.Direction(s.Horizontal), row, s.Justify(s.Center), s.Gap(6), s.Height(34), s.NoShrink(true),
		s.Padding(0, 12), s.FontSize(13), s.Radius(7), s.Cursor(s.CursorPointer))
	control = s.Of(controlShape, s.Background(s.Palette.Surface), s.TextColor(foreground),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#163B4510")}),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(tone("#87B7AF", "#5B958C")), s.TextColor(accent)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.BorderColor(accent)))
)

func button[T ui.StringValue](name T) ui.Element {
	return ui.Button(name).Style(control)
}

func primary[T ui.StringValue](name T) ui.Element {
	return ui.PrimaryButton(name).Style(controlShape, s.FontWeight(s.Semibold),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: s.Hex("#0058461A")}))
}

func actionButton(name string, g *ui.SVG) ui.Element {
	return ui.ButtonBase().Label(name).Style(control).Children(func() {
		icon(g, 16)
		ui.Text(name).Style(s.SingleLine(true))
	})
}

func segments(name string, v *ui.Signal[int], items ...string) ui.Element {
	choices := ui.Segmented(v, items...).FillEqually()
	choices.Label(name).Style(s.Height(34), s.Padding(3), s.Gap(2), s.Radius(8), s.BorderWidth(0), s.Background(soft))
	for i := range items {
		choices.Choice(i).Style(s.Padding(0, 2), s.Radius(6), s.Cursor(s.CursorPointer), s.FontSize(13), s.TextColor(quiet),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(foreground)), s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.Checked(s.Background(s.Palette.Surface), s.TextColor(accent), s.FontWeight(s.Semibold),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.Hex("#19344926")})))
	}
	return choices.Element
}

// Keep MyGo's focus, keyboard navigation, type-ahead and screen reader behavior.
func dropdown[T comparable](name string, value *ui.Signal[T], values func() []T, title func(T) string) ui.Element {
	sel := ui.SelectBase(value)
	label := func() string { return title(value.Get()) }
	sel.Trigger.Label(name).Value(label).Style(control, s.Padding(0, 10), s.Gap(10), s.Justify(s.SpaceBetween),
		s.Dynamic(func() s.Attr {
			if sel.Open() {
				return s.BorderColor(accent)
			}
			return s.Attr{}
		})).Children(func() {
		ui.Text(label).Style(s.Shrink(1), s.SingleLine(true))
		icon(chevronIcon, 14).Style(s.TextColor(quiet), s.NoShrink(true))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Gap(2), s.Radius(9), s.Background(surface), s.BorderColor(s.Palette.Border),
			s.BorderWidth(1), s.Shadow(s.BoxShadow{Y: 5, Blur: 16, Color: s.Hex("#10283325")}))
		for _, v := range values() {
			item := title(v)
			sel.Item(v).Label(item).Style(s.Direction(s.Horizontal), row, s.Gap(8), s.Height(32), s.Padding(0, 10, 0, 1),
				s.FontSize(13), s.TextColor(foreground), s.Radius(5), s.Cursor(s.CursorPointer),
				s.Focused(s.Background(soft)), s.Checked(s.TextColor(accent)), s.Pressed(s.Background(selected))).Children(func() {
				ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(func() s.Color {
					if value.Get() == v {
						return accent
					}
					return s.Transparent
				}))
				ui.Text(item).Style(s.SingleLine(true))
			})
		}
	})
	return sel.Trigger
}

func stringDropdown(name string, value *ui.Signal[string], values func() []string) ui.Element {
	return dropdown(name, value, values, func(v string) string { return v })
}

func optionDropdown(name string, value *ui.Signal[int], items ...string) ui.Element {
	return dropdown(name, value, func() []int {
		ids := make([]int, len(items))
		for i := range items {
			ids[i] = i
		}
		return ids
	}, func(i int) string { return items[i] })
}
