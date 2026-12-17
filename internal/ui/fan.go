package ui

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/philips"
)

// fanModes are the modes in the order they show.
var fanModes = [...]struct {
	mode  philips.Mode
	label string
}{
	{philips.Speed1, "1"},
	{philips.Speed2, "2"},
	{philips.Speed3, "3"},
	{philips.Natural, "Natural"},
	{philips.Sleep, "Sleep"},
}

// fanTimerOptions has the option for each number of hours at that index.
var fanTimerOptions = [...]string{
	"Off", "1 h", "2 h", "3 h", "4 h", "5 h", "6 h", "7 h", "8 h", "9 h", "10 h", "11 h", "12 h",
}

func fanPanel(m *Model) {
	// The controller is there once the phase is ready.
	ready := func() bool { return m.phase.Get() == phaseReady }
	devicePanel(m, header{
		name: "Fan",
		status: func() string {
			if !ready() {
				return ""
			}
			return m.fan.status()
		},
		canRetry:   ready,
		busy:       func() bool { return ready() && m.fan.refreshing() },
		retry:      func() { m.fan.refresh() },
		retryLabel: "Refresh",
		health:     func() health { return m.fan.health() },
		tile: tile{icon: fanIcon, ink: s.RGB(255, 255, 255), lit: func() (s.Color, float32, bool) {
			if !ready() {
				return s.Color{}, 0, false
			}
			v, _ := m.fan.shown(fanPower)
			return airColor, 0, v != 0
		}},
	}, func() {
		fc := m.fan
		fanSwitch(fc, fanPower, "Power", "Fan power")
		fanModeControl(fc)
		fanSwitch(fc, fanRotation, "Rotation", "Fan rotation")
		fanTimerControl(fc)
		fanSwitch(fc, fanBeep, "Beep", "Fan beep")
	})
}

// health is waiting while the fan answers without having reported its state.
func (fc *fanController) health() health {
	switch fc.link.Get() {
	case fanConnected:
		if !fc.known() {
			return healthWaiting
		}
		return healthGood
	case fanUnreachable, fanUnopened:
		return healthBad
	default:
		return healthWaiting
	}
}

var modeSegment = s.Of(s.Grow(1), s.Basis(s.Auto), s.MinHeight(30), segment)

func fanSwitch(fc *fanController, c fanControl, title, name string) {
	ui.Column().Style(control).Children(func() {
		ui.Row().Style(tallLine).Children(func() {
			ui.Text(title).Style(stretchy)
			fanProgress(fc, c, name)
			offOnPair(name, func() (int, bool) { return fc.shown(c) },
				func() bool { return fc.enabled(c) }, func(v int) { fc.set(c, v) })
		})
		fanControlProblem(fc, c, name)
	})
}

func fanModeControl(fc *fanController) {
	const name = "Fan mode"
	// No segment is chosen for a mode that is not known or has no name here.
	shown := func() int {
		v, known := fc.shown(fanMode)
		if !known {
			return -1
		}
		for i, m := range fanModes {
			if int(m.mode) == v {
				return i
			}
		}
		return -1
	}
	labels := make([]string, len(fanModes))
	for i, m := range fanModes {
		labels[i] = m.label
	}
	chosen := ui.NewSignal(-1)
	ui.Watch(shown, func(v, _ int) { chosen.Set(v) })
	choose := func(i int) {
		fc.set(fanMode, int(fanModes[i].mode))
		chosen.Set(shown())
	}

	ui.Column().Style(control).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text("Mode").Style(stretchy)
			fanProgress(fc, fanMode, name)
		})
		segments := ui.Segmented(chosen, labels...)
		segments.Label(name).
			Disabled(func() bool { return !fc.enabled(fanMode) }).
			OnChange(func() { choose(chosen.Peek()) })
		for i := range fanModes {
			// The mode already shown must be sent too, as it turns the fan on.
			// A segment does not report a click on the one chosen.
			segments.Choice(i).Style(modeSegment).OnClick(func() { choose(i) })
		}
		fanControlProblem(fc, fanMode, name)
	})
}

func fanTimerControl(fc *fanController) {
	const name = "Fan timer"
	shown := func() string {
		v, known := fc.shown(fanTimer)
		if !known || v >= len(fanTimerOptions) {
			return ""
		}
		return fanTimerOptions[v]
	}
	chosen := ui.NewSignal("")
	ui.Watch(shown, func(v, _ string) { chosen.Set(v) })
	// What is left of the last timer says nothing of one just chosen.
	running := func() bool { return fc.minutesLeft.Get() >= 0 && !fc.commands[fanTimer].Get().active() }

	ui.Column().Style(control).Children(func() {
		ui.Row().Style(tallLine).Children(func() {
			ui.Text("Timer").Style(stretchy)
			ui.Show(running, func() {
				ui.Text(func() string { return fmt.Sprintf("%d min left", fc.minutesLeft.Get()) }).Style(muted)
			})
			fanProgress(fc, fanTimer, name)
			ui.Select(chosen, fanTimerOptions[:]).Label(name).Style(s.MinWidth(80)).
				Disabled(func() bool { return !fc.enabled(fanTimer) }).
				OnChange(func() {
					fc.set(fanTimer, slices.Index(fanTimerOptions[:], chosen.Peek()))
					chosen.Set(shown())
				})
		})
		fanControlProblem(fc, fanTimer, name)
	})
}

// fanProgress shows that a command waits, or that the fan did not say how it
// went.
func fanProgress(fc *fanController, c fanControl, name string) {
	ui.Show(func() bool { return fc.unconfirmed(c) }, func() {
		ui.Text("sent, unconfirmed").Label(name + " sent, unconfirmed").Role(ui.RoleStatus).Style(muted)
	}, func() {
		spinnerBox(func() bool { return fc.pending(c) }, name)
	})
}

func fanControlProblem(fc *fanController, c fanControl, name string) {
	problemRow(func() string { return fc.problem(c) }, name, func() bool { return fc.enabled(c) }, func() { fc.retry(c) })
}
