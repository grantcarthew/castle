package ui

import "time"

// alarm runs one function later. Use it on the main thread only.
type alarm struct {
	// update runs a function on the main thread.
	update func(func())
	// stop ends the wait; nil before the first.
	stop func()
}

// set runs fn on the main thread once d has passed, in place of what was set
// before.
func (a *alarm) set(d time.Duration, fn func()) {
	a.clear()
	stopped := false
	timer := time.AfterFunc(d, func() {
		a.update(func() {
			// The alarm may have been stopped after the timer ran out.
			if !stopped {
				fn()
			}
		})
	})
	a.stop = func() {
		stopped = true
		timer.Stop()
	}
}

func (a *alarm) clear() {
	if a.stop != nil {
		a.stop()
	}
}
