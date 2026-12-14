// Package ui holds castle's views and the state they show.
package ui

import (
	"errors"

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
}

// NewModel returns the state of a window whose files are not loaded yet.
func NewModel() *Model {
	return &Model{
		phase:        ui.NewSignal(phaseLoading),
		config:       ui.NewSignal(config.Config{}),
		failure:      ui.NewSignal(failure{}),
		lightsLinked: ui.NewSignal(config.DefaultState().LightsLinked),
	}
}

// configured shows a loaded configuration.
func (m *Model) configured(cfg config.Config) {
	m.config.Set(cfg)
	m.phase.Set(phaseReady)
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
