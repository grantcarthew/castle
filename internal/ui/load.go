package ui

import (
	"log"

	"github.com/grantcarthew/castle/internal/config"
)

// Load reads castle's files and shows the result. It blocks, so run it on a
// goroutine; update must run its argument on the main thread, as
// mygo.Window.Update does.
func (m *Model) Load(paths config.Paths, update func(func())) {
	state, err := config.LoadState(paths.State)
	if err != nil {
		log.Printf("using the default state: %v", err)
	}
	update(func() {
		m.lightsLinked.Set(state.LightsLinked)
		m.saveState = func(st config.State) error { return config.SaveState(paths.State, st) }
	})

	cfg, err := config.Load(paths.Config)
	if err != nil {
		log.Print(err)
		update(func() { m.Failed(err) })
		return
	}
	update(func() { m.configured(cfg, update) })
}
