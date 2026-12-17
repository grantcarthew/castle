package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/config"
	"github.com/grantcarthew/castle/internal/elgato"
	"github.com/grantcarthew/castle/internal/philips"
)

const (
	left  = "Left"
	right = "Right"
)

var (
	errSilent     = fmt.Errorf("fake: %w", elgato.ErrNoResponse)
	errUnreadable = fmt.Errorf("fake: %w", elgato.ErrUnreadable)
	errStatus     = &elgato.StatusError{Code: 500}

	leftState  = elgato.State{On: true, Brightness: 14, Mireds: 250}
	rightState = elgato.State{On: true, Brightness: 40, Mireds: 200}
)

// call is a request a fake light holds until the test answers it.
type call struct {
	what   string
	change elgato.Change
	answer chan answer
}

type answer struct {
	state elgato.State
	err   error
}

// fakeLight is a light client whose requests wait for the test.
type fakeLight struct {
	mu    sync.Mutex
	calls []*call
}

func (f *fakeLight) do(what string, ch elgato.Change) (elgato.State, error) {
	c := &call{what: what, change: ch, answer: make(chan answer, 1)}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	a := <-c.answer
	return a.state, a.err
}

func (f *fakeLight) State(context.Context) (elgato.State, error) {
	return f.do("read", elgato.Change{})
}

func (f *fakeLight) Set(_ context.Context, ch elgato.Change) (elgato.State, error) {
	return f.do("set"+describe(ch), ch)
}

func (f *fakeLight) Identify(context.Context) error {
	_, err := f.do("identify", elgato.Change{})
	return err
}

func describe(ch elgato.Change) string {
	var b strings.Builder
	if ch.On != nil {
		fmt.Fprintf(&b, " on=%v", *ch.On)
	}
	if ch.Brightness != nil {
		fmt.Fprintf(&b, " brightness=%d", *ch.Brightness)
	}
	if ch.Mireds != nil {
		fmt.Fprintf(&b, " mireds=%d", *ch.Mireds)
	}
	return b.String()
}

// house is a real model over fake lights, with the window's view of it. It
// lives in a synctest bubble, whose clock drives the refresh timer.
type house struct {
	*testing.T
	m      *Model
	tt     *ui.Tester
	fakes  map[string]*fakeLight
	states map[string]elgato.State
	saved  []config.State

	mu      sync.Mutex
	updates []func()
}

// inHouse runs test in a window that is not focused, whose lights are on their
// first read.
func inHouse(t *testing.T, linked bool, test func(h *house)) {
	t.Helper()
	openHouse(t, linked, false, noFan, test)
}

// openHouse is inHouse with a window that may have gained the focus before the
// configuration was loaded, as it does at launch, and with a fan.
func openHouse(t *testing.T, linked, focused bool, openFan OpenFan, test func(h *house)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		h := &house{
			T:      t,
			fakes:  map[string]*fakeLight{left: {}, right: {}},
			states: map[string]elgato.State{left: leftState, right: rightState},
		}
		h.m = NewModel(func(address string) LightClient { return h.fakes[address] }, openFan)
		h.m.lightsLinked.Set(linked)
		h.m.saveState = func(st config.State) error {
			h.saved = append(h.saved, st)
			return nil
		}
		h.tt = newTester(t, h.m, func() {})
		h.m.SetFocused(focused)
		h.m.configured(config.Config{Lights: [2]config.Light{{Label: left, Address: left}, {Label: right, Address: right}}, Fan: config.Fan{Address: "192.0.2.3", LocalPort: 25683}}, h.update)
		h.settle()
		defer h.close()
		test(h)
	})
}

// inConnectedHouse is inHouse with both first reads answered.
func inConnectedHouse(t *testing.T, linked bool, test func(h *house)) {
	t.Helper()
	inHouse(t, linked, func(h *house) {
		h.connect(left)
		h.connect(right)
		test(h)
	})
}

func (h *house) update(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updates = append(h.updates, fn)
}

// settle runs what the goroutines posted until nothing more comes, and draws.
func (h *house) settle() {
	for {
		synctest.Wait()
		h.mu.Lock()
		updates := h.updates
		h.updates = nil
		h.mu.Unlock()
		if len(updates) == 0 {
			break
		}
		for _, fn := range updates {
			fn()
			ui.Flush()
		}
	}
	h.tt.Frame()
}

func (h *house) pass(d time.Duration) {
	time.Sleep(d)
	h.settle()
}

// close lets every goroutine of the controller end.
func (h *house) close() {
	h.m.SetFocused(false)
	for {
		h.settle()
		open := false
		for _, f := range h.fakes {
			for _, c := range f.calls {
				open = true
				c.answer <- answer{err: errSilent}
			}
			f.calls = nil
		}
		if !open {
			return
		}
	}
}

func (h *house) light(name string) *light {
	for _, l := range h.m.lights.lights {
		if l.label == name {
			return l
		}
	}
	h.Fatalf("no light %s", name)
	return nil
}

// expect checks the one request that is on its way to a light, "" for none.
func (h *house) expect(name, want string) {
	h.Helper()
	var got []string
	for _, c := range h.fakes[name].calls {
		got = append(got, c.what)
	}
	if strings.Join(got, "; ") != want {
		h.Errorf("%s has %q on its way, want %q", name, got, want)
	}
}

func (h *house) expectBoth(want string) {
	h.Helper()
	h.expect(left, want)
	h.expect(right, want)
}

func (h *house) take(name string) *call {
	h.Helper()
	f := h.fakes[name]
	if len(f.calls) != 1 {
		h.Fatalf("%s has %d requests on their way, want 1", name, len(f.calls))
	}
	c := f.calls[0]
	f.calls = nil
	return c
}

// obey answers as a working light does.
func (h *house) obey(name string) {
	h.Helper()
	c := h.take(name)
	st := h.states[name]
	if c.change.On != nil {
		st.On = *c.change.On
	}
	if c.change.Brightness != nil {
		st.Brightness = *c.change.Brightness
	}
	if c.change.Mireds != nil {
		st.Mireds = *c.change.Mireds
	}
	h.states[name] = st
	c.answer <- answer{state: st}
	h.settle()
}

// reply answers with a state of the test's choosing.
func (h *house) reply(name string, st elgato.State) {
	h.Helper()
	h.take(name).answer <- answer{state: st}
	h.settle()
}

func (h *house) fail(name string, err error) {
	h.Helper()
	h.take(name).answer <- answer{err: err}
	h.settle()
}

func (h *house) connect(name string) {
	h.Helper()
	h.expect(name, "read")
	h.obey(name)
}

// do runs fn as a handler of the window would run.
func (h *house) do(fn func()) {
	fn()
	ui.Flush()
	h.settle()
}

func (h *house) click(label string) {
	h.Helper()
	if err := h.tt.Click(label); err != nil {
		h.Fatal(err)
	}
	h.settle()
}

// slide presses a slider at a fraction of its width.
func (h *house) slide(label string, at float32) {
	h.Helper()
	box := h.access(ui.RoleSlider, label).Bounds
	p := pointOn(box, at)
	h.tt.Press(p, 0)
	h.tt.Release(p)
	h.settle()
}

// pointOn is a point inside box, at a fraction of its width.
func pointOn(box ui.Rect, at float32) ui.Point {
	return ui.Point{X: box.X + 1 + (box.W-2)*at, Y: box.Y + box.H/2}
}

func (h *house) access(role ui.AccessRole, name string) ui.AccessInfo {
	h.Helper()
	a, ok := h.tt.AccessByRole(role, name)
	if !ok {
		h.Fatalf("no %v named %q in %q", role, name, h.tt.Texts())
	}
	return a
}

func (h *house) expectText(want string) {
	h.Helper()
	if !h.tt.HasExactText(want) {
		h.Errorf("no %q in %q", want, h.tt.Texts())
	}
}

func (h *house) expectNoText(text string) {
	h.Helper()
	if h.tt.HasText(text) {
		h.Errorf("%q shows in %q", text, h.tt.Texts())
	}
}

func (h *house) expectShown(g lightGroup, c lightControl, want int) {
	h.Helper()
	if got, known := g.shown(c); got != want || !known {
		h.Errorf("control %d shows %d (known %v), want %d", c, got, known, want)
	}
}

func (h *house) expectProblem(g lightGroup, c lightControl, want string) {
	h.Helper()
	if got := g.problem(c); got != want {
		h.Errorf("control %d has the problem %q, want %q", c, got, want)
	}
}

func (h *house) expectLink(name string, want link) {
	h.Helper()
	if got := h.light(name).link.Peek(); got != want {
		h.Errorf("%s has link state %d, want %d", name, got, want)
	}
}

// noFan is for a test that is not about the fan. The fan panel then shows none
// of the texts that the lights panel does.
func noFan(string, int, func(philips.Reading, error)) (FanClient, error) {
	return nil, errors.New("this house has no fan")
}

// noClients is for a test that is not about the lights, which never answer.
func noClients(string) LightClient { return silentLight{} }

type silentLight struct{}

func (silentLight) State(context.Context) (elgato.State, error)              { select {} }
func (silentLight) Set(context.Context, elgato.Change) (elgato.State, error) { select {} }
func (silentLight) Identify(context.Context) error                           { select {} }
