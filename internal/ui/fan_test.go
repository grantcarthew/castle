package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/philips"
)

var (
	unknownFanControls = []labelled{
		{ui.RoleToggleButton, "Fan power Off"}, {ui.RoleToggleButton, "Fan power On"},
		{ui.RoleRadio, "1"}, {ui.RoleRadio, "Natural"}, {ui.RoleRadio, "Sleep"},
		{ui.RoleToggleButton, "Fan rotation Off"}, {ui.RoleToggleButton, "Fan rotation On"},
		{ui.RolePopUpButton, "Fan timer"},
		{ui.RoleToggleButton, "Fan beep Off"}, {ui.RoleToggleButton, "Fan beep On"},
	}
	knownFanControls = []labelled{
		{ui.RoleSwitch, "Fan power"}, {ui.RoleRadio, "1"}, {ui.RoleRadio, "Natural"}, {ui.RoleRadio, "Sleep"},
		{ui.RoleSwitch, "Fan rotation"}, {ui.RoleSwitch, "Fan beep"}, {ui.RolePopUpButton, "Fan timer"},
	}
)

// all returns the same expectation for every control.
func all(controls []labelled, enabled bool) []bool {
	want := make([]bool, len(controls))
	for i := range want {
		want[i] = enabled
	}
	return want
}

func TestFanControlsWaitForHandshake(t *testing.T) {
	withFan(t, func(h *fanHouse) {
		h.expectFanShows(nothingShown)
		h.expectEnabled(unknownFanControls, all(unknownFanControls, false)...)
		h.checked(nil)
		h.expectFanShows(nothingShown)
		h.expectEnabled(unknownFanControls, all(unknownFanControls, true)...)
		if _, ok := h.tt.AccessByRole(ui.RoleRadioGroup, "Fan mode"); !ok {
			t.Error("the modes have no group")
		}
	})
}

func TestUnknownFormSendsOnlyWhatIsClicked(t *testing.T) {
	tests := []struct {
		name  string
		click func(h *fanHouse)
		write string
		// shown is what the panel shows after the click, and unconfirmed what it
		// shows once the fan was asked for its state in vain.
		shown       string
		unconfirmed string
	}{
		{"power on", func(h *fanHouse) { h.click("Fan power On") }, "power on",
			"power on…, mode -, rotation -, timer -, beep -", "power on?, mode -, rotation -, timer -, beep -"},
		{"power off", func(h *fanHouse) { h.click("Fan power Off") }, "power off",
			"power off…, mode -, rotation -, timer -, beep -", "power off?, mode -, rotation -, timer -, beep -"},
		{"mode", func(h *fanHouse) { h.click("Natural") }, "mode Natural",
			"power on, mode Natural…, rotation -, timer -, beep -", "power on, mode Natural?, rotation -, timer -, beep -"},
		{"rotation", func(h *fanHouse) { h.click("Fan rotation On") }, "rotation on",
			"power -, mode -, rotation on…, timer -, beep -", "power -, mode -, rotation on?, timer -, beep -"},
		{"timer", func(h *fanHouse) { h.choose("12 h") }, "timer 12",
			"power -, mode -, rotation -, timer 12 h…, beep -", "power -, mode -, rotation -, timer 12 h?, beep -"},
		{"timer off", func(h *fanHouse) {
			// "Off" is also the text of buttons, so use the keyboard.
			h.click("Fan timer")
			h.tt.Key(0, ui.KeyHome)
			h.tt.Key(0, ui.KeyEnter)
			h.settle()
		}, "timer 0",
			"power -, mode -, rotation -, timer Off…, beep -", "power -, mode -, rotation -, timer Off?, beep -"},
		{"beep", func(h *fanHouse) { h.click("Fan beep Off") }, "beep off",
			"power -, mode -, rotation -, timer -, beep off…", "power -, mode -, rotation -, timer -, beep off?"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withSilentFan(t, func(h *fanHouse) {
				tc.click(h)
				h.expectFan(0, 0, tc.write)
				h.expectFanShows(tc.shown)
				h.replies(tc.write)
				h.pass(confirmWait)
				h.expectFan(0, 1)
				h.readFails(errStateUnknown)
				h.expectFanShows(tc.unconfirmed)
			})
		})
	}
}

func TestKnownFormSends(t *testing.T) {
	tests := []struct {
		name  string
		click func(h *fanHouse)
		write string
	}{
		{"power", func(h *fanHouse) { h.click("Fan power") }, "power off"},
		{"mode", func(h *fanHouse) { h.click("Sleep") }, "mode Sleep"},
		{"mode shown", func(h *fanHouse) { h.click("2") }, "mode 2"},
		{"rotation", func(h *fanHouse) { h.click("Fan rotation") }, "rotation on"},
		{"timer", func(h *fanHouse) { h.choose("1 h") }, "timer 1"},
		{"beep", func(h *fanHouse) { h.click("Fan beep") }, "beep off"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withKnownFan(t, fanOn, func(h *fanHouse) {
				tc.click(h)
				h.expectFan(0, 0, tc.write)
			})
		})
	}
}

func TestFanModeKeyboard(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		if err := h.tt.Focus("2"); err != nil {
			t.Fatal(err)
		}
		h.tt.Key(0, ui.KeyRight)
		h.settle()
		h.expectFan(0, 0, "mode 3")
		h.tt.Key(0, ui.KeyEnter)
		h.settle()
		h.expectFan(0, 0, "mode 3", "mode 3")
	})
}

func TestFanOff(t *testing.T) {
	withKnownFan(t, fanOff, func(h *fanHouse) {
		h.expectFanShows(offShown)
		h.expectEnabled(knownFanControls, true, true, true, true, true, true, false)
		h.click("2")
		h.expectFan(0, 0, "mode 2")
		h.expectFanShows("power on, mode 2…, rotation off, timer Off, beep on")
		h.replies("mode 2")
		h.push(fanOn)
		h.expectEnabled(knownFanControls, all(knownFanControls, true)...)
	})
}

// The list of options stays open as the timer is disabled.
func TestTimerChosenAfterFanWentOff(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.click("Fan timer")
		h.push(fanOff)
		h.click("3 h")
		h.expectFan(0, 0)
		h.expectFanShows(offShown)
	})
}

func TestSleep(t *testing.T) {
	withKnownFan(t, philips.State{On: true, Mode: philips.Sleep}, func(h *fanHouse) {
		h.expectFanShows("power on, mode Sleep, rotation off, timer Off, beep off")
		h.expectEnabled(knownFanControls, all(knownFanControls, true)...)
		h.click("Fan beep")
		h.expectFan(0, 0, "beep on")
	})
}

func TestUnnamedMode(t *testing.T) {
	withKnownFan(t, philips.State{On: true, Mode: 99, Beep: true}, func(h *fanHouse) {
		h.expectFanShows("power on, mode -, rotation off, timer Off, beep on")
	})
}

func TestFailedChoiceReturns(t *testing.T) {
	tests := []struct {
		name  string
		click func(h *fanHouse)
		write string
		want  string
	}{
		{"power", func(h *fanHouse) { h.click("Fan power") }, "power off", "power on!, mode 2, rotation off, timer Off, beep on"},
		{"mode", func(h *fanHouse) { h.click("3") }, "mode 3", "power on, mode 2!, rotation off, timer Off, beep on"},
		{"timer", func(h *fanHouse) { h.choose("4 h") }, "timer 4", "power on, mode 2, rotation off, timer Off!, beep on"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withKnownFan(t, fanOn, func(h *fanHouse) {
				tc.click(h)
				h.writeFails(tc.write, errNoReply)
				h.expectFanShows(tc.want)
				tc.click(h)
				h.expectFan(0, 0, tc.write)
			})
		})
	}
}

func TestFanClientCannotBeOpened(t *testing.T) {
	const problem = "UDP port 25683 is already in use"
	withThisFan(t, &fakeFan{openErr: errors.New(problem)}, func(h *fanHouse) {
		h.expectForm(problem, true, false)
		h.expectEnabled(unknownFanControls, all(unknownFanControls, false)...)
		h.connect(left)
		h.connect(right)
		h.expectEnabled(linkedControls, all(linkedControls, true)...)
		h.pass(time.Hour)
		h.expectForm(problem, true, false)
		if len(h.fan.opened) != 1 {
			t.Errorf("opened %d times without being asked", len(h.fan.opened))
		}

		h.click("Retry Fan")
		h.expectForm(problem, true, false)
		h.fan.openErr = nil
		h.click("Retry Fan")
		h.expectForm("Connecting…", false, false)
		h.checked(nil)
		h.reads(fanOn)
		h.expectFanShows(onShown)
	})
}

func TestNothingMovesWhenStateArrives(t *testing.T) {
	withSilentFan(t, func(h *fanHouse) {
		h.tt.Resize(MinWidth, Height)
		rows := []string{"Fan power", "Fan mode", "Fan rotation", "Fan timer", "Fan beep"}
		middles := func() []float32 {
			var ys []float32
			for _, name := range rows {
				box, ok := h.tt.Find(name)
				if !ok {
					t.Fatalf("no %q", name)
				}
				ys = append(ys, box.Y+box.H/2)
			}
			return ys
		}
		before := middles()
		h.push(fanOn)
		for i, y := range middles() {
			if y != before[i] {
				t.Errorf("%s moved from %v to %v", rows[i], before[i], y)
			}
		}
	})
}
