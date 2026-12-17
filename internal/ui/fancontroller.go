package ui

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/config"
	"github.com/grantcarthew/castle/internal/philips"
)

const (
	// confirmWait is how long the states the fan sends unasked have to confirm
	// what was written, before its state is read.
	confirmWait = 5 * time.Second
	// nudgeWait is how long the fan gets to send its state after the beep is
	// changed for that, before it is changed back. It took up to 0.32 s.
	nudgeWait = time.Second
	// recheckInterval is how often a fan that does not answer is tried again
	// while the window is focused.
	recheckInterval = 60 * time.Second
)

// FanClient talks to the fan. Check and Status block; Write does not.
type FanClient interface {
	Check(context.Context) error
	Status(context.Context) (philips.Reading, error)
	Write(philips.Change) <-chan philips.Outcome
}

// OpenFan makes the client of the fan at address, which sends from localPort.
// It must not block. The client calls pushed, on any goroutine, with what the
// fan sends unasked.
type OpenFan func(address string, localPort int, pushed func(philips.Reading, error)) (FanClient, error)

// fanLink is whether the fan answers.
type fanLink int

const (
	fanConnecting fanLink = iota
	fanConnected
	// fanSilent is a fan that answers, but did not report its state when last
	// asked.
	fanSilent
	fanUnreachable
	// fanUnopened is a client that could not be opened.
	fanUnopened
)

// fanControl is one of the things the fan can be told.
type fanControl int

const (
	fanPower fanControl = iota
	fanMode
	fanRotation
	fanTimer
	fanBeep
	fanControls
)

// fanPhase is how far a command has come.
type fanPhase int

const (
	fanIdle fanPhase = iota
	// fanSending is a command that is queued or on its way.
	fanSending
	// fanReplied is a command the fan replied to, which no reading has settled.
	fanReplied
	// fanUnconfirmed is the same once the fan was asked for its state in vain.
	fanUnconfirmed
	fanFailed
)

// fanCommand is what the user last chose for one control, until it is settled.
// The zero command is none.
type fanCommand struct {
	phase fanPhase
	// value is 0 or 1 for a switch, the philips.Mode for the mode and hours for
	// the timer.
	value int
	// serial tells the command from earlier ones for the same control.
	serial int
	// turnsOn is set for a mode that decides the power too.
	turnsOn bool
	// replied is when the fan replied to the write.
	replied time.Time
	problem string
}

// active reports whether the control shows the chosen value.
func (cmd fanCommand) active() bool { return cmd.phase != fanIdle && cmd.phase != fanFailed }

// fanReading is what the fan last reported, if that is known.
type fanReading struct {
	known bool
	philips.Reading
}

// nudge is a change of the beep that is to be undone, made because the fan
// sends its state when something changes but often ignores a status read.
type nudge struct {
	// serial is that of the first command, and back the value to return to.
	serial, back int
}

// statusRead is a status read that is running.
type statusRead struct{ asked time.Time }

// fanController drives the fan. Use it on the main thread only.
type fanController struct {
	config config.Fan
	open   OpenFan
	// client is nil until it could be opened.
	client FanClient
	// update runs a function on the main thread.
	update func(func())

	link *ui.Signal[fanLink]
	// openProblem is why the client could not be opened.
	openProblem *ui.Signal[string]
	confirmed   *ui.Signal[fanReading]
	commands    [fanControls]*ui.Signal[fanCommand]
	// minutesLeft is what the timer has left, or -1 if none is known to run.
	minutesLeft *ui.Signal[int]

	focused bool
	choices int
	// writing counts the writes that have not ended.
	writing int
	// reading is the latest status read, nil once it has ended.
	reading *ui.Signal[*statusRead]
	// nudging is nil unless the beep is to be put back.
	nudging  *ui.Signal[*nudge]
	checking bool
	// lostAt is when the fan last failed to answer.
	lostAt time.Time

	confirm, recheck, countdown, undo alarm
}

func newFanController(cfg config.Fan, open OpenFan, update func(func())) *fanController {
	fc := &fanController{
		config:      cfg,
		open:        open,
		update:      update,
		link:        ui.NewSignal(fanConnecting),
		openProblem: ui.NewSignal(""),
		confirmed:   ui.NewSignal(fanReading{}),
		minutesLeft: ui.NewSignal(-1),
		reading:     ui.NewSignal[*statusRead](nil),
		nudging:     ui.NewSignal[*nudge](nil),
		confirm:     alarm{update: update},
		recheck:     alarm{update: update},
		countdown:   alarm{update: update},
		undo:        alarm{update: update},
	}
	for c := range fc.commands {
		fc.commands[c] = ui.NewSignal(fanCommand{})
	}
	return fc
}

// connect opens the client if need be and finds out whether the fan answers.
func (fc *fanController) connect() {
	if fc.client == nil {
		client, err := fc.open(fc.config.Address, fc.config.LocalPort, fc.pushed)
		if err != nil {
			log.Printf("fan: %v", err)
			fc.openProblem.Set(err.Error())
			fc.setLink(fanUnopened)
			return
		}
		fc.client = client
	}
	fc.setLink(fanConnecting)
	fc.check()
}

// refresh gets the fan's state by changing the beep and changing it back. It
// looks for a fan that did not answer instead, which is read once it does.
func (fc *fanController) refresh() {
	switch fc.link.Peek() {
	case fanUnreachable, fanUnopened:
		fc.connect()
	case fanConnected, fanSilent:
		if fc.nudging.Peek() == nil {
			fc.nudge()
		}
	}
}

// nudge changes the beep. One that is not known is taken to be on, as it is
// unless someone turned it off or the fan is in Sleep.
func (fc *fanController) nudge() {
	back := 1
	if v, known := fc.shown(fanBeep); known {
		back = v
	}
	fc.send(fanBeep, 1-back)
	fc.nudging.Set(&nudge{serial: fc.choices, back: back})
}

// endNudge puts the beep back once the first change is settled. Two changes in
// quick succession could look like none to the fan.
func (fc *fanController) endNudge() {
	n := fc.nudging.Peek()
	if n == nil {
		return
	}
	cmd := fc.commands[fanBeep].Peek()
	if cmd.serial == n.serial && (cmd.phase == fanSending || cmd.phase == fanReplied) {
		return
	}
	fc.putBack()
}

func (fc *fanController) putBack() {
	n := fc.nudging.Peek()
	if n == nil {
		return
	}
	fc.dropNudge()
	if fc.reachable() {
		fc.send(fanBeep, n.back)
		return
	}
	// Retry then sends the value to go back to.
	fc.commands[fanBeep].Set(fanCommand{phase: fanFailed, value: n.back, problem: "The beep was not put back"})
}

// dropNudge leaves the beep to whatever took the nudge's place.
func (fc *fanController) dropNudge() {
	fc.undo.clear()
	fc.nudging.Set(nil)
}

func (fc *fanController) setFocused(focused bool) {
	fc.focused = focused
	fc.scheduleRecheck()
}

func (fc *fanController) setLink(l fanLink) {
	fc.link.Set(l)
	fc.scheduleRecheck()
}

func (fc *fanController) scheduleRecheck() {
	if !fc.focused || fc.link.Peek() != fanUnreachable {
		fc.recheck.clear()
		return
	}
	fc.recheck.set(max(0, recheckInterval-time.Since(fc.lostAt)), fc.check)
}

// check makes a handshake, unless one is being made.
func (fc *fanController) check() {
	if fc.checking {
		return
	}
	fc.checking = true
	client := fc.client
	go func() {
		err := client.Check(context.Background())
		fc.update(func() {
			fc.checking = false
			if err != nil {
				fc.lost(err)
				return
			}
			fc.answered()
		})
	}()
}

// answered takes in that the fan answers. One that did not before is read.
func (fc *fanController) answered() {
	if !fc.reachable() {
		fc.setLink(fanConnected)
		fc.read()
	}
}

// lost marks the fan unreachable. Writes on their way end by themselves.
func (fc *fanController) lost(err error) {
	if fc.link.Peek() != fanUnreachable {
		log.Printf("fan is unreachable: %v", err)
	}
	fc.lostAt = time.Now()
	fc.setLink(fanUnreachable)
	fc.setConfirmed(fanReading{})
	fc.giveUpConfirming(fc.lostAt)
	fc.endNudge()
}

// read asks for the fan's state. Every read makes the fan send its state
// unasked for some minutes, so do not call this on a timer.
func (fc *fanController) read() {
	rd := &statusRead{asked: time.Now()}
	fc.reading.Set(rd)
	client := fc.client
	go func() {
		r, err := client.Status(context.Background())
		fc.update(func() { fc.readDone(rd, r, err) })
	}()
}

func (fc *fanController) readDone(rd *statusRead, r philips.Reading, err error) {
	latest := fc.reading.Peek() == rd
	if latest {
		fc.reading.Set(nil)
	}
	switch {
	case err == nil:
		fc.take(r)
	case errors.Is(err, philips.ErrUnreachable):
		fc.lost(err)
	case latest:
		// An earlier read's silence says nothing: the later one decides.
		log.Printf("fan: %v", err)
		// What the fan last reported still shows: it is the best guess, and the
		// fan is often silent.
		fc.setLink(fanSilent)
		fc.giveUpConfirming(rd.asked)
	}
}

// pushed takes what the fan sent unasked, on any goroutine.
func (fc *fanController) pushed(r philips.Reading, err error) {
	if err != nil {
		return
	}
	fc.update(func() {
		fc.answered()
		fc.take(r)
	})
}

// take takes in a state the fan reported.
func (fc *fanController) take(r philips.Reading) {
	fc.setLink(fanConnected)
	// A read's result and a push can come here in the other order.
	if !r.Received.Before(fc.confirmed.Peek().Received) {
		fc.setConfirmed(fanReading{known: true, Reading: r})
	}
	for c := range fanControls {
		fc.settle(c, r)
	}
	fc.endNudge()
}

func (fc *fanController) setConfirmed(r fanReading) {
	fc.confirmed.Set(r)
	fc.countDown()
}

// countDown sets the minutes left, and again after each minute.
func (fc *fanController) countDown() {
	fc.countdown.clear()
	r := fc.confirmed.Peek()
	if !r.known || r.State.TimerHours == 0 || r.State.TimerLeft <= 0 {
		fc.minutesLeft.Set(-1)
		return
	}
	// Round strips the monotonic clock, which stands still while the computer is
	// suspended. The wall clock can be set back.
	passed := max(0, time.Since(r.Received.Round(0)))
	left := max(0, r.State.TimerLeft-passed.Truncate(time.Minute))
	fc.minutesLeft.Set(int(left / time.Minute))
	if left > 0 {
		fc.countdown.set(time.Minute-passed%time.Minute, fc.countDown)
	}
}

// set sends value for c, as the user chose.
func (fc *fanController) set(c fanControl, value int) {
	// An open list of options can still be used after its select is disabled.
	if !fc.enabled(c) {
		return
	}
	// Sleep silences the beep.
	if c == fanBeep || c == fanMode && philips.Mode(value) == philips.Sleep {
		fc.dropNudge()
	}
	fc.send(c, value)
}

func (fc *fanController) send(c fanControl, value int) {
	switch c {
	case fanPower:
		fc.commands[fanMode].Update(func(cmd fanCommand) fanCommand {
			cmd.turnsOn = false
			return cmd
		})
	case fanMode:
		// A mode turns the fan on and can change the beep.
		fc.commands[fanPower].Set(fanCommand{})
		fc.commands[fanBeep].Set(fanCommand{})
	}
	fc.choices++
	serial := fc.choices
	fc.commands[c].Set(fanCommand{phase: fanSending, value: value, serial: serial, turnsOn: c == fanMode})

	fc.confirm.clear()
	fc.writing++
	outcome := fc.client.Write(fanChange(c, value))
	go func() {
		out := <-outcome
		fc.update(func() { fc.written(c, serial, out) })
	}()
}

// retry sends what failed again.
func (fc *fanController) retry(c fanControl) {
	if cmd := fc.commands[c].Peek(); cmd.phase == fanFailed {
		fc.set(c, cmd.value)
	}
}

// written ends the write of the command with serial. A later choice may have
// taken that command's place.
func (fc *fanController) written(c fanControl, serial int, out philips.Outcome) {
	fc.writing--
	cmd := fc.commands[c].Peek()
	current := cmd.serial == serial
	switch {
	case out.Err == nil:
		fc.answered()
		if current {
			cmd.phase, cmd.replied = fanReplied, out.Replied
			fc.commands[c].Set(cmd)
			if n := fc.nudging.Peek(); n != nil && n.serial == serial {
				fc.undo.set(nudgeWait, fc.putBack)
			}
			// What the write brought about can be known before its reply is.
			if r := fc.confirmed.Peek(); r.known {
				fc.settle(c, r.Reading)
			}
		}
	case errors.Is(out.Err, philips.ErrReplaced):
	default:
		log.Printf("fan: %v", out.Err)
		if current {
			cmd.phase, cmd.problem = fanFailed, fanProblem(out.Err)
			fc.commands[c].Set(cmd)
		}
		if errors.Is(out.Err, philips.ErrUnreachable) {
			fc.lost(out.Err)
		}
	}
	fc.endNudge()
	if fc.writing == 0 {
		fc.confirm.set(confirmWait, fc.confirmByReading)
	}
}

// confirmByReading reads the fan if a command waits for what no running read
// will settle.
func (fc *fanController) confirmByReading() {
	reading := fc.reading.Peek()
	for _, sig := range fc.commands {
		cmd := sig.Peek()
		if cmd.phase == fanReplied && (reading == nil || cmd.replied.After(reading.asked)) {
			fc.read()
			return
		}
	}
}

// giveUpConfirming marks the commands the fan replied to before asked as
// unconfirmed.
func (fc *fanController) giveUpConfirming(asked time.Time) {
	for _, sig := range fc.commands {
		if cmd := sig.Peek(); cmd.phase == fanReplied && !cmd.replied.After(asked) {
			cmd.phase = fanUnconfirmed
			sig.Set(cmd)
		}
	}
}

// settle ends the command for c if r shows how it went.
func (fc *fanController) settle(c fanControl, r philips.Reading) {
	cmd := fc.commands[c].Peek()
	waits := cmd.phase == fanReplied || cmd.phase == fanUnconfirmed
	switch {
	case waits && !r.Received.After(cmd.replied):
	case (waits || cmd.phase == fanFailed) && cmd.agrees(c, r.State):
		fc.commands[c].Set(fanCommand{})
	case waits && r.Requested.After(cmd.replied):
		cmd.phase, cmd.problem = fanFailed, "The fan did not take the change"
		fc.commands[c].Set(cmd)
	}
}

// agrees reports whether st is what the command asked for.
func (cmd fanCommand) agrees(c fanControl, st philips.State) bool {
	// Just after a mode change the fan can still report the state from before
	// it, with the same mode but off.
	if cmd.turnsOn && !st.On {
		return false
	}
	return fanValue(c, st) == cmd.value
}

// fanValue is the value of c in st.
func fanValue(c fanControl, st philips.State) int {
	on := false
	switch c {
	case fanMode:
		return int(st.Mode)
	case fanTimer:
		return st.TimerHours
	case fanPower:
		on = st.On
	case fanRotation:
		on = st.Rotating
	case fanBeep:
		on = st.Beep
	}
	if on {
		return 1
	}
	return 0
}

func fanChange(c fanControl, value int) philips.Change {
	switch c {
	case fanPower:
		return philips.SetPower(value != 0)
	case fanMode:
		return philips.SetMode(philips.Mode(value))
	case fanRotation:
		return philips.SetRotation(value != 0)
	case fanTimer:
		return philips.SetTimer(value)
	case fanBeep:
		return philips.SetBeep(value != 0)
	}
	// The client refuses a change of nothing.
	return philips.Change{}
}

// fanProblem says why a write failed in the user's words.
func fanProblem(err error) string {
	switch {
	case errors.Is(err, philips.ErrUnreachable), errors.Is(err, philips.ErrNoReply):
		return "No response"
	case errors.Is(err, philips.ErrRefused):
		return "The fan refused the change"
	case errors.Is(err, philips.ErrUnreadable):
		return "The fan's reply could not be read"
	}
	return "The change could not be sent"
}

// The methods below report what the views show. They read signals, so a
// binding can follow them.

func (fc *fanController) reachable() bool {
	l := fc.link.Get()
	return l == fanConnected || l == fanSilent
}

func (fc *fanController) known() bool { return fc.confirmed.Get().known }

// refreshing reports whether a refresh the user asked for is on its way. The
// read at start-up is not one: it can take most of a minute.
func (fc *fanController) refreshing() bool { return fc.nudging.Get() != nil }

// asking reports whether castle is waiting to hear from the fan. What the fan
// sends unasked during a read serves as well as the read's reply.
func (fc *fanController) asking() bool {
	if fc.link.Get() == fanConnecting || fc.refreshing() {
		return true
	}
	rd := fc.reading.Get()
	return fc.reachable() && rd != nil && !fc.confirmed.Get().Received.After(rd.asked)
}

// enabled reports whether c can be used. What a timer does when it runs out
// while the fan is off is not known, so it cannot be set then. A silent fan may
// have come on since it was last heard from.
func (fc *fanController) enabled(c fanControl) bool {
	r := fc.confirmed.Get()
	return fc.reachable() && (c != fanTimer || !r.known || r.State.On || fc.link.Get() == fanSilent)
}

// shown is what c shows, if there is anything to show.
func (fc *fanController) shown(c fanControl) (value int, known bool) {
	if cmd := fc.commands[c].Get(); cmd.active() {
		return cmd.value, true
	}
	if c == fanPower {
		if cmd := fc.commands[fanMode].Get(); cmd.active() && cmd.turnsOn {
			return 1, true
		}
	}
	r := fc.confirmed.Get()
	if !r.known {
		return 0, false
	}
	return fanValue(c, r.State), true
}

func (fc *fanController) pending(c fanControl) bool {
	phase := fc.commands[c].Get().phase
	return phase == fanSending || phase == fanReplied
}

func (fc *fanController) unconfirmed(c fanControl) bool {
	return fc.commands[c].Get().phase == fanUnconfirmed
}

// problem says what went wrong with c, or "".
func (fc *fanController) problem(c fanControl) string { return fc.commands[c].Get().problem }

func (fc *fanController) status() string {
	if fc.reachable() && fc.asking() {
		return "Connected, reading state…"
	}
	switch fc.link.Get() {
	case fanConnected:
		return "Connected"
	case fanSilent:
		if fc.known() {
			return "Showing last known state"
		}
		return "State unavailable"
	case fanUnreachable:
		return "Unreachable"
	case fanUnopened:
		return fc.openProblem.Get()
	}
	return "Connecting…"
}
