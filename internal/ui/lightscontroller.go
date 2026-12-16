package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/grantcarthew/castle/internal/config"
)

// refreshInterval is how often the lights are read while the window is focused.
const refreshInterval = 10 * time.Second

// lightsController drives all the lights. Use it on the main thread only.
type lightsController struct {
	lights []*light
	// update runs a function on the main thread.
	update func(func())
	// choices counts the choices made, to order them.
	choices int
	// stopRefresh ends the refresh timer; nil while it is not running.
	stopRefresh func()
}

func newLightsController(cfg []config.Light, client func(address string) LightClient, update func(func())) *lightsController {
	lc := &lightsController{update: update}
	for _, c := range cfg {
		lc.lights = append(lc.lights, newLight(c.Label, client(c.Address), update))
	}
	return lc
}

func (lc *lightsController) nextSerial() int {
	lc.choices++
	return lc.choices
}

// readAll reads every light now.
func (lc *lightsController) readAll() {
	for _, l := range lc.lights {
		l.read()
	}
}

// setRefreshing starts or stops the refresh timer.
func (lc *lightsController) setRefreshing(on bool) {
	if on == (lc.stopRefresh != nil) {
		return
	}
	if !on {
		lc.stopRefresh()
		lc.stopRefresh = nil
		return
	}
	stop := make(chan struct{})
	lc.stopRefresh = func() { close(stop) }
	go func() {
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				lc.update(func() { lc.refresh(stop) })
			}
		}
	}()
}

// refresh reads the lights for the timer that stop ends. The timer may have
// ended after it asked for this.
func (lc *lightsController) refresh(stop <-chan struct{}) {
	select {
	case <-stop:
	default:
		for _, l := range lc.lights {
			l.poll()
		}
	}
}

// all returns the group of every light.
func (lc *lightsController) all() lightGroup { return lightGroup{lc, lc.lights} }

// only returns the group of light i alone.
func (lc *lightsController) only(i int) lightGroup { return lightGroup{lc, lc.lights[i : i+1]} }

// lightGroup is the lights that one set of controls drives. Its methods that
// report something read signals, so a binding can follow them.
type lightGroup struct {
	controller *lightsController
	members    []*light
}

// set sends value to every light of the group that is not unreachable.
func (g lightGroup) set(c lightControl, value int) {
	serial := g.controller.nextSerial()
	for _, l := range g.members {
		l.forget(c)
		if l.link.Peek() != linkUnreachable {
			l.choose(c, choice{value: value, serial: serial})
		}
	}
}

// retry sends what failed again, to the lights it failed on.
func (g lightGroup) retry(c lightControl) {
	serial := g.controller.nextSerial()
	for _, l := range g.members {
		if cmd := l.commands[c].Peek(); cmd.failed.made() && !cmd.pending() {
			l.choose(c, choice{value: cmd.failed.value, serial: serial})
		}
	}
}

// reconnect reads the unreachable lights now. They show as connecting until
// they answer or fail, as a silent light takes long to do.
func (g lightGroup) reconnect() {
	for _, l := range g.members {
		if l.link.Peek() == linkUnreachable {
			l.link.Set(linkConnecting)
			l.read()
		}
	}
}

// shown is what the control c shows, if anything is known to show.
func (g lightGroup) shown(c lightControl) (value int, known bool) {
	var latest choice
	for _, l := range g.members {
		if ch := l.commands[c].Get().latest(); ch.serial > latest.serial {
			latest = ch
		}
	}
	if latest.made() {
		return latest.value, true
	}
	readings := g.readings()
	if len(readings) == 0 {
		return 0, false
	}
	value = readings[0].value(c)
	if c == power {
		for _, r := range readings {
			value = max(value, r.value(c))
		}
	}
	return value, true
}

// readings are the confirmed states that the controls go by: those of the
// connected lights, and that of a light on its own even if it is unreachable.
func (g lightGroup) readings() []reading {
	var rs []reading
	for _, l := range g.members {
		r := l.confirmed.Get()
		if r.known && (len(g.members) == 1 || l.link.Get() == linkConnected) {
			rs = append(rs, r)
		}
	}
	return rs
}

func (g lightGroup) isOn() bool {
	value, _ := g.shown(power)
	return value != 0
}

// mixed reports whether the connected lights differ in c, while nothing chosen
// for it is on its way.
func (g lightGroup) mixed(c lightControl) bool {
	if c == power || c == identify || g.pending(c) {
		return false
	}
	readings := g.readings()
	return slices.ContainsFunc(readings, func(r reading) bool { return r.value(c) != readings[0].value(c) })
}

func (g lightGroup) pending(c lightControl) bool {
	return slices.ContainsFunc(g.members, func(l *light) bool { return l.commands[c].Get().pending() })
}

func (g lightGroup) enabled(c lightControl) bool {
	if g.count(linkConnected) == 0 {
		return false
	}
	return c == power || c == identify || g.isOn()
}

// problem says what went wrong with c, a line for each light it failed on.
func (g lightGroup) problem(c lightControl) string {
	var lines []string
	for _, l := range g.members {
		cmd := l.commands[c].Get()
		if !cmd.failed.made() {
			continue
		}
		line := cmd.problem
		if len(g.members) > 1 {
			line = l.label + ": " + line
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (g lightGroup) count(k link) int {
	n := 0
	for _, l := range g.members {
		if l.link.Get() == k {
			n++
		}
	}
	return n
}

func (g lightGroup) unreachable() bool { return g.count(linkUnreachable) > 0 }

// status is the group's link state in words, naming lights only where they
// differ.
func (g lightGroup) status() string {
	switch len(g.members) {
	case g.count(linkConnected):
		return "Connected"
	case g.count(linkConnecting):
		return "Connecting…"
	case g.count(linkUnreachable):
		return "Unreachable"
	}
	var parts []string
	if g.count(linkConnected) > 0 {
		parts = append(parts, "Connected")
	}
	for _, l := range g.members {
		if l.link.Get() != linkConnecting {
			continue
		}
		verb := "connecting"
		if len(parts) == 0 {
			verb = "Connecting"
		}
		parts = append(parts, verb+" to "+l.label+"…")
	}
	for _, l := range g.members {
		if l.link.Get() == linkUnreachable {
			parts = append(parts, l.label+" unreachable")
		}
	}
	return strings.Join(parts, ", ")
}
