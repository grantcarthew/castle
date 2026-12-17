package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/grantcarthew/castle/internal/config"
)

func TestLoad(t *testing.T) {
	const (
		ready   = "Connecting…"
		failed  = "No configuration"
		damaged = "lights: ["
	)
	tests := []struct {
		name       string
		config     string
		state      string
		want       string
		notWant    string
		wantLinked bool
	}{
		{name: "first run", want: ready, notWant: failed, wantLinked: true},
		{name: "remembered state", state: `{"lights_linked": false}`, want: ready, notWant: failed, wantLinked: false},
		{name: "damaged state", state: "{", want: ready, notWant: failed, wantLinked: true},
		{name: "damaged config", config: damaged, state: `{"lights_linked": false}`, want: failed, notWant: ready, wantLinked: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			paths := config.Paths{Config: t.TempDir(), State: t.TempDir()}
			write(t, filepath.Join(paths.Config, "config.cue"), tc.config)
			write(t, filepath.Join(paths.State, "state.json"), tc.state)
			m := NewModel(noClients, noFan)
			tt := newTester(t, m, func() {})

			var updates []func()
			m.Load(paths, func(fn func()) { updates = append(updates, fn) })
			if m.phase.Peek() != phaseLoading {
				t.Error("the model changed outside update")
			}
			for _, fn := range updates {
				fn()
			}
			tt.Frame()

			if !tt.HasText(tc.want) || tt.HasText(tc.notWant) {
				t.Errorf("shows %q, want %q and not %q", tt.Texts(), tc.want, tc.notWant)
			}
			if got := m.lightsLinked.Peek(); got != tc.wantLinked {
				t.Errorf("lights linked %v, want %v", got, tc.wantLinked)
			}
		})
	}
}

// write makes a file, unless there is nothing to put in it.
func write(t *testing.T, path, content string) {
	t.Helper()
	if content == "" {
		return
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
