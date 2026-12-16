package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window's size before the user changes it, and the least that shows both
// panels.
const (
	Width     = 1520
	Height    = 960
	MinWidth  = 560
	MinHeight = 360
)

var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	panels = s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Stretch))
	panel  = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	inside = s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(20), s.Gap(12))
	muted  = s.TextColor(s.Palette.TextMuted)
	strong = s.FontWeight(s.Bold)
	banner = s.Of(
		s.Width(s.Fill), s.MaxHeight(s.Percent(50)), s.NoShrink(true), s.Padding(16, 20), s.Gap(6),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Danger), s.Background(s.Palette.Surface),
	)
)

// View returns the window's view of m. quit ends the app.
func View(m *Model, quit func()) func() {
	return func() {
		ui.Shortcut(ui.Cmd, ui.KeyQ, quit)
		ui.Column().Style(page).Children(func() {
			ui.Show(func() bool { return m.phase.Get() == phaseFailed }, func() { failureBanner(m) })
			ui.Row().Style(panels).Children(func() {
				lightsPanel(m)
				ui.Divider()
				fanPanel(m)
			})
		})
	}
}

func failureBanner(m *Model) {
	ui.ScrollView().Role(ui.RoleAlert).Label("Configuration error").Style(banner).Children(func() {
		ui.Text("Castle could not load its configuration").Style(strong, s.TextColor(s.Palette.Danger))
		ui.Show(func() bool { return m.failure.Get().path != "" }, func() {
			ui.Text(func() string { return m.failure.Get().path }).Style(muted).Selectable()
		})
		ui.Text(func() string { return m.failure.Get().problems }).Selectable()
	})
}

// devicePanel is the frame the panels share: a header, and what ready makes
// once the configuration is loaded.
func devicePanel(m *Model, h header, ready func()) {
	ui.Column().Role(ui.RoleRegion).Label(h.name + " panel").Style(panel).Children(func() {
		ui.ScrollView().Style(inside).Children(func() {
			h.level, h.size = 1, 20
			deviceHeader(h)
			ui.Show(func() bool { return m.phase.Get() == phaseReady }, ready, func() {
				ui.Text(func() string {
					if m.phase.Get() == phaseFailed {
						return "No configuration"
					}
					return "Loading…"
				}).Style(muted)
			})
		})
	})
}

// deviceEntry puts the address under the name, as either may be long enough to
// need the panel's whole width.
func deviceEntry(name, address func() string) {
	ui.Column().Children(func() {
		ui.Text(name)
		ui.Text(address).Style(muted)
	})
}
