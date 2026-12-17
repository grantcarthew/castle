package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/grantcarthew/castle/internal/elgato"
)

const (
	silentProblem = "No response"
	statusProblem = "The light reported an error (HTTP 500)"
	refusedChange = "The light did not take the change"
)

func TestOneRequestAtATime(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(func() { all.set(brightness, 50) })
		h.expectBoth("set brightness=50")
		h.do(func() { all.set(brightness, 60) })
		h.do(func() { all.set(brightness, 70) })
		h.do(func() { all.set(warmth, 300) })
		h.expectBoth("set brightness=50")

		// The lights do not wait for each other.
		h.obey(left)
		h.expect(left, "set brightness=70 mireds=300")
		h.expect(right, "set brightness=50")
		h.expectShown(all, brightness, 70)
		h.expectShown(all, warmth, 300)

		h.obey(left)
		h.expect(left, "")
		h.obey(right)
		h.obey(right)
		h.expectBoth("")
		h.expectShown(all, brightness, 70)
		h.expectProblem(all, brightness, "")
	})
}

func TestRequestOrder(t *testing.T) {
	inConnectedHouse(t, false, func(h *house) {
		g := h.m.lights.only(0)
		h.do(func() { g.set(power, 0) })
		h.do(func() {
			h.light(left).read()
			h.light(left).read()
			g.set(identify, 0)
			g.set(identify, 0)
			g.set(brightness, 20)
		})
		for _, want := range []string{"set on=false", "set brightness=20", "identify", "read", ""} {
			h.expect(left, want)
			if want != "" {
				h.obey(left)
			}
		}
	})
}

func TestReplyUpdatesOnlyIdleSettings(t *testing.T) {
	inConnectedHouse(t, false, func(h *house) {
		g := h.m.lights.only(0)
		h.do(func() { g.set(brightness, 50) })
		h.do(func() { g.set(warmth, 300) })
		// Another app changed the power and the warmth meanwhile.
		h.reply(left, elgato.State{On: false, Brightness: 50, Mireds: 180})
		h.expectShown(g, power, 0)
		h.expectShown(g, warmth, 300)
		h.expectProblem(g, warmth, "")

		h.fail(left, errStatus)
		h.expectShown(g, warmth, 180)
		h.expectProblem(g, warmth, statusProblem)
		h.expectLink(left, linkConnected)
	})
}

func TestEarlierReplyDoesNotDecideLaterChoice(t *testing.T) {
	tests := []struct {
		name string
		end  func(h *house)
	}{
		{"confirms its own value", func(h *house) { h.obey(left) }},
		{"reports another value", func(h *house) { h.reply(left, leftState) }},
		{"HTTP error", func(h *house) { h.fail(left, errStatus) }},
		{"unreadable", func(h *house) { h.fail(left, errUnreadable) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inConnectedHouse(t, false, func(h *house) {
				g := h.m.lights.only(0)
				h.do(func() { g.set(brightness, 50) })
				h.do(func() { g.set(brightness, 60) })
				tc.end(h)
				h.expectShown(g, brightness, 60)
				h.expectProblem(g, brightness, "")
				h.expect(left, "set brightness=60")
			})
		})
	}
}

func TestFailedWrite(t *testing.T) {
	tests := []struct {
		name     string
		end      func(h *house)
		problem  string
		wantLink link
	}{
		{"state unchanged", func(h *house) { h.reply(left, leftState) }, refusedChange, linkConnected},
		{"HTTP error", func(h *house) { h.fail(left, errStatus) }, statusProblem, linkConnected},
		{"unreadable", func(h *house) { h.fail(left, errUnreadable) }, "The light's reply could not be read", linkConnected},
		{"no response", func(h *house) { h.fail(left, errSilent) }, silentProblem, linkUnreachable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inConnectedHouse(t, false, func(h *house) {
				g := h.m.lights.only(0)
				h.do(func() { g.set(brightness, 50) })
				tc.end(h)
				h.expectShown(g, brightness, leftState.Brightness)
				h.expectProblem(g, brightness, tc.problem)
				h.expectProblem(g, power, "")
				h.expectLink(left, tc.wantLink)
				h.expect(left, "")

				h.do(func() { g.retry(brightness) })
				h.expect(left, "set brightness=50")
				h.expectShown(g, brightness, 50)
				h.expectProblem(g, brightness, tc.problem)
				h.do(func() { g.retry(brightness) })
				h.obey(left)
				h.expect(left, "")
				h.expectShown(g, brightness, 50)
				h.expectProblem(g, brightness, "")
				h.expectLink(left, linkConnected)
			})
		})
	}
}

func TestSettingsOfOneWriteFailApart(t *testing.T) {
	inConnectedHouse(t, false, func(h *house) {
		g := h.m.lights.only(0)
		h.do(func() { g.set(power, 1) })
		h.do(func() { g.set(brightness, 50) })
		h.do(func() { g.set(warmth, 300) })
		h.obey(left)
		h.expect(left, "set brightness=50 mireds=300")
		h.reply(left, elgato.State{On: true, Brightness: 50, Mireds: 250})
		h.expectProblem(g, brightness, "")
		h.expectProblem(g, warmth, refusedChange)
		h.expectShown(g, warmth, 250)
	})
}

func TestNoResponseFailsWhatWaits(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(func() { all.set(brightness, 50) })
		h.do(func() { all.set(brightness, 60) })
		h.do(func() { all.set(warmth, 300) })
		h.do(func() { all.set(identify, 0) })
		h.fail(right, errSilent)
		h.expect(right, "")
		h.expectLink(right, linkUnreachable)
		for _, c := range []lightControl{brightness, warmth, identify} {
			h.expectProblem(all, c, "Right: "+silentProblem)
		}
		h.obey(left)
		h.obey(left)
		h.obey(left)
		h.expectLink(left, linkConnected)
		h.expectShown(all, brightness, 60)

		h.do(func() { all.retry(brightness) })
		h.expect(right, "set brightness=60")
		h.expect(left, "")
	})
}

func TestIdentify(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(func() { all.set(identify, 0) })
		h.expectBoth("identify")
		h.obey(left)
		h.fail(right, errStatus)
		h.expectProblem(all, identify, "Right: "+statusProblem)
		h.expectLink(right, linkConnected)
		h.do(func() { all.retry(identify) })
		h.expect(left, "")
		h.expect(right, "identify")
		h.fail(right, errSilent)
		h.expectLink(right, linkUnreachable)
		h.do(func() { all.retry(identify) })
		h.obey(right)
		h.expectProblem(all, identify, "")
		// An answer to Identify says nothing of the light's state.
		h.expectLink(right, linkUnreachable)
	})
}

func TestFirstRead(t *testing.T) {
	for _, err := range []error{errStatus, errUnreadable, errSilent} {
		t.Run(err.Error(), func(t *testing.T) {
			inHouse(t, true, func(h *house) {
				h.expectLink(left, linkConnecting)
				h.fail(left, err)
				h.expectLink(left, linkUnreachable)
				h.do(h.m.lights.all().reconnect)
				h.expect(left, "read")
				h.expect(right, "read")
				h.connect(left)
				h.expectLink(left, linkConnected)
			})
		})
	}
}

func TestWriteWaitsForFirstRead(t *testing.T) {
	tests := []struct {
		name        string
		end         func(h *house)
		wantNext    string
		wantProblem string
	}{
		{"which answers", func(h *house) { h.obey(right) }, "set brightness=50", ""},
		{"which fails", func(h *house) { h.fail(right, errSilent) }, "", "Right: " + silentProblem},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inHouse(t, true, func(h *house) {
				all := h.m.lights.all()
				h.connect(left)
				h.do(func() { all.set(brightness, 50) })
				h.expect(left, "set brightness=50")
				h.expect(right, "read")
				h.obey(left)
				tc.end(h)
				h.expect(right, tc.wantNext)
				h.expectShown(all, brightness, 50)
				h.expectProblem(all, brightness, tc.wantProblem)
			})
		})
	}
}

func TestLinkedChangeThatOneLightFails(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		shown int
		mixed bool
		text  string
	}{
		// The failed light is connected and the first, so it is what shows.
		{"HTTP error", errStatus, leftState.Brightness, true, "Left: " + statusProblem},
		{"no response", errSilent, 70, false, "Left: " + silentProblem},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inConnectedHouse(t, true, func(h *house) {
				all := h.m.lights.all()
				h.do(func() { all.set(brightness, 70) })
				h.fail(left, tc.err)
				h.expectShown(all, brightness, 70)
				if all.mixed(brightness) || !all.pending(brightness) {
					t.Error("settled while the other light has not answered")
				}
				h.obey(right)
				h.expectShown(all, brightness, tc.shown)
				if all.mixed(brightness) != tc.mixed {
					t.Errorf("mixed is %v, want %v", !tc.mixed, tc.mixed)
				}
				h.expectProblem(all, brightness, tc.text)

				h.do(func() { all.retry(brightness) })
				h.expect(left, "set brightness=70")
				h.expect(right, "")
				h.obey(left)
				h.expectShown(all, brightness, 70)
				h.expectProblem(all, brightness, "")
			})
		})
	}
}

func TestNewChoiceClearsProblem(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(func() { all.set(brightness, 70) })
		h.fail(left, errSilent)
		h.obey(right)
		h.do(func() { all.set(brightness, 80) })
		h.expectProblem(all, brightness, "")
		h.expect(left, "")
		h.expect(right, "set brightness=80")
	})
}

func TestReadDoesNotMoveChosenValue(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(h.m.lights.readAll)
		h.do(func() { all.set(brightness, 70) })
		h.reply(left, elgato.State{On: true, Brightness: 33, Mireds: 160})
		h.expectShown(all, brightness, 70)
		h.expectShown(all, warmth, 160)
		h.expect(left, "set brightness=70")
	})
}

func TestUnreachableLightDoesNotMoveLinkedControl(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.do(h.m.lights.readAll)
		h.fail(left, errSilent)
		h.obey(right)
		h.expectShown(all, brightness, rightState.Brightness)
		h.expectShown(h.m.lights.only(0), brightness, leftState.Brightness)

		// Its answer to Identify does not bring its values back.
		h.do(func() { all.set(identify, 0) })
		h.expect(left, "")
		h.obey(right)
		h.expectShown(all, brightness, rightState.Brightness)
		h.do(all.reconnect)
		h.expect(right, "")
		h.obey(left)
		h.expectShown(all, brightness, leftState.Brightness)
		h.expectBoth("")
	})
}

func TestLinkedPower(t *testing.T) {
	inHouse(t, true, func(h *house) {
		all := h.m.lights.all()
		h.states[left] = elgato.State{On: false, Brightness: 14, Mireds: 250}
		h.connect(left)
		h.expectShown(all, power, 0)
		h.connect(right)
		h.expectShown(all, power, 1)
		if all.mixed(power) {
			t.Error("power is marked mixed")
		}
		h.expectBoth("")
		h.do(func() { all.set(brightness, 25) })
		h.expectBoth("set brightness=25")
	})
}

func TestRefresh(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		h.pass(time.Hour)
		h.expectBoth("")

		h.do(func() { h.m.SetFocused(true) })
		h.expectBoth("read")
		h.obey(left)
		h.obey(right)
		h.pass(refreshInterval - time.Second)
		h.expectBoth("")
		h.pass(time.Second)
		h.expectBoth("read")

		// A slow light is not asked again until it answers.
		h.obey(left)
		h.pass(refreshInterval)
		h.expectBoth("read")
		h.obey(left)
		h.fail(right, errSilent)
		h.expectBoth("")
		h.expectLink(right, linkUnreachable)

		h.pass(refreshInterval)
		h.obey(left)
		h.obey(right)
		h.expectLink(right, linkConnected)

		h.do(func() { h.m.SetFocused(false) })
		h.pass(time.Hour)
		h.expectBoth("")
	})
}

func TestRefreshAfterBlur(t *testing.T) {
	inConnectedHouse(t, true, func(h *house) {
		h.do(func() { h.m.SetFocused(true) })
		h.obey(left)
		h.obey(right)
		// The timer runs out as the window loses the focus.
		time.Sleep(refreshInterval)
		synctest.Wait()
		h.do(func() { h.m.SetFocused(false) })
		h.expectBoth("")
	})
}

func TestFocusBeforeConfiguration(t *testing.T) {
	openHouse(t, true, true, noFan, func(h *house) {
		h.connect(left)
		h.connect(right)
		h.pass(refreshInterval - time.Second)
		h.expectBoth("")
		h.pass(time.Second)
		h.expectBoth("read")
	})
}
