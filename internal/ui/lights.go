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

var section = s.Of(wide, s.Gap(12))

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
		canRetry:   func() bool { return linked() && m.lights.all().unreachable() },
		retry:      func() { m.lights.all().reconnect() },
		retryLabel: "Retry",
		health:     func() health { return m.lights.all().health() },
		tile: lampTile(func() (lightGroup, bool) {
			if m.phase.Get() != phaseReady {
				return lightGroup{}, false
			}
			return m.lights.all(), true
		}),
		extra: func() {
			ui.Show(func() bool { return m.phase.Get() == phaseReady }, func() { bothButton(m) })
		},
	}, func() {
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

// The width stays the same when the label turns bold.
var bothLook = s.Of(s.Width(64), s.Justify(s.Center), segment)

// bothButton is pressed while one set of controls drives both lights. It is in
// the header, which stays in place when the controls below it change.
func bothButton(m *Model) {
	ui.Button("Both").Role(ui.RoleToggleButton).
		Tooltip("Control both lights together").
		Style(bothLook).
		Checked(m.lightsLinked.Get).
		OnClick(func() { m.linkLights(!m.lightsLinked.Peek()) })
}

// lampTile shows the lights that group gives in the colour and brightness they
// are set to. group gives false until there are any.
func lampTile(group func() (lightGroup, bool)) tile {
	return tile{icon: lampIcon, ink: lampInk, lit: func() (s.Color, float32, bool) {
		g, ok := group()
		if !ok || !g.isOn() {
			return s.Color{}, 0, false
		}
		level, _ := g.shown(brightness)
		return g.color(), float32(level) / elgato.MaxBrightness, true
	}}
}

// color is the warmth of g as a colour, neutral while it is not known.
func (g lightGroup) color() s.Color {
	mireds, known := g.shown(warmth)
	if !known {
		return neutral
	}
	return kelvinColor(kelvinPosition(mireds))
}

// health is bad if any light of g is unreachable.
func (g lightGroup) health() health {
	switch {
	case g.unreachable():
		return healthBad
	case g.count(linkConnected) == len(g.members):
		return healthGood
	default:
		return healthWaiting
	}
}

func lightSection(g lightGroup, label string) {
	ui.Column().Role(ui.RoleGroup).Label(label + " light").Style(section).Children(func() {
		deviceHeader(header{
			name: label, level: 2, size: 16, tileSize: 36,
			tile:   lampTile(func() (lightGroup, bool) { return g, true }),
			health: g.health,
			status: g.status, canRetry: g.unreachable, retry: g.reconnect, retryLabel: "Retry",
		})
		lightGroupControls(g, label)
		// Only here, as it is for telling the lights apart.
		identifyControl(g, label+" identify")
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
		knob:     g.color,
		paint: func(p *ui.Painter, bar ui.Rect, x float32, c s.Color) {
			p.Fill(bar, track, trackHeight/2)
			bar.W = x - bar.X
			p.FillGradient(bar, ui.LinearGradient{Angle: 90, From: c.Alpha(0.35), To: c}, trackHeight/2)
		},
	})
	sliderControl(g, slider{
		control: warmth, title: "Warmth", name: name("Warmth"),
		low: minKelvin, high: maxKelvin, step: kelvinStep,
		format:   func(v int) string { return fmt.Sprintf("%d K", kelvinPosition(v)) },
		position: kelvinPosition,
		value:    elgato.MiredsFromKelvin,
		knob:     g.color,
		paint: func(p *ui.Painter, bar ui.Rect, _ float32, _ s.Color) {
			p.FillGradient(bar, warmthScale, trackHeight/2)
		},
	})
}

// kelvinPosition is the step of the warmth slider nearest to mireds.
func kelvinPosition(mireds int) int {
	k := int(math.Round(float64(elgato.KelvinFromMireds(mireds))/kelvinStep)) * kelvinStep
	return min(max(k, minKelvin), maxKelvin)
}

func powerControl(g lightGroup, name string) {
	ui.Column().Style(control).Children(func() {
		ui.Row().Style(tallLine).Children(func() {
			ui.Text("Power").Style(stretchy)
			pendingSpinner(g, power, name)
			offOnPair(name, func() (int, bool) { return g.shown(power) },
				func() bool { return g.enabled(power) }, func(v int) { g.set(power, v) })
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
	// knob is the colour in the knob. paint paints the track, whose knob is at
	// x and has the colour c.
	knob  func() s.Color
	paint func(p *ui.Painter, bar ui.Rect, x float32, c s.Color)
}

// warmthScale has the colour of each warmth where the slider's knob shows it.
var warmthScale = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
	{Color: amber, At: 0},
	{Color: neutral, At: float32(neutralKelvin-minKelvin) / (maxKelvin - minKelvin)},
	{Color: daylit, At: 1},
}}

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
			}).Style(s.FontWeight(s.Semibold))
		})
		low, high := float64(sl.low), float64(sl.high)
		// Draw follows no signals, so it paints what the effect below left.
		at, knob := float32(0), neutral
		el := ui.SliderBase(position, low, high, ui.SliderOptions{Step: float64(sl.step)})
		ui.Effect(func() {
			at = float32(min(max((position.Get()-low)/(high-low), 0), 1))
			knob = sl.knob()
			el.Repaint()
		})
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			drawSlider(p, r, at, knob, func(bar ui.Rect, x float32) { sl.paint(p, bar, x, knob) })
		}).
			Label(sl.name).
			Description(func() string {
				if mixed() {
					return "mixed"
				}
				return ""
			}).
			Style(sliderLook).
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
	spinnerBox(func() bool { return g.pending(c) }, name)
}

func controlProblem(g lightGroup, c lightControl, name string) {
	problemRow(func() string { return g.problem(c) }, name, func() bool { return true }, func() { g.retry(c) })
}
