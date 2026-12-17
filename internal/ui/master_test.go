package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/philips"
)

func (h *fanHouse) expectMaster(want string) {
	h.Helper()
	if got := h.switchShows("All devices"); got != want {
		h.Errorf("All devices shows %q, want %q", got, want)
	}
}

func (h *fanHouse) expectMasterDisabled(want bool) {
	h.Helper()
	if got := h.access(ui.RoleToggleButton, "All devices On").Disabled; got != want {
		h.Errorf("All devices is disabled: %v, want %v", got, want)
	}
}

func TestMasterPower(t *testing.T) {
	withKnownFan(t, fanOn, func(h *fanHouse) {
		h.expectMaster("-")
		h.connect(left)
		h.expectMaster("-")
		h.connect(right)
		h.expectMaster("on")

		h.click("All devices Off")
		h.expectMaster("off")
		h.expectBoth("set on=false")
		h.expectFan(0, 0, "power off")
		h.obey(left)
		h.obey(right)
		h.replies("power off")
		h.push(fanOff)
		h.expectMaster("off")

		h.click("Power On")
		h.expectMaster("-")
		h.obey(left)
		h.obey(right)
		h.click("All devices On")
		h.expectMaster("on")
		h.expectBoth("set on=true")
		h.expectFan(0, 0, "power on")
	})
}

func TestMasterPowerOfWhatAnswers(t *testing.T) {
	withFan(t, func(h *fanHouse) {
		h.expectMasterDisabled(true)
		h.checked(errFanUnreachable)
		h.fail(right, errSilent)
		h.expectMasterDisabled(true)
		h.connect(left)
		h.expectMasterDisabled(false)
		h.expectMaster("on")
		h.click("All devices Off")
		h.expect(left, "set on=false")
		h.expect(right, "")
		h.expectFan(0, 0)
	})
}

func TestMasterPowerOfTheFanAlone(t *testing.T) {
	withSilentFan(t, func(h *fanHouse) {
		h.fail(left, errSilent)
		h.fail(right, errSilent)
		h.expectMaster("-")
		h.expectMasterDisabled(false)
		h.click("All devices On")
		h.expectBoth("")
		h.expectFan(0, 0, "power on")
		h.writeFails("power on", philips.ErrNoReply)
		h.expectMaster("-")
	})
}

func TestMasterPowerWithoutConfiguration(t *testing.T) {
	m := NewModel(noClients, noFan)
	tt := newTester(t, m, func() {})
	a, ok := tt.AccessByRole(ui.RoleToggleButton, "All devices On")
	if !ok || !a.Disabled {
		t.Errorf("while loading: found %v, %+v", ok, a)
	}
}
