package philips

import (
	"encoding/json"
	"fmt"
	"time"
)

// Mode is how the fan blows.
type Mode int

// The modes, by the value the fan has for each.
const (
	Speed1  Mode = 1
	Speed2  Mode = 2
	Speed3  Mode = 3
	Natural Mode = -126
	Sleep   Mode = 17
)

// The keys castle writes. Writing any other has put the fan out of step with
// itself before, so do not add one that is not tested.
const (
	keyPower    = "D03102"
	keyModeOn   = "D0310A"
	keyMode     = "D0310C"
	keySpeed    = "D0310D"
	keyRotation = "D0320F"
	keyBeep     = "D03130"
	keyTimer    = "D03110"
)

const (
	// rotationOn is the value to write. The fan reports another, which it
	// ignores when written.
	rotationOn    = 17242
	beepOn        = 100
	maxTimerHours = 12
)

// State is what the fan reports.
type State struct {
	On bool
	// Mode may be one that has no name here.
	Mode     Mode
	Rotating bool
	Beep     bool
	// TimerHours is what the timer was set to, or 0 for off.
	TimerHours int
	// TimerLeft is in whole minutes.
	TimerLeft time.Duration
}

// Reading is a state and when it was come by.
type Reading struct {
	State State
	// Requested is when the first request of the read was sent, or zero for a
	// state the fan sent unasked. A reading can speak against a write only if
	// this is after the write's Outcome.Replied.
	Requested time.Time
	Received  time.Time
}

// parseState reads the encrypted payload of a status message.
func parseState(payload []byte) (State, error) {
	text, err := decrypt(payload)
	if err != nil {
		return State{}, err
	}
	var doc struct {
		State struct {
			Reported struct {
				Power     *int `json:"D03102"`
				Mode      *int `json:"D0310C"`
				Rotation  *int `json:"D0320F"`
				Beep      *int `json:"D03130"`
				Timer     *int `json:"D03110"`
				TimerLeft *int `json:"D03211"`
			} `json:"reported"`
		} `json:"state"`
	}
	if err := json.Unmarshal(text, &doc); err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	r := doc.State.Reported
	for _, v := range []*int{r.Power, r.Mode, r.Rotation, r.Beep, r.Timer, r.TimerLeft} {
		if v == nil {
			return State{}, fmt.Errorf("%w: incomplete state", ErrUnreadable)
		}
	}
	return State{
		On:         *r.Power != 0,
		Mode:       Mode(*r.Mode),
		Rotating:   *r.Rotation != 0,
		Beep:       *r.Beep != 0,
		TimerHours: max(*r.Timer-1, 0),
		TimerLeft:  time.Duration(*r.TimerLeft) * time.Minute,
	}, nil
}

// control is one of the things the fan can be told.
type control int

const (
	power control = iota
	mode
	rotation
	beep
	timer
)

// Change is a new setting for one control. Make one with a Set function.
type Change struct {
	control control
	values  map[string]int
}

// SetPower turns the fan on, in the mode it was last in, or off.
func SetPower(on bool) Change {
	return Change{power, map[string]int{keyPower: choose(on, 1)}}
}

// SetMode changes the mode, and turns the fan on.
func SetMode(m Mode) Change {
	speed := int(m)
	switch m {
	case Natural:
		speed = 1
	case Sleep:
		speed = 2
	}
	return Change{mode, map[string]int{keyPower: 1, keyModeOn: 1, keyMode: int(m), keySpeed: speed}}
}

// SetRotation starts or stops the fan turning from side to side.
func SetRotation(on bool) Change {
	return Change{rotation, map[string]int{keyRotation: choose(on, rotationOn)}}
}

// SetBeep turns the sound of the fan's buttons on or off.
func SetBeep(on bool) Change {
	return Change{beep, map[string]int{keyBeep: choose(on, beepOn)}}
}

// SetTimer makes the fan turn off after 1 to 12 hours, or never for 0.
func SetTimer(hours int) Change {
	value := hours
	if hours > 0 {
		value++
	}
	return Change{timer, map[string]int{keyTimer: value}}
}

func choose(on bool, value int) int {
	if on {
		return value
	}
	return 0
}

// check returns an error unless every value is tested to be safe.
func (ch Change) check() error {
	if len(ch.values) == 0 {
		return fmt.Errorf("%w: no value", ErrNotAllowed)
	}
	for key, value := range ch.values {
		if !allowed(key, value) {
			return fmt.Errorf("%w: %s = %d", ErrNotAllowed, key, value)
		}
	}
	return nil
}

func allowed(key string, value int) bool {
	switch key {
	case keyPower:
		return value == 0 || value == 1
	case keyModeOn:
		return value == 1
	case keyMode:
		switch Mode(value) {
		case Speed1, Speed2, Speed3, Natural, Sleep:
			return true
		}
	case keySpeed:
		return value >= 1 && value <= 3
	case keyRotation:
		return value == 0 || value == rotationOn
	case keyBeep:
		return value == 0 || value == beepOn
	case keyTimer:
		return value == 0 || value >= 2 && value <= maxTimerHours+1
	}
	return false
}

// encode writes the change as the fan takes it, before encryption.
func (ch Change) encode() ([]byte, error) {
	desired := map[string]any{"CommandType": "app", "DeviceId": "", "EnduserId": ""}
	for key, value := range ch.values {
		desired[key] = value
	}
	text, err := json.Marshal(map[string]any{"state": map[string]any{"desired": desired}})
	if err != nil {
		return nil, fmt.Errorf("encoding the change: %w", err)
	}
	return text, nil
}
