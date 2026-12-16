package ui

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/elgato"
)

// The warmth the slider offers, in kelvin. Its steps are coarser than those of
// the light, so each comes back from mireds as the one it was.
const (
	minKelvin  = 2900
	maxKelvin  = 7000
	kelvinStep = 50
)

var (
	wide     = s.Of(s.Width(s.Fill))
	section  = s.Of(wide, s.Gap(12))
	control  = s.Of(wide, s.Gap(4))
	line     = s.Of(wide, s.Gap(8), s.Align(s.Center))
	stretchy = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
	// spinnerSlot keeps its size while empty, so nothing moves.
	spinnerSlot = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
)

func lightsPanel(m *Model) {
	// The controller is there once the phase is ready.
	linked := func() bool { return m.phase.Get() == phaseReady && m.lightsLinked.Get() }
	devicePanel(m, header{
		name: "Lights",
		status: func() string {
			if !linked() {
				return ""
			}
			return m.lights.all().status()
		},
		unreachable: func() bool { return linked() && m.lights.all().unreachable() },
		reconnect:   func() { m.lights.all().reconnect() },
	}, func() {
		ui.Row().Style(line).Children(func() {
			ui.Text("Both").Style(stretchy)
			ui.Switch(m.lightsLinked, "").Label("Both").OnChange(m.linkChanged)
		})
		ui.Show(m.lightsLinked, func() {
			lightGroupControls(m.lights.all(), "")
		}, func() {
			for i, l := range m.lights.lights {
				ui.Divider()
				lightSection(m.lights.only(i), l.label)
			}
		})
	})
}

func lightSection(g lightGroup, label string) {
	ui.Column().Role(ui.RoleGroup).Label(label + " light").Style(section).Children(func() {
		deviceHeader(header{
			name: label, level: 2, size: 16,
			status: g.status, unreachable: g.unreachable, reconnect: g.reconnect,
		})
		lightGroupControls(g, label)
	})
}

// lightGroupControls makes the controls of g. owner goes before their names,
// unless it is empty.
func lightGroupControls(g lightGroup, owner string) {
	name := func(control string) string {
		if owner == "" {
			return control
		}
		return owner + " " + strings.ToLower(control)
	}
	powerControl(g, name("Power"))
	sliderControl(g, slider{
		control: brightness, title: "Brightness", name: name("Brightness"),
		low: elgato.MinBrightness, high: elgato.MaxBrightness, step: 1,
		format:   func(v int) string { return fmt.Sprintf("%d%%", v) },
		position: func(v int) int { return v },
		value:    func(p int) int { return p },
	})
	sliderControl(g, slider{
		control: warmth, title: "Warmth", name: name("Warmth"),
		low: minKelvin, high: maxKelvin, step: kelvinStep,
		format:   func(v int) string { return fmt.Sprintf("%d K", kelvinPosition(v)) },
		position: kelvinPosition,
		value:    elgato.MiredsFromKelvin,
	})
	identifyControl(g, name("Identify"))
}

// kelvinPosition is the step of the warmth slider nearest to mireds.
func kelvinPosition(mireds int) int {
	k := int(math.Round(float64(elgato.KelvinFromMireds(mireds))/kelvinStep)) * kelvinStep
	return min(max(k, minKelvin), maxKelvin)
}

func powerControl(g lightGroup, name string) {
	on := ui.NewSignal(false)
	ui.Watch(g.isOn, func(v, _ bool) { on.Set(v) })
	ui.Column().Style(control).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text("Power").Style(stretchy)
			pendingSpinner(g, power, name)
			ui.Switch(on, "").Label(name).
				Disabled(func() bool { return !g.enabled(power) }).
				OnChange(func() {
					value := 0
					if on.Peek() {
						value = 1
					}
					g.set(power, value)
				})
		})
		controlProblem(g, power, name)
	})
}

// slider describes a slider of a light setting. The setting's values and the
// slider's positions may be in different units.
type slider struct {
	control         lightControl
	title, name     string
	low, high, step int
	format          func(value int) string
	position        func(value int) int
	value           func(position int) int
}

func sliderControl(g lightGroup, sl slider) {
	position := ui.NewSignal(float64(sl.low))
	shown := func() float64 {
		v, known := g.shown(sl.control)
		if !known {
			return float64(sl.low)
		}
		return float64(sl.position(v))
	}
	ui.Watch(shown, func(p, _ float64) { position.Set(p) })
	mixed := func() bool { return g.mixed(sl.control) }

	ui.Column().Style(control).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(sl.title).Style(stretchy)
			pendingSpinner(g, sl.control, sl.name)
			ui.Show(mixed, func() { ui.Text("mixed").Style(muted) })
			ui.Text(func() string {
				v, known := g.shown(sl.control)
				if !known {
					return "–"
				}
				return sl.format(v)
			})
		})
		ui.StepSlider(position, float64(sl.low), float64(sl.high), float64(sl.step)).
			Label(sl.name).
			Description(func() string {
				if mixed() {
					return "mixed"
				}
				return ""
			}).
			Style(wide).
			Disabled(func() bool { return !g.enabled(sl.control) }).
			OnChange(func() {
				// A drag goes on after its slider is disabled.
				if !g.enabled(sl.control) {
					position.Set(shown())
					return
				}
				g.set(sl.control, sl.value(int(position.Peek())))
			})
		controlProblem(g, sl.control, sl.name)
	})
}

func identifyControl(g lightGroup, name string) {
	ui.Column().Style(control).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Button("Identify").Label(name).
				Disabled(func() bool { return !g.enabled(identify) }).
				OnClick(func() { g.set(identify, 0) })
			pendingSpinner(g, identify, name)
		})
		controlProblem(g, identify, name)
	})
}

func pendingSpinner(g lightGroup, c lightControl, name string) {
	ui.Box().Style(spinnerSlot).Children(func() {
		ui.Show(func() bool { return g.pending(c) }, func() { ui.Spinner().Label(name + " pending") })
	})
}

func controlProblem(g lightGroup, c lightControl, name string) {
	ui.Show(func() bool { return g.problem(c) != "" }, func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(func() string { return g.problem(c) }).Role(ui.RoleAlert).
				Style(stretchy, s.TextColor(s.Palette.Danger))
			ui.Button("Retry").Label("Retry " + name).OnClick(func() { g.retry(c) })
		})
	})
}
