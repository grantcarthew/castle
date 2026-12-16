package ui

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/elgato"
)

// LightClient talks to one light. Its methods block.
type LightClient interface {
	State(context.Context) (elgato.State, error)
	Set(context.Context, elgato.Change) (elgato.State, error)
	Identify(context.Context) error
}

// link is whether a device answers.
type link int

const (
	linkConnecting link = iota
	linkConnected
	linkUnreachable
)

// lightControl is one of the things a light can be told.
type lightControl int

const (
	power lightControl = iota
	brightness
	warmth
	identify
	lightControls
)

// lightSettings are the controls that have a value the light reports.
var lightSettings = [...]lightControl{power, brightness, warmth}

// choice is a value the user chose: 0 or 1 for power, percent for brightness,
// mireds for warmth, and nothing for identify. The zero choice is none.
type choice struct {
	value int
	// serial orders choices; a later one has a higher serial.
	serial int
}

func (c choice) made() bool { return c.serial != 0 }

// command is how far what the user chose for one control of one light has come.
type command struct {
	waiting choice
	sent    choice
	// failed is the choice that failed, for the reason in problem. It stays
	// while it is tried again.
	failed  choice
	problem string
}

func (c command) pending() bool { return c.waiting.made() || c.sent.made() }

func (c command) latest() choice {
	if c.waiting.made() {
		return c.waiting
	}
	return c.sent
}

// reading is a light's last confirmed state, if it ever gave one.
type reading struct {
	known bool
	state elgato.State
}

func (r reading) value(c lightControl) int {
	switch c {
	case power:
		if r.state.On {
			return 1
		}
		return 0
	case brightness:
		return r.state.Brightness
	case warmth:
		return r.state.Mireds
	}
	return 0
}

// light sends one light its requests, one at a time, and holds what is known
// of it. Use it on the main thread only.
type light struct {
	label  string
	client LightClient
	// update runs a function on the main thread.
	update func(func())

	link      *ui.Signal[link]
	confirmed *ui.Signal[reading]
	commands  [lightControls]*ui.Signal[command]

	busy        bool
	readWaiting bool
}

func newLight(label string, client LightClient, update func(func())) *light {
	l := &light{
		label:     label,
		client:    client,
		update:    update,
		link:      ui.NewSignal(linkConnecting),
		confirmed: ui.NewSignal(reading{}),
	}
	for c := range l.commands {
		l.commands[c] = ui.NewSignal(command{})
	}
	return l
}

// choose queues ch, in place of a choice for the same control that still waits.
func (l *light) choose(c lightControl, ch choice) {
	l.commands[c].Update(func(cmd command) command {
		cmd.waiting = ch
		return cmd
	})
	l.next()
}

// forget drops the failure of c.
func (l *light) forget(c lightControl) {
	l.commands[c].Update(func(cmd command) command {
		cmd.failed, cmd.problem = choice{}, ""
		return cmd
	})
}

// read queues a read, unless one waits.
func (l *light) read() {
	l.readWaiting = true
	l.next()
}

// poll reads the light unless a request is on its way: its result is as good,
// and a light that is slow to answer is not to be asked more.
func (l *light) poll() {
	if !l.busy {
		l.read()
	}
}

// next starts the request that is due, if the light is free.
func (l *light) next() {
	if l.busy {
		return
	}
	if ch, ok := l.takeSettings(); ok {
		l.request(func(ctx context.Context) func() {
			st, err := l.client.Set(ctx, ch)
			return func() { l.settingsDone(st, err) }
		})
		return
	}
	if l.take(identify) {
		l.request(func(ctx context.Context) func() {
			err := l.client.Identify(ctx)
			return func() { l.identifyDone(err) }
		})
		return
	}
	if l.readWaiting {
		l.readWaiting = false
		l.request(func(ctx context.Context) func() {
			st, err := l.client.State(ctx)
			return func() { l.readDone(st, err) }
		})
	}
}

// request runs send off the main thread, then what it returns on it.
func (l *light) request(send func(context.Context) func()) {
	l.busy = true
	go func() {
		done := send(context.Background())
		l.update(func() {
			l.busy = false
			done()
			l.next()
		})
	}()
}

// take marks what waits for c as sent, and reports whether anything did.
func (l *light) take(c lightControl) bool {
	cmd := l.commands[c].Peek()
	if !cmd.waiting.made() {
		return false
	}
	cmd.sent, cmd.waiting = cmd.waiting, choice{}
	l.commands[c].Set(cmd)
	return true
}

// takeSettings marks every waiting setting as sent, in one change.
func (l *light) takeSettings() (elgato.Change, bool) {
	var ch elgato.Change
	var any bool
	for _, c := range lightSettings {
		if !l.take(c) {
			continue
		}
		any = true
		value := l.commands[c].Peek().sent.value
		switch c {
		case power:
			on := value != 0
			ch.On = &on
		case brightness:
			ch.Brightness = &value
		case warmth:
			ch.Mireds = &value
		}
	}
	return ch, any
}

func (l *light) readDone(st elgato.State, err error) {
	if err != nil {
		l.lost(err)
		return
	}
	l.confirm(st)
}

func (l *light) settingsDone(st elgato.State, err error) {
	if errors.Is(err, elgato.ErrNoResponse) {
		l.lost(err)
		return
	}
	if err == nil {
		l.confirm(st)
	}
	for _, c := range lightSettings {
		sent := l.commands[c].Peek().sent
		if !sent.made() {
			continue
		}
		problem := problemOf(err)
		if err == nil && l.confirmed.Peek().value(c) != sent.value {
			problem = "The light did not take the change"
		}
		l.settle(c, problem)
	}
	if err != nil {
		log.Printf("light %s: %v", l.label, err)
	}
}

func (l *light) identifyDone(err error) {
	if errors.Is(err, elgato.ErrNoResponse) {
		l.lost(err)
		return
	}
	l.settle(identify, problemOf(err))
	if err != nil {
		log.Printf("light %s: %v", l.label, err)
	}
}

// confirm takes in a state the light reported.
func (l *light) confirm(st elgato.State) {
	l.confirmed.Set(reading{known: true, state: st})
	l.link.Set(linkConnected)
}

// settle ends what was sent for c: it failed if there is a problem. A later
// choice that waits decides instead.
func (l *light) settle(c lightControl, problem string) {
	l.commands[c].Update(func(cmd command) command {
		sent := cmd.sent
		cmd.sent = choice{}
		if cmd.waiting.made() {
			return cmd
		}
		cmd.failed, cmd.problem = choice{}, ""
		if problem != "" {
			cmd.failed, cmd.problem = sent, problem
		}
		return cmd
	})
}

// lost marks the light unreachable and fails all that was sent or waits, which
// would otherwise run into a timeout each.
func (l *light) lost(err error) {
	if l.link.Peek() != linkUnreachable {
		log.Printf("light %s is unreachable: %v", l.label, err)
	}
	l.link.Set(linkUnreachable)
	for _, sig := range l.commands {
		if cmd := sig.Peek(); cmd.pending() {
			sig.Set(command{failed: cmd.latest(), problem: problemOf(err)})
		}
	}
}

// problemOf says what went wrong in the user's words, or "" for no error.
func problemOf(err error) string {
	if err == nil {
		return ""
	}
	if se, ok := errors.AsType[*elgato.StatusError](err); ok {
		return fmt.Sprintf("The light reported an error (HTTP %d)", se.Code)
	}
	if errors.Is(err, elgato.ErrUnreadable) {
		return "The light's reply could not be read"
	}
	return "No response"
}
