package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/elgato"
)

var offState = elgato.State{On: false, Brightness: 14, Mireds: 250}

type labelled struct {
	role ui.AccessRole
	name string
}

var (
	linkedControls = []labelled{
		{ui.RoleToggleButton, "Power On"}, {ui.RoleSlider, "Brightness"}, {ui.RoleSlider, "Warmth"},
	}
	leftControls = []labelled{
		{ui.RoleToggleButton, "Left power On"}, {ui.RoleSlider, "Left brightness"}, {ui.RoleSlider, "Left warmth"}, {ui.RoleButton, "Left identify"},
	}
	rightControls = []labelled{
		{ui.RoleToggleButton, "Right power On"}, {ui.RoleSlider, "Right brightness"}, {ui.RoleSlider, "Right warmth"}, {ui.RoleButton, "Right identify"},
	}
)

func (h *house) expectEnabled(controls []labelled, want ...bool) {
	h.Helper()
	for i, c := range controls {
		if a := h.access(c.role, c.name); a.Disabled == want[i] {
			h.Errorf("%s has enabled %v, want %v", c.name, !a.Disabled, want[i])
		}
	}
}

func (h *house) expectRetry(name string, want bool) {
	h.Helper()
	if _, got := h.tt.AccessByRole(ui.RoleButton, "Retry "+name); got != want {
		h.Errorf("Retry %s shows: %v, want %v", name, got, want)
	}
}

func TestLinkedLayout(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.expectText("Connecting…")
		h.expectEnabled(linkedControls, false, false, false)
		if !h.access(ui.RoleToggleButton, "Both").Checked {
			t.Error("Both is off")
		}
		h.expectNoText("Left")
		h.expectNoText("Identify")

		h.connect(left)
		h.expectText("Connected, connecting to Right…")
		h.expectEnabled(linkedControls, true, true, true)
		h.expectText("14%")
		h.expectText("4000 K")
		h.expectNoText("mixed")

		h.connect(right)
		h.expectText("Connected")
		h.expectRetry("Lights", false)
		h.expectText("mixed")
		for _, name := range []string{"Brightness", "Warmth"} {
			if a := h.access(ui.RoleSlider, name); a.Description != "mixed" {
				t.Errorf("%s is described as %q, want mixed", name, a.Description)
			}
		}
		h.expectBoth("")
	})
}

func TestUnlinkedLayout(t *testing.T) {
	inHouse(t, false, func(h *house) {
		h.tt.Resize(Width, tallHeight)
		h.expectEnabled(leftControls, false, false, false, false)
		h.states[right] = offState
		h.connect(left)
		h.expectEnabled(leftControls, true, true, true, true)
		h.expectEnabled(rightControls, false, false, false, false)
		h.connect(right)
		h.expectEnabled(rightControls, true, false, false, true)
		h.expectNoText("mixed")
		if l, r := h.access(ui.RoleToggleButton, "Left power On"), h.access(ui.RoleToggleButton, "Right power On"); l.Bounds.Y >= r.Bounds.Y || !l.Checked || r.Checked {
			t.Errorf("want Left, on, above Right, off: %+v and %+v", l, r)
		}

		h.click("Right power On")
		h.expect(left, "")
		h.expect(right, "set on=true")
		h.expectEnabled(rightControls, true, true, true, true)
		h.obey(right)
		h.slide("Left brightness", 1)
		h.expect(left, "set brightness=100")
		h.expect(right, "")
		h.obey(left)
		h.click("Left identify")
		h.expect(left, "identify")
		h.expect(right, "")
	})
}

func TestHeaders(t *testing.T) {
	type outcome int
	const (
		waits outcome = iota
		answers
		fails
	)
	tests := []struct {
		name                         string
		left, right                  outcome
		linked, leftText, rightText  string
		retry, retryLeft, retryRight bool
	}{
		{"connecting", waits, waits, "Connecting…", "Connecting…", "Connecting…", false, false, false},
		{"connected", answers, answers, "Connected", "Connected", "Connected", false, false, false},
		{"unreachable", fails, fails, "Unreachable", "Unreachable", "Unreachable", true, true, true},
		{"one connecting", answers, waits, "Connected, connecting to Right…", "Connected", "Connecting…", false, false, false},
		{"one unreachable", answers, fails, "Connected, Right unreachable", "Connected", "Unreachable", true, false, true},
		{"none connected", fails, waits, "Connecting to Right…, Left unreachable", "Unreachable", "Connecting…", true, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inHouse(t, true, func(h *house) {
				h.tt.Resize(Width, tallHeight)
				for name, o := range map[string]outcome{left: tc.left, right: tc.right} {
					switch o {
					case answers:
						h.connect(name)
					case fails:
						h.fail(name, errSilent)
					}
				}
				h.expectText(tc.linked)
				h.expectRetry("Lights", tc.retry)

				h.click("Both")
				h.expectRetry("Lights", false)
				h.expectRetry("Left", tc.retryLeft)
				h.expectRetry("Right", tc.retryRight)
				for name, want := range map[string]string{left: tc.leftText, right: tc.rightText} {
					if got := h.sectionStatus(name); got != want {
						t.Errorf("%s says %q, want %q", name, got, want)
					}
				}
			})
		})
	}
}

// sectionStatus is the first status line from the top of a light's section.
func (h *house) sectionStatus(name string) string {
	h.Helper()
	top := h.access(ui.RoleGroup, name+" light").Bounds.Y
	for _, a := range h.tt.AccessAll() {
		if a.Role == ui.RoleStatus && a.Bounds.Y >= top {
			if a.Name != "" {
				return a.Name
			}
			return a.Value
		}
	}
	return ""
}

func TestHeaderRetry(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.connect(left)
		h.fail(right, errSilent)
		h.click("Retry Lights")
		h.expect(left, "")
		h.expectText("Connected, connecting to Right…")
		h.expectRetry("Lights", false)
		h.fail(right, errSilent)
		h.expectText("Connected, Right unreachable")

		// What is chosen meanwhile waits for the light, as at start-up.
		h.click("Retry Lights")
		h.slide("Brightness", 1)
		h.expect(right, "read")
		h.obey(left)
		h.connect(right)
		h.expect(right, "set brightness=100")
		h.obey(right)
		h.expectText("Connected")

		h.click("Both")
		h.do(h.m.lights.readAll)
		h.fail(left, errSilent)
		h.obey(right)
		h.click("Retry Left")
		h.expectEnabled(leftControls, false, false, false, false)
		h.expect(right, "")
		h.connect(left)
	})
}

func TestBothSwitch(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		h.click("Both")
		if h.access(ui.RoleToggleButton, "Both").Checked {
			t.Error("Both is on after a click")
		}
		h.click("Both")
		h.expectBoth("")
		if len(h.saved) != 2 || h.saved[0].LightsLinked || !h.saved[1].LightsLinked {
			t.Errorf("saved %+v, want off then on", h.saved)
		}
	})
}

func TestBothStaysUnderThePointer(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.connect(left)
		h.fail(right, errSilent)
		h.expectRetry("Lights", true)
		if title := h.access(ui.RoleHeading, "Lights").Bounds; title.H > 40 {
			t.Errorf("the title wraps in the narrowest window: %v", title)
		}
		was := h.access(ui.RoleToggleButton, "Both").Bounds
		h.click("Both")
		h.expectRetry("Lights", false)
		is := h.access(ui.RoleToggleButton, "Both").Bounds
		middle := was.Y + was.H/2
		if is.X != was.X || is.W != was.W || middle <= is.Y || middle >= is.Y+is.H {
			t.Errorf("Both moved from %v to %v", was, is)
		}
	})
}

func TestLinkedInput(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		h.click("Power Off")
		h.expectBoth("set on=false")
		h.expectEnabled(linkedControls, true, false, false)
		if _, ok := h.tt.AccessByRole(ui.RoleProgress, "Power pending"); !ok {
			t.Error("no spinner")
		}
		h.obey(left)
		h.obey(right)
		h.click("Power On")
		h.expectBoth("set on=true")
		h.obey(left)
		h.obey(right)

		h.slide("Warmth", 0)
		h.expectBoth("set mireds=344")
		h.obey(left)
		h.obey(right)
		h.expectText("2900 K")
	})
}

func TestDragSendsLatest(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		box := h.access(ui.RoleSlider, "Brightness").Bounds
		h.tt.Press(pointOn(box, 0), 0)
		h.settle()
		h.expectBoth("set brightness=2")
		for _, f := range []float32{0.3, 0.6, 1} {
			h.tt.MoveTo(pointOn(box, f))
			h.settle()
		}
		h.tt.Release(pointOn(box, 1))
		h.expectBoth("set brightness=2")
		h.expectText("100%")
		for _, name := range []string{left, right} {
			h.obey(name)
			h.expectText("100%")
			h.expect(name, "set brightness=100")
			h.obey(name)
			h.expect(name, "")
		}
	})
}

func TestDragEndsWhenSliderIsDisabled(t *testing.T) {
	tests := []struct {
		name    string
		end     func(h *house)
		problem string
	}{
		{"light lost", func(h *house) { h.fail(left, errSilent) }, silentProblem},
		{"light switched off elsewhere", func(h *house) { h.reply(left, offState) }, refusedChange},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inConnectedHouse(t, false, func(h *house) {
				g := h.m.lights.only(0)
				expectSlider := func() {
					t.Helper()
					if got := h.access(ui.RoleSlider, "Left brightness").Now; got != float64(leftState.Brightness) {
						t.Errorf("the slider is at %v, want %d", got, leftState.Brightness)
					}
				}
				box := h.access(ui.RoleSlider, "Left brightness").Bounds
				h.tt.Press(pointOn(box, 0.3), 0)
				h.settle()
				tc.end(h)
				h.tt.MoveTo(pointOn(box, 0.8))
				h.settle()
				expectSlider()
				h.tt.Release(pointOn(box, 0.8))
				h.settle()
				expectSlider()
				h.expect(left, "")
				h.expectProblem(g, brightness, tc.problem)

				h.do(h.light(left).read)
				h.obey(left)
				expectSlider()
			})
		})
	}
}

func TestKeyboard(t *testing.T) {
	inConnectedHouse(t, false, func(h *house) {
		if err := h.tt.Focus("Left brightness"); err != nil {
			t.Fatal(err)
		}
		h.tt.Key(0, ui.KeyRight)
		h.settle()
		h.expect(left, "set brightness=15")
	})
}

func TestLinkedWithOneLightOff(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.states[right] = offState
		h.connect(left)
		h.connect(right)
		h.expectEnabled(linkedControls, true, true, true)
		if !h.access(ui.RoleToggleButton, "Power On").Checked {
			t.Error("power shows off while a light is on")
		}
		h.slide("Brightness", 1)
		h.expectBoth("set brightness=100")
		h.obey(left)
		h.obey(right)
		if h.states[right].On {
			t.Error("the drag turned a light on")
		}
		// On is chosen already, and brings on the light that is off.
		h.click("Power On")
		h.expectBoth("set on=true")
	})
}

func TestLinkedWithOnlySecondLight(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.fail(left, errSilent)
		h.connect(right)
		h.expectText("40%")
		h.expectText("5000 K")
		h.expectNoText("mixed")
		h.click("Power Off")
		h.slide("Brightness", 0)
		h.expect(left, "")
		h.expect(right, "set on=false")
	})
}

func TestProblemBesideControl(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		h.slide("Brightness", 1)
		h.obey(left)
		h.fail(right, errSilent)
		h.expectText("Right: " + silentProblem)
		h.expectText("100%")
		h.expectText("Connected, Right unreachable")
		h.click("Retry Brightness")
		h.expect(left, "")
		h.expect(right, "set brightness=100")
		h.obey(right)
		h.expectNoText(silentProblem)
		h.expectText("Connected")

		h.click("Both")
		h.slide("Left warmth", 0)
		h.fail(left, errStatus)
		h.expectText(statusProblem)
		if got := h.access(ui.RoleSlider, "Left warmth").Now; got != 4000 {
			t.Errorf("the slider is at %v after the failure, want 4000", got)
		}
	})
}

func TestReadThatMovesControlSendsNothing(t *testing.T) {
	for _, linked := range []bool{true, false} {
		inConnectedHouse(t, linked, func(h *house) {
			h.do(h.m.lights.readAll)
			h.reply(left, elgato.State{On: true, Brightness: 77, Mireds: 211})
			h.expectText("77%")
			h.expectText("4750 K")
			h.reply(right, offState)
			h.pass(time.Second)
			h.expectBoth("")
		})
	}
}

func TestKelvinSurvivesMireds(t *testing.T) {
	for k := minKelvin; k <= maxKelvin; k += kelvinStep {
		if got := kelvinPosition(elgato.MiredsFromKelvin(k)); got != k {
			t.Errorf("%d K comes back as %d K", k, got)
		}
	}
	for mireds, want := range map[int]int{142: maxKelvin, 345: minKelvin} {
		if got := kelvinPosition(mireds); got != want {
			t.Errorf("%d mireds shows at %d K, want %d K", mireds, got, want)
		}
	}
}
