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
	failure      *ui.Signal[failure]
	lightsLinked *ui.Signal[bool]

	// The controllers are nil until the configuration is loaded.
	lights    *lightsController
	fan       *fanController
	newLight  func(address string) LightClient
	openFan   OpenFan
	saveState func(config.State) error
	focused   bool
}

// NewModel returns the state of a window whose files are not loaded yet.
// newLight makes the client of the light at an address, and openFan that of the
// fan.
func NewModel(newLight func(address string) LightClient, openFan OpenFan) *Model {
	return &Model{
		newLight:     newLight,
		openFan:      openFan,
		saveState:    func(config.State) error { return nil },
		phase:        ui.NewSignal(phaseLoading),
		failure:      ui.NewSignal(failure{}),
		lightsLinked: ui.NewSignal(config.DefaultState().LightsLinked),
	}
}

// configured starts on the devices of a loaded configuration. update
// must run its argument on the main thread.
func (m *Model) configured(cfg config.Config, update func(func())) {
	m.lights = newLightsController(cfg.Lights[:], m.newLight, update)
	m.lights.readAll()
	m.lights.setRefreshing(m.focused)
	m.fan = newFanController(cfg.Fan, m.openFan, update)
	m.fan.setFocused(m.focused)
	m.fan.connect()
	m.phase.Set(phaseReady)
}

// SetFocused tells whether the window has the focus. The lights are read when
// it gains it and from time to time while it keeps it. The fan is not, as each
// read of it is a subscription that cannot be cancelled.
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
	m.fan.setFocused(focused)
}

// linkLights chooses whether one set of controls drives both lights, and
// remembers it.
func (m *Model) linkLights(linked bool) {
	if linked == m.lightsLinked.Peek() {
		return
	}
	m.lightsLinked.Set(linked)
	if err := m.saveState(config.State{LightsLinked: linked}); err != nil {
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
