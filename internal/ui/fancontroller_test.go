package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/philips"
)

const (
	nothingShown = "power -, mode -, rotation -, timer -, beep -"
	onShown      = "power on, mode 2, rotation off, timer Off, beep on"
	offShown     = "power off, mode 2, rotation off, timer Off, beep on"

	fanIgnoredIt = "The fan did not take the change"
)

// with returns st after a change.
func with(st philips.State, change func(*philips.State)) philips.State {
	change(&st)
	return st
}

func TestFanStartUp(t *testing.T) {
	withFan(t, func(h *fanHouse) {
		h.expectForm("Connecting…")
		h.expectRefreshing(false)
		h.expectFan(1, 0)
		h.checked(nil)
		h.expectForm("Connected, reading state…")
		h.expectRefreshing(false)
		h.expectFan(0, 1)
		h.reads(fanOn)
		h.expectForm("Connected")
		h.expectFanShows(onShown)
		h.pass(time.Hour)
		h.expectFan(0, 0)
		if len(h.fan.opened) != 1 || h.fan.opened[0] != "192.0.2.3 from 25683" {
			t.Errorf("opened %q", h.fan.opened)
		}
	})
}

func TestFanSilence(t *testing.T) {
	withSilentFan(t, func(h *fanHouse) {
		h.expectForm("State unavailable")
		h.expectFanShows(nothingShown)
		h.do(h.fc.read)
		h.expectForm("Connected, reading state…")
		h.expectFan(0, 1)
		h.reads(fanOn)
		h.expectForm("Connected")

		// A read that gets no reply leaves what was known.
		h.do(h.fc.read)
		h.expectForm("Connected, reading state…")
		h.expectFanShows(onShown)
		h.readFails(errStateUnknown)
		h.expectForm("Showing last known state")
		h.expectFanShows(onShown)

		h.fan.pushed(philips.Reading{}, philips.ErrUnreadable)
		h.settle()
		h.expectForm("Showing last known state")
		h.push(fanOff)
		h.expectForm("Connected")
		h.expectFanShows(offShown)
		h.expectFan(0, 0)
	})
}

func beeping(st philips.State, on bool) philips.State {
	return with(st, func(st *philips.State) { st.Beep = on })
}

func TestFanRefresh(t *testing.T) {
	for _, beep := range []bool{true, false} {
		flip, back := "beep off", "beep on"
		if !beep {
			flip, back = back, flip
		}
		t.Run(back, func(t *testing.T) {
			withKnownFan(t, beeping(fanOn, beep), func(h *fanHouse) {
				h.click("Refresh Fan")
				h.expectForm("Connected, reading state…")
				h.expectRefreshing(true)
				h.click("Refresh Fan")
				h.expectFan(0, 0, flip)
				h.replies(flip)
				h.expectFan(0, 0)
				// Someone turned the fan off at its button.
				h.push(beeping(fanOff, !beep))
				h.expectFan(0, 0, back)
				h.expectForm("Connected")
				h.expectRefreshing(false)
				h.replies(back)
				h.push(beeping(fanOff, beep))
				h.expectFanShows("power off, mode 2, rotation off, timer Off, " + back)
				h.pass(time.Hour)
				h.expectFan(0, 0)
			})
		})
	}
}

func TestRefreshDuringFirstRead(t *testing.T) {
	withAnsweringFan(t, func(h *fanHouse) {
		h.click("Refresh Fan")
		h.expectFan(0, 1, "beep off")
		h.replies("beep off")
		h.push(beeping(fanOn, false))
		h.expectFan(0, 1, "beep on")
		h.replies("beep on")
		h.push(fanOn)
		h.expectForm("Connected")
		h.expectFanShows(onShown)
	})
}

// The fan sends nothing if the beep already was as the first change has it.
func TestRefreshWithoutFirstPush(t *testing.T) {
	withSilentFan(t, func(h *fanHouse) {
		h.click("Refresh Fan")
		h.replies("beep off")
		h.pass(nudgeWait - 10*time.Millisecond)
		h.expectFan(0, 0)
		h.pass(10 * time.Millisecond)
		h.expectFan(0, 0, "beep on")
		h.replies("beep on")
		// The slow read is what is left.
		h.pass(confirmWait)
		h.expectFan(0, 1)
		h.reads(fanOn)
		h.expectFanShows(onShown)
	})
}

func TestRefreshThatFailsPutsBeepBack(t *testing.T) {
	t.Run("no reply", func(t *testing.T) {
		withKnownFan(t, fanOn, func(h *fanHouse) {
			h.click("Refresh Fan")
			h.writeFails("beep off", errNoReply)
			h.expectFan(0, 0, "beep on")
			h.writeFails("beep on", errNoReply)
			h.click("Retry Fan beep")
			h.expectFan(0, 0, "beep on")
		})
	})
	t.Run("unreachable", func(t *testing.T) {
		withKnownFan(t, fanOn, func(h *fanHouse) {
			h.click("Refresh Fan")
			h.writeFails("beep off", errFanUnreachable)
			h.expectFan(0, 0)
			h.expectForm("Unreachable")
			h.expectText("The beep was not put back")
			h.click("Refresh Fan")
			h.checked(nil)
			h.click("Retry Fan beep")
			h.expectFan(0, 1, "beep on")
		})
	})
	t.Run("lost after reply", func(t *testing.T) {
		withKnownFan(t, fanOn, func(h *fanHouse) {
			h.click("Refresh Fan")
			h.replies("beep off")
			h.do(h.fc.check)
			h.checked(errFanUnreachable)
			h.expectText("The beep was not put back")
			h.pass(nudgeWait)
			h.expectFan(0, 0)
		})
	})
}

func TestChoiceDuringRefresh(t *testing.T) {
	for _, tc := range []struct{ click, write string }{
		{"Fan beep Off", "beep off"}, {"Sleep", "mode Sleep"},
	} {
		t.Run(tc.click, func(t *testing.T) {
			withKnownFan(t, fanOn, func(h *fanHouse) {
				h.click("Refresh Fan")
				h.replies("beep off")
				h.click(tc.click)
				h.replies(tc.write)
				h.pass(nudgeWait)
				h.expectFan(0, 0)
			})
		})
	}
}

func TestSilenceOfEarlierReadIsIgnored(t *testing.T) {
	withAnsweringFan(t, func(h *fanHouse) {
		h.do(h.fc.read)
		h.readFails(errStateUnknown)
		h.expectForm("Connected, reading state…")
		h.readFails(errStateUnknown)
		h.expectForm("State unavailable")
	})
}

func TestPushConfirmsWrite(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanMode, 3) })
		h.expectFanShows("power on, mode 3…, rotation off, timer Off, beep on")
		h.replies("mode 3")
		// The first push can still show the old mode.
		h.push(fanOn)
		h.expectFanShows("power on, mode 3…, rotation off, timer Off, beep on")
		h.push(with(fanOn, func(st *philips.State) { st.Mode = philips.Speed3 }))
		h.expectFanShows("power on, mode 3, rotation off, timer Off, beep on")
		h.pass(time.Minute)
		h.expectFan(0, 0)
	})
}

func TestPushHandledBeforeReply(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanRotation, 1) })
		replied := time.Now()
		h.push(with(fanOn, func(st *philips.State) { st.Rotating = true }))
		h.expectFanShows("power on, mode 2, rotation on…, timer Off, beep on")
		h.ends("rotation on", philips.Outcome{Replied: replied})
		h.expectFanShows("power on, mode 2, rotation on, timer Off, beep on")
	})
}

func TestOneReadAfterBurst(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanRotation, 1) })
		h.do(func() { h.fc.set(fanBeep, 0) })
		h.replies("rotation on")
		h.pass(time.Minute)
		// A write still waits.
		h.expectFan(0, 0, "beep off")
		h.replies("beep off")
		h.pass(confirmWait - time.Second)
		h.do(func() { h.fc.set(fanTimer, 2) })
		h.pass(time.Minute)
		h.expectFan(0, 0, "timer 2")
		h.replies("timer 2")
		h.pass(confirmWait - time.Second)
		h.expectFan(0, 0)
		h.pass(time.Second)
		h.expectFan(0, 1)

		// Only the beep did not take.
		h.reads(philips.State{On: true, Mode: philips.Speed2, Rotating: true, Beep: true, TimerHours: 2, TimerLeft: 2 * time.Hour})
		h.expectFanShows("power on, mode 2, rotation on, timer 2 h, beep on!")
		h.expectText(fanIgnoredIt)
		h.pass(time.Minute)
		h.expectFan(0, 0)

		h.click("Retry Fan beep")
		h.expectFanShows("power on, mode 2, rotation on, timer 2 h, beep off…")
		h.expectNoText(fanIgnoredIt)
		h.expectFan(0, 0, "beep off")
	})
}

func TestRunningReadServesAsConfirmation(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanBeep, 0) })
		h.replies("beep off")
		h.do(h.fc.read)
		h.pass(confirmWait)
		h.expectFan(0, 1)
	})
}

func TestReadFromBeforeWriteCannotFailIt(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(h.fc.read)
		h.pass(moment)
		h.do(func() { h.fc.set(fanPower, 0) })
		h.replies("power off")
		h.reads(fanOn)
		h.expectFanShows("power off…, mode 2, rotation off, timer Off, beep on")
		h.pass(confirmWait)
		h.reads(fanOff)
		h.expectFanShows(offShown)
	})
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(h.fc.read)
		h.pass(moment)
		h.do(func() { h.fc.set(fanPower, 0) })
		h.replies("power off")
		// It can confirm it.
		h.reads(fanOff)
		h.expectFanShows(offShown)
		h.pass(time.Minute)
		h.expectFan(0, 0)
	})
}

func TestUnconfirmed(t *testing.T) {
	const unconfirmed = "power -, mode -, rotation on?, timer -, beep -"
	tests := []struct {
		name string
		end  func(h *fanHouse)
		want string
	}{
		{"agreeing push", func(h *fanHouse) {
			h.push(with(fanOn, func(st *philips.State) { st.Rotating = true }))
		}, "power on, mode 2, rotation on, timer Off, beep on"},
		{"disagreeing push", func(h *fanHouse) { h.push(fanOn) }, "power on, mode 2, rotation on?, timer Off, beep on"},
		{"disagreeing read", func(h *fanHouse) {
			h.do(h.fc.read)
			h.reads(fanOn)
		}, "power on, mode 2, rotation off!, timer Off, beep on"},
		{"silent read", func(h *fanHouse) {
			h.do(h.fc.read)
			h.readFails(errStateUnknown)
		}, unconfirmed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withSilentFan(t, func(h *fanHouse) {
				h.do(func() { h.fc.set(fanRotation, 1) })
				h.replies("rotation on")
				h.expectFanShows("power -, mode -, rotation on…, timer -, beep -")
				h.pass(confirmWait)
				h.readFails(errStateUnknown)
				h.expectFanShows(unconfirmed)
				h.expectText("sent, unconfirmed")
				h.expectForm("State unavailable")
				tc.end(h)
				h.expectFanShows(tc.want)
			})
		})
	}
}

// The first read's silence does not settle what was written during it.
func TestSilenceOfReadFromBeforeWrite(t *testing.T) {
	withAnsweringFan(t, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanRotation, 1) })
		h.replies("rotation on")
		h.readFails(errStateUnknown)
		h.expectFanShows("power -, mode -, rotation on…, timer -, beep -")
		h.pass(confirmWait)
		h.readFails(errStateUnknown)
		h.expectFanShows("power -, mode -, rotation on?, timer -, beep -")
	})
}

func TestFanWriteError(t *testing.T) {
	tests := []struct {
		err     error
		problem string
	}{
		{errNoReply, "No response"},
		{philips.ErrRefused, "The fan refused the change"},
		{philips.ErrUnreadable, "The fan's reply could not be read"},
		{errors.New("other"), "The change could not be sent"},
	}
	for _, tc := range tests {
		t.Run(tc.problem, func(t *testing.T) {
			withKnownFan(t, fanOn, func(h *fanHouse) {
				h.do(func() { h.fc.set(fanRotation, 1) })
				h.writeFails("rotation on", tc.err)
				h.expectFanShows("power on, mode 2, rotation off!, timer Off, beep on")
				h.expectText(tc.problem)
				h.expectForm("Connected")
				h.pass(time.Minute)
				h.expectFan(0, 0)

				h.push(fanOn)
				h.expectText(tc.problem)
				// The fan took it after all.
				h.push(with(fanOn, func(st *philips.State) { st.Rotating = true }))
				h.expectFanShows("power on, mode 2, rotation on, timer Off, beep on")
			})
		})
	}
}

func TestWriteErrorInUnknownState(t *testing.T) {
	withSilentFan(t, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanPower, 1) })
		h.writeFails("power on", errNoReply)
		h.expectFanShows("power -!, mode -, rotation -, timer -, beep -")
	})
}

func TestReplacedWrite(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanMode, 1) })
		h.do(func() { h.fc.set(fanMode, 3) })
		h.writeFails("mode 1", philips.ErrReplaced)
		h.expectFanShows("power on, mode 3…, rotation off, timer Off, beep on")
		h.replies("mode 3")
		h.pass(confirmWait)
		h.reads(fanOn)
		h.expectFanShows("power on, mode 2!, rotation off, timer Off, beep on")
	})
}

func TestModeTakesOverPowerAndBeep(t *testing.T) {
	sleeping := philips.State{On: true, Mode: philips.Sleep}
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanPower, 0) })
		h.do(func() { h.fc.set(fanBeep, 1) })
		h.do(func() { h.fc.set(fanMode, int(philips.Sleep)) })
		h.expectFanShows("power on, mode Sleep…, rotation off, timer Off, beep on")
		h.replies("power off")
		h.writeFails("beep on", errNoReply)
		h.replies("mode Sleep")
		h.pass(confirmWait)
		h.reads(sleeping)
		h.expectFanShows("power on, mode Sleep, rotation off, timer Off, beep off")
	})
	withSilentFan(t, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanBeep, 1) })
		h.writeFails("beep on", errNoReply)
		h.do(func() { h.fc.set(fanMode, int(philips.Sleep)) })
		h.expectFanShows("power on, mode Sleep…, rotation -, timer -, beep -")
		h.writeFails("mode Sleep", errNoReply)
		h.expectFanShows("power -, mode -!, rotation -, timer -, beep -")
	})
}

func TestChoiceAfterMode(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanMode, int(philips.Sleep)) })
		h.do(func() { h.fc.set(fanPower, 0) })
		h.do(func() { h.fc.set(fanBeep, 1) })
		h.expectFanShows("power off…, mode Sleep…, rotation off, timer Off, beep on…")
		h.replies("mode Sleep")
		h.replies("power off")
		h.replies("beep on")
		h.pass(confirmWait)
		h.reads(philips.State{Mode: philips.Sleep})
		h.expectFanShows("power off, mode Sleep, rotation off, timer Off, beep off!")
	})
}

func TestModeShownWhileOff(t *testing.T) {
	withKnownFan(t, fanOff, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanMode, 2) })
		h.expectFanShows("power on, mode 2…, rotation off, timer Off, beep on")
		h.replies("mode 2")
		// The state from before the write has the same mode.
		h.push(fanOff)
		h.expectFanShows("power on, mode 2…, rotation off, timer Off, beep on")
		h.push(fanOn)
		h.expectFanShows(onShown)
	})
	withKnownFan(t, fanOff, func(h *fanHouse) {
		h.do(func() { h.fc.set(fanMode, 2) })
		h.replies("mode 2")
		h.pass(confirmWait)
		h.reads(fanOff)
		h.expectFanShows("power off, mode 2!, rotation off, timer Off, beep on")
	})
}

func TestFanLostAndBack(t *testing.T) {
	lose := map[string]func(h *fanHouse){
		"read": func(h *fanHouse) {
			h.do(h.fc.read)
			h.readFails(errFanUnreachable)
		},
		"handshake": func(h *fanHouse) {
			h.do(h.fc.check)
			h.checked(errFanUnreachable)
		},
		"write": func(h *fanHouse) {
			h.do(func() { h.fc.set(fanBeep, 0) })
			h.writeFails("beep off", errFanUnreachable)
			h.expectText("No response")
			h.do(func() { h.fc.retry(fanBeep) })
			h.expectFan(0, 0)
		},
	}
	back := map[string]func(h *fanHouse){
		"recheck": func(h *fanHouse) {
			h.pass(recheckInterval)
			h.expectForm("Unreachable")
			h.checked(nil)
		},
		"retry": func(h *fanHouse) {
			h.click("Refresh Fan")
			h.expectForm("Connecting…")
			h.expectFan(1, 0)
			h.checked(nil)
		},
	}
	for loser, lose := range lose {
		for finder, back := range back {
			t.Run(loser+" then "+finder, func(t *testing.T) {
				withKnownFan(t, fanOn, func(h *fanHouse) {
					h.do(func() { h.fc.set(fanRotation, 1) })
					h.replies("rotation on")
					lose(h)
					h.expectForm("Unreachable")
					h.expectEnabled(fanControlNames, all(fanControlNames, false)...)
					if _, ok := h.tt.AccessByRole(ui.RoleStatus, "Fan rotation sent, unconfirmed"); !ok {
						t.Error("the write that the fan replied to is not shown as unconfirmed")
					}
					h.expectFan(0, 0)

					back(h)
					h.expectForm("Connected, reading state…")
					h.expectFan(0, 1)
					h.reads(fanOn)
					h.expectForm("Connected")
					if h.fc.problem(fanRotation) != fanIgnoredIt {
						t.Errorf("rotation has the problem %q", h.fc.problem(fanRotation))
					}
					h.pass(time.Hour)
					h.expectFan(0, 0)
				})
			})
		}
	}
}

func TestLostFanAnswersByItself(t *testing.T) {
	t.Run("push", func(t *testing.T) {
		withFan(t, func(h *fanHouse) {
			h.checked(errFanUnreachable)
			h.expectForm("Unreachable")
			h.push(fanOn)
			h.expectForm("Connected, reading state…")
			h.expectFanShows(onShown)
			h.expectFan(0, 1)
			// What comes during the read answers it.
			h.push(fanOff)
			h.expectForm("Connected")
			h.expectFanShows(offShown)
		})
	})
	t.Run("write", func(t *testing.T) {
		withSilentFan(t, func(h *fanHouse) {
			h.do(func() { h.fc.set(fanPower, 1) })
			h.do(func() { h.fc.set(fanBeep, 0) })
			h.writeFails("power on", errFanUnreachable)
			h.expectForm("Unreachable")
			h.replies("beep off")
			h.expectForm("Connected, reading state…")
			h.expectFan(0, 1)
			// That read confirms the write as well.
			h.pass(confirmWait)
			h.expectFan(0, 1)
		})
	})
}

func TestRecheckOnlyWhileFocused(t *testing.T) {
	withFan(t, func(h *fanHouse) {
		h.checked(errFanUnreachable)
		h.pass(recheckInterval - time.Second)
		h.expectFan(0, 0)
		h.pass(time.Second)
		h.expectFan(1, 0)
		h.pass(time.Hour)
		h.expectFan(1, 0)

		h.do(func() { h.m.SetFocused(false) })
		h.checked(errFanUnreachable)
		h.pass(time.Hour)
		h.expectFan(0, 0)
		h.do(func() { h.m.SetFocused(true) })
		h.expectFan(1, 0)
		h.checked(errFanUnreachable)

		// Going away and back does not put the next try off.
		h.pass(recheckInterval / 2)
		h.do(func() { h.m.SetFocused(false) })
		h.do(func() { h.m.SetFocused(true) })
		h.expectFan(0, 0)
		h.pass(recheckInterval / 2)
		h.expectFan(1, 0)
	})
}

func TestFocusDoesNotReadFan(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.do(func() { h.m.SetFocused(false) })
		h.pass(time.Hour)
		h.do(func() { h.m.SetFocused(true) })
		h.pass(time.Hour)
		h.expectFan(0, 0)
	})
}

func TestTimerCountsDown(t *testing.T) {
	timed := with(fanOn, func(st *philips.State) { st.TimerHours, st.TimerLeft = 1, 3*time.Minute })
	withKnownFan(t, timed, func(h *fanHouse) {
		h.expectText("3 min left")
		h.pass(59 * time.Second)
		h.expectText("3 min left")
		h.pass(time.Second)
		h.expectText("2 min left")
		h.pass(30 * time.Second)
		h.push(with(timed, func(st *philips.State) { st.TimerLeft = 2 * time.Minute }))
		h.pass(40 * time.Second)
		h.expectText("2 min left")
		h.pass(20 * time.Second)
		h.expectText("1 min left")
		h.pass(time.Hour)
		h.expectText("0 min left")

		// What was left says nothing of a timer just chosen.
		h.do(func() { h.fc.set(fanTimer, 2) })
		h.expectNoText("min left")
		h.replies("timer 2")
		h.push(with(fanOn, func(st *philips.State) { st.TimerHours, st.TimerLeft = 2, 2*time.Hour }))
		h.expectText("120 min left")
		h.push(fanOn)
		h.expectNoText("min left")
	})
}
