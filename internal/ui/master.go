package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var masterBar = s.Of(wide, s.NoShrink(true), s.Padding(16, 16, 0, 16), s.Gap(12), s.Align(s.Center), s.Justify(s.Center))

// masterPower makes the buttons that turn every device on or off. They are in
// the middle, above both panels, as they belong to neither.
func masterPower(m *Model) {
	const name = "All devices"
	ui.Row().Style(masterBar).Children(func() {
		ui.Text(name).Style(s.FontWeight(s.Semibold))
		offOnPair(name, m.allPower, m.canPowerAll, m.powerAll)
	})
}

// allPower is the power of every device that is not unreachable, known only if
// they are all known and alike.
func (m *Model) allPower() (value int, known bool) {
	if m.phase.Get() != phaseReady {
		return 0, false
	}
	any := false
	agrees := func(v int, k bool) bool {
		if !k || any && v != value {
			return false
		}
		value, any = v, true
		return true
	}
	for i, l := range m.lights.lights {
		if l.link.Get() != linkUnreachable && !agrees(m.lights.only(i).shown(power)) {
			return 0, false
		}
	}
	if l := m.fan.link.Get(); l != fanUnreachable && l != fanUnopened && !agrees(m.fan.shown(fanPower)) {
		return 0, false
	}
	return value, any
}

func (m *Model) canPowerAll() bool {
	return m.phase.Get() == phaseReady && (m.lights.all().enabled(power) || m.fan.enabled(fanPower))
}

// powerAll turns every device that can be reached on or off, whatever it shows
// now. How each takes it shows in its panel.
func (m *Model) powerAll(value int) {
	m.lights.all().set(power, value)
	m.fan.set(fanPower, value)
}
