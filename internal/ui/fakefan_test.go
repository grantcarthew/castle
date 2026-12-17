package ui

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/philips"
)

var (
	errFanUnreachable = fmt.Errorf("fake: %w", philips.ErrUnreachable)
	errStateUnknown   = fmt.Errorf("fake: %w", philips.ErrStateUnknown)
	errNoReply        = fmt.Errorf("fake: %w", philips.ErrNoReply)

	fanOn  = philips.State{On: true, Mode: philips.Speed2, Beep: true}
	fanOff = philips.State{On: false, Mode: philips.Speed2, Beep: true}
)

// moment passes between two things that happen one after the other, as the
// controller goes by the order of their times and a bubble's clock stands still.
const moment = time.Millisecond

// fakeFan is a fan client whose requests wait for the test.
type fakeFan struct {
	// openErr is why the client cannot be opened, if it cannot.
	openErr error
	opened  []string
	pushed  func(philips.Reading, error)

	mu     sync.Mutex
	checks []chan error
	reads  []*fanRead
	writes []*fanWrite
}

type fanRead struct {
	requested time.Time
	answer    chan fanAnswer
}

type fanAnswer struct {
	reading philips.Reading
	err     error
}

type fanWrite struct {
	what    string
	outcome chan philips.Outcome
}

func (f *fakeFan) open(address string, localPort int, pushed func(philips.Reading, error)) (FanClient, error) {
	f.opened = append(f.opened, fmt.Sprintf("%s from %d", address, localPort))
	if f.openErr != nil {
		return nil, f.openErr
	}
	f.pushed = pushed
	return f, nil
}

func (f *fakeFan) Check(context.Context) error {
	answer := make(chan error, 1)
	f.mu.Lock()
	f.checks = append(f.checks, answer)
	f.mu.Unlock()
	return <-answer
}

func (f *fakeFan) Status(context.Context) (philips.Reading, error) {
	r := &fanRead{requested: time.Now(), answer: make(chan fanAnswer, 1)}
	f.mu.Lock()
	f.reads = append(f.reads, r)
	f.mu.Unlock()
	a := <-r.answer
	return a.reading, a.err
}

func (f *fakeFan) Write(ch philips.Change) <-chan philips.Outcome {
	w := &fanWrite{what: describeFan(ch), outcome: make(chan philips.Outcome, 1)}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, w)
	return w.outcome
}

func describeFan(ch philips.Change) string {
	known := map[string]philips.Change{
		"power on": philips.SetPower(true), "power off": philips.SetPower(false),
		"rotation on": philips.SetRotation(true), "rotation off": philips.SetRotation(false),
		"beep on": philips.SetBeep(true), "beep off": philips.SetBeep(false),
		"mode 1": philips.SetMode(philips.Speed1), "mode 2": philips.SetMode(philips.Speed2),
		"mode 3": philips.SetMode(philips.Speed3), "mode Natural": philips.SetMode(philips.Natural),
		"mode Sleep": philips.SetMode(philips.Sleep),
	}
	for hours := range 13 {
		known[fmt.Sprintf("timer %d", hours)] = philips.SetTimer(hours)
	}
	for what, k := range known {
		if reflect.DeepEqual(k, ch) {
			return what
		}
	}
	return fmt.Sprintf("unknown change %+v", ch)
}

// fanHouse is a house whose fan answers when the test says so.
type fanHouse struct {
	*house
	fan *fakeFan
	fc  *fanController
}

// withFan runs test in a focused window whose fan is on its first handshake.
func withFan(t *testing.T, test func(h *fanHouse)) {
	t.Helper()
	withThisFan(t, &fakeFan{}, test)
}

func withThisFan(t *testing.T, f *fakeFan, test func(h *fanHouse)) {
	t.Helper()
	openHouse(t, true, true, f.open, func(h *house) {
		fh := &fanHouse{house: h, fan: f, fc: h.m.fan}
		defer fh.closeFan()
		h.tt.Resize(Width, Height)
		test(fh)
	})
}

// withAnsweringFan is withFan after the handshake, during the first read.
func withAnsweringFan(t *testing.T, test func(h *fanHouse)) {
	t.Helper()
	withFan(t, func(h *fanHouse) {
		h.checked(nil)
		test(h)
	})
}

// withKnownFan is withFan after a first read that gave st.
func withKnownFan(t *testing.T, st philips.State, test func(h *fanHouse)) {
	t.Helper()
	withAnsweringFan(t, func(h *fanHouse) {
		h.reads(st)
		test(h)
	})
}

// withSilentFan is withFan after a first read that got no reply.
func withSilentFan(t *testing.T, test func(h *fanHouse)) {
	t.Helper()
	withAnsweringFan(t, func(h *fanHouse) {
		h.readFails(errStateUnknown)
		test(h)
	})
}

// closeFan lets every goroutine of the controller end.
func (h *fanHouse) closeFan() {
	h.m.SetFocused(false)
	for len(h.fan.checks)+len(h.fan.reads)+len(h.fan.writes) > 0 {
		for _, c := range h.fan.checks {
			c <- errFanUnreachable
		}
		for _, r := range h.fan.reads {
			r.answer <- fanAnswer{err: errFanUnreachable}
		}
		for _, w := range h.fan.writes {
			w.outcome <- philips.Outcome{Err: philips.ErrClosed}
		}
		h.fan.checks, h.fan.reads, h.fan.writes = nil, nil, nil
		h.settle()
	}
}

// takeFirst removes and returns the first of a fake's requests.
func takeFirst[T any](h *fanHouse, what string, from *[]T) T {
	h.Helper()
	if len(*from) == 0 {
		h.Fatalf("no %s on its way", what)
	}
	first := (*from)[0]
	*from = slices.Delete(*from, 0, 1)
	return first
}

// checked ends the handshake.
func (h *fanHouse) checked(err error) {
	h.Helper()
	takeFirst(h, "handshake", &h.fan.checks) <- err
	h.settle()
	h.pass(moment)
}

// reads ends the first read with st.
func (h *fanHouse) reads(st philips.State) {
	h.Helper()
	h.pass(moment)
	r := takeFirst(h, "read", &h.fan.reads)
	r.answer <- fanAnswer{reading: philips.Reading{State: st, Requested: r.requested, Received: time.Now()}}
	h.settle()
	h.pass(moment)
}

func (h *fanHouse) readFails(err error) {
	h.Helper()
	h.pass(moment)
	takeFirst(h, "read", &h.fan.reads).answer <- fanAnswer{err: err}
	h.settle()
	h.pass(moment)
}

func (h *fanHouse) push(st philips.State) {
	h.Helper()
	h.pass(moment)
	h.fan.pushed(philips.Reading{State: st, Received: time.Now()}, nil)
	h.settle()
	h.pass(moment)
}

// replies ends the first write, which must be want, as a fan that took it does.
func (h *fanHouse) replies(want string) {
	h.Helper()
	h.ends(want, philips.Outcome{Replied: time.Now()})
}

func (h *fanHouse) writeFails(want string, err error) {
	h.Helper()
	h.ends(want, philips.Outcome{Err: err})
}

func (h *fanHouse) ends(want string, out philips.Outcome) {
	h.Helper()
	w := takeFirst(h, "write", &h.fan.writes)
	if w.what != want {
		h.Errorf("wrote %q, want %q", w.what, want)
	}
	w.outcome <- out
	h.settle()
	h.pass(moment)
}

// expectFan checks what is on its way to the fan.
func (h *fanHouse) expectFan(checks, reads int, writes ...string) {
	h.Helper()
	var got []string
	for _, w := range h.fan.writes {
		got = append(got, w.what)
	}
	if len(h.fan.checks) != checks || len(h.fan.reads) != reads || !slices.Equal(got, writes) {
		h.Errorf("on their way are %d handshakes, %d reads and the writes %q, want %d, %d and %q",
			len(h.fan.checks), len(h.fan.reads), got, checks, reads, writes)
	}
}

// expectForm checks the status line, whether it offers Retry, and which form
// the panel has.
func (h *fanHouse) expectForm(status string, retry, known bool) {
	h.Helper()
	panel := h.access(ui.RoleRegion, "Fan panel").Bounds
	got := ""
	for _, a := range h.tt.AccessAll() {
		if a.Role == ui.RoleStatus && a.Bounds.X >= panel.X {
			got = a.Name + a.Value
			break
		}
	}
	if got != status {
		h.Errorf("the status is %q, want %q", got, status)
	}
	h.expectRetry("Fan", retry)
	for _, name := range []string{"Fan power", "Fan rotation", "Fan beep"} {
		_, isSwitch := h.tt.AccessByRole(ui.RoleSwitch, name)
		_, isPair := h.tt.AccessByRole(ui.RoleToggleButton, name+" On")
		if isSwitch != known || isPair == known {
			h.Errorf("%s is a switch: %v and buttons: %v, want known form: %v", name, isSwitch, isPair, known)
		}
	}
}

// fanShows is what the panel shows for each control: "-" for nothing. The rest
// is "…" for a spinner, "?" for "sent, unconfirmed" and "!" for a problem.
func (h *fanHouse) fanShows() string {
	h.Helper()
	parts := []string{
		"power " + h.switchShows("Fan power"),
		"mode " + h.modeShows(),
		"rotation " + h.switchShows("Fan rotation"),
		"timer " + h.timerShows(),
		"beep " + h.switchShows("Fan beep"),
	}
	for c := range fanControls {
		name := []string{"Fan power", "Fan mode", "Fan rotation", "Fan timer", "Fan beep"}[c]
		if _, ok := h.tt.AccessByRole(ui.RoleProgress, name+" pending"); ok {
			parts[c] += "…"
		}
		if _, ok := h.tt.AccessByRole(ui.RoleStatus, name+" sent, unconfirmed"); ok {
			parts[c] += "?"
		}
		if _, ok := h.tt.AccessByRole(ui.RoleButton, "Retry "+name); ok {
			parts[c] += "!"
		}
	}
	return strings.Join(parts, ", ")
}

func (h *fanHouse) switchShows(name string) string {
	if a, ok := h.tt.AccessByRole(ui.RoleSwitch, name); ok {
		if a.Checked {
			return "on"
		}
		return "off"
	}
	on, off := h.access(ui.RoleToggleButton, name+" On"), h.access(ui.RoleToggleButton, name+" Off")
	switch {
	case on.Checked && off.Checked:
		return "both"
	case on.Checked:
		return "on"
	case off.Checked:
		return "off"
	}
	return "-"
}

func (h *fanHouse) modeShows() string {
	shows := "-"
	for _, m := range fanModes {
		if h.access(ui.RoleRadio, m.label).Checked {
			shows = m.label
		}
	}
	return shows
}

func (h *fanHouse) timerShows() string {
	if v := h.access(ui.RolePopUpButton, "Fan timer").Value; v != "" {
		return v
	}
	return "-"
}

func (h *fanHouse) expectFanShows(want string) {
	h.Helper()
	if got := h.fanShows(); got != want {
		h.Errorf("shows %s\n     want %s", got, want)
	}
}

// choose picks an option of the timer.
func (h *fanHouse) choose(option string) {
	h.Helper()
	h.click("Fan timer")
	h.click(option)
}
