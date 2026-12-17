package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/config"
	"github.com/grantcarthew/castle/internal/philips"
)

// tallHeight is a window in which every control shows without scrolling.
const tallHeight = 960

func newTester(t *testing.T, m *Model, quit func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(View(m, quit), MinWidth, MinHeight)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			t.Errorf("signals written while a view is made, at %v", w)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			t.Errorf("effects that follow nothing, at %v", e)
		}
	})
	return tt
}

func TestWindowBeforeLoading(t *testing.T) {
	tt := newTester(t, NewModel(noClients, noFan), func() {})
	for _, want := range []string{"Lights", "Fan", "Loading…"} {
		if !tt.HasExactText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	lights, okLights := tt.Find("Lights panel")
	fan, okFan := tt.Find("Fan panel")
	if !okLights || !okFan || lights.X >= fan.X || lights.Y != fan.Y {
		t.Errorf("panels are not side by side with lights on the left: %v and %v", lights, fan)
	}
}

func TestConfigured(t *testing.T) {
	inHouse(t, true, func(h *house) {
		h.expectText("Connecting…")
		h.expectText("this house has no fan")
		h.expectNoText("Loading…")
	})
}

func TestFailed(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want []string
	}{
		{
			name: "config error",
			err: &config.Error{Path: "/x/config.cue", Problems: []config.Problem{
				{Field: "lights.0.address", Message: "must be a host name"},
				{Message: "line 3: expected ']'"},
			}},
			want: []string{"/x/config.cue", "lights.0.address: must be a host name", "line 3: expected ']'"},
		},
		{"other error", errors.New("$HOME is not set"), []string{"$HOME is not set"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := NewModel(noClients, noFan)
			tt := newTester(t, m, func() {})
			m.Failed(tc.err)
			tt.Frame()
			for _, want := range append(tc.want, "No configuration") {
				if !tt.HasText(want) {
					t.Errorf("no %q in %q", want, tt.Texts())
				}
			}
		})
	}
}

func TestQuitShortcut(t *testing.T) {
	quits := 0
	tt := newTester(t, NewModel(noClients, noFan), func() { quits++ })
	tt.Key(ui.Cmd, ui.KeyQ)
	if quits != 1 {
		t.Errorf("quit ran %d times, want 1", quits)
	}
}

func TestLongErrorListLeavesRoomForPanels(t *testing.T) {
	m := NewModel(noClients, noFan)
	tt := newTester(t, m, func() {})
	problems := make([]config.Problem, 30)
	for i := range problems {
		problems[i] = config.Problem{Field: "lights.0.address", Message: strings.Repeat("word ", 20)}
	}
	m.Failed(&config.Error{Path: "/x/config.cue", Problems: problems})
	tt.Frame()
	banner, okBanner := tt.Find("Configuration error")
	lights, okLights := tt.Find("Lights panel")
	if !okBanner || !okLights {
		t.Fatalf("banner or panel missing from %q", tt.Texts())
	}
	if banner.H > MinHeight/2 || lights.H < MinHeight/2 {
		t.Errorf("banner %v leaves the panel only %v", banner, lights)
	}
}

func TestLongNamesStayInTheirPanel(t *testing.T) {
	const (
		label   = "The light on the shelf behind the desk that nobody has used since winter"
		problem = "opening UDP port 25683: listen udp :25683: bind: a reason that goes on and on"
	)
	m := NewModel(noClients, func(string, int, func(philips.Reading, error)) (FanClient, error) {
		return nil, errors.New(problem)
	})
	m.lightsLinked.Set(false)
	tt := newTester(t, m, func() {})
	m.configured(config.Config{
		Lights: [2]config.Light{{Label: label, Address: "a"}, {Label: "B", Address: "b"}},
	}, func(func()) {})
	tt.Frame()
	for text, name := range map[string]string{label: "Lights panel", problem: "Fan panel"} {
		panel, okPanel := tt.Find(name)
		box, okBox := tt.Find(text)
		if !okPanel || !okBox {
			t.Errorf("no %q or no %q", name, text)
			continue
		}
		if box.W < panel.W/2 || box.X+box.W > panel.X+panel.W {
			t.Errorf("%q shows at %v in the panel %v", text, box, panel)
		}
	}
}
