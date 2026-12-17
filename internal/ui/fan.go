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
		canRetry: func() bool { return ready() && m.fan.canRetry() },
		retry:    func() { m.fan.retryLink() },
	}, func() {
		fc := m.fan
		fanSwitch(fc, fanPower, "Power", "Fan power")
		fanModeControl(fc)
		fanSwitch(fc, fanRotation, "Rotation", "Fan rotation")
		fanTimerControl(fc)
		fanSwitch(fc, fanBeep, "Beep", "Fan beep")
	})
}

// fanSwitch makes a switch, or two buttons while there is no known state for a
// switch to show.
func fanSwitch(fc *fanController, c fanControl, title, name string) {
	ui.Column().Style(control).Children(func() {
		ui.Row().Style(tallLine).Children(func() {
			ui.Text(title).Style(stretchy)
			fanProgress(fc, c, name)
			ui.Show(fc.known, func() { knownSwitch(fc, c, name) }, func() { onOffButtons(fc, c, name) })
		})
		fanControlProblem(fc, c, name)
	})
}

func knownSwitch(fc *fanController, c fanControl, name string) {
	shown := func() bool {
		v, _ := fc.shown(c)
		return v != 0
	}
	on := ui.NewSignal(false)
	ui.Watch(shown, func(v, _ bool) { on.Set(v) })
	ui.Switch(on, "").Label(name).
		Disabled(func() bool { return !fc.enabled(c) }).
		OnChange(func() {
			value := 0
			if on.Peek() {
				value = 1
			}
			fc.set(c, value)
		})
}

func onOffButtons(fc *fanController, c fanControl, name string) {
	ui.ToggleGroup(func() {
		for value, label := range []string{"Off", "On"} {
			ui.Button(label).Role(ui.RoleToggleButton).Label(name + " " + label).
				Checked(func() bool {
					v, known := fc.shown(c)
					return known && v == value
				}).
				OnClick(func() { fc.set(c, value) })
		}
	}).Label(name).Disabled(func() bool { return !fc.enabled(c) })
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
			segments.Choice(i).Style(s.Grow(1), s.Basis(s.Auto)).OnClick(func() { choose(i) })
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
