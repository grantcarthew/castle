// Package ui holds castle's views and the state they show.
package ui

import (
	"errors"
	"log"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/config"
)

// phase is how far start-up has come.
type phase int

const (
	phaseLoading phase = iota
	phaseReady
	phaseFailed
)

// failure is why castle has no configuration to work with.
type failure struct {
	path     string
	problems string
}

// Model is the state the window shows. After the window opens, change it only
// on the main thread, as through mygo.Window.Update.
type Model struct {
	phase        *ui.Signal[phase]
	config       *ui.Signal[config.Config]
	failure      *ui.Signal[failure]
	lightsLinked *ui.Signal[bool]

	// lights is nil until the configuration is loaded.
	lights    *lightsController
	newLight  func(address string) LightClient
	saveState func(config.State) error
	focused   bool
}

// NewModel returns the state of a window whose files are not loaded yet.
// newLight makes the client of the light at an address.
func NewModel(newLight func(address string) LightClient) *Model {
	return &Model{
		newLight:     newLight,
		saveState:    func(config.State) error { return nil },
		phase:        ui.NewSignal(phaseLoading),
		config:       ui.NewSignal(config.Config{}),
		failure:      ui.NewSignal(failure{}),
		lightsLinked: ui.NewSignal(config.DefaultState().LightsLinked),
	}
}

// configured shows a loaded configuration and starts on its devices. update
// must run its argument on the main thread.
func (m *Model) configured(cfg config.Config, update func(func())) {
	m.config.Set(cfg)
	m.lights = newLightsController(cfg.Lights[:], m.newLight, update)
	m.lights.readAll()
	m.lights.setRefreshing(m.focused)
	m.phase.Set(phaseReady)
}

// SetFocused tells whether the window has the focus. The devices are read when
// it gains it and from time to time while it keeps it.
func (m *Model) SetFocused(focused bool) {
	if focused == m.focused {
		return
	}
	m.focused = focused
	if m.lights == nil {
		return
	}
	if focused {
		m.lights.readAll()
	}
	m.lights.setRefreshing(focused)
}

// linkChanged remembers the "Both" switch.
func (m *Model) linkChanged() {
	if err := m.saveState(config.State{LightsLinked: m.lightsLinked.Peek()}); err != nil {
		log.Printf("the lights switch will not be remembered: %v", err)
	}
}

// Failed shows why the configuration could not be loaded.
func (m *Model) Failed(err error) {
	f := failure{problems: err.Error()}
	if ce, ok := errors.AsType[*config.Error](err); ok {
		f.path = ce.Path
		f.problems = ce.Summary()
	}
	m.failure.Set(f)
	m.phase.Set(phaseFailed)
}
