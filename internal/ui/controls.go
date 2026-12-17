package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What the controls of every device are made of.
var (
	wide    = s.Of(s.Width(s.Fill))
	control = s.Of(wide, s.Gap(4))
	line    = s.Of(wide, s.Gap(8), s.Align(s.Center))
	// tallLine is as high as the highest control that can be in it, so nothing
	// below moves when one comes or goes.
	tallLine = s.Of(line, s.MinHeight(32))
	stretchy = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
	// spinnerSlot keeps its size while empty, so nothing moves.
	spinnerSlot = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	// segment shows what is chosen in the accent.
	segment = s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold))
	// The width keeps the pairs alike, whichever side is bold.
	pairSegment = s.Of(s.Width(48), s.Justify(s.Center), segment)
)

// spinnerBox shows a spinner while the control called name is pending.
func spinnerBox(pending func() bool, name string) {
	ui.Box().Style(spinnerSlot).Children(func() {
		ui.Show(pending, func() { ui.Spinner().Label(name + " pending") })
	})
}

// problemRow shows what went wrong with the control called name, with Retry,
// unless problem gives "".
func problemRow(problem func() string, name string, enabled func() bool, retry func()) {
	ui.Show(func() bool { return problem() != "" }, func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(problem).Role(ui.RoleAlert).Style(stretchy, s.TextColor(s.Palette.Danger))
			ui.Button("Retry").Label("Retry " + name).Disabled(func() bool { return !enabled() }).OnClick(retry)
		})
	})
}

// offOnPair makes the buttons Off and On of the control called name. It is used
// rather than a switch, which could not show that the state is not known. shown
// gives 0 for off, and choose gets 0 or 1, also for the side already chosen.
func offOnPair(name string, shown func() (value int, known bool), enabled func() bool, choose func(value int)) {
	pair := ui.ToggleGroup(func() {
		for value, label := range []string{"Off", "On"} {
			ui.Button(label).Role(ui.RoleToggleButton).Label(name + " " + label).
				Checked(func() bool {
					v, known := shown()
					return known && v == value
				}).
				OnClick(func() { choose(value) })
		}
	})
	pair.Label(name).Disabled(func() bool { return !enabled() })
	for i := range 2 {
		pair.Choice(i).Style(pairSegment)
	}
}
