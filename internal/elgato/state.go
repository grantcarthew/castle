package elgato

import (
	"encoding/json"
	"fmt"
	"math"
)

// The brightness castle offers, in percent. The light takes 0 and 1 too, but
// looks off at them while it says it is on.
const (
	MinBrightness = 2
	MaxBrightness = 100
)

// The colour temperatures the light is documented to take, in mireds.
const (
	minMireds = 143
	maxMireds = 344
)

// State is what a light reports.
type State struct {
	On bool
	// Brightness is in percent.
	Brightness int
	// Mireds is the colour temperature, higher being warmer.
	Mireds int
}

// Change is what to set on a light. It leaves alone what is nil.
type Change struct {
	On         *bool
	Brightness *int
	Mireds     *int
}

// light is a light as the API writes it.
type light struct {
	On          *int `json:"on,omitempty"`
	Brightness  *int `json:"brightness,omitempty"`
	Temperature *int `json:"temperature,omitempty"`
}

// message is the body of the API's requests and replies about lights.
type message[T any] struct {
	NumberOfLights int `json:"numberOfLights"`
	Lights         []T `json:"lights"`
}

// MarshalJSON writes the change as the API has it.
func (ch Change) MarshalJSON() ([]byte, error) {
	l := light{Brightness: ch.Brightness, Temperature: ch.Mireds}
	if ch.On != nil {
		on := 0
		if *ch.On {
			on = 1
		}
		l.On = &on
	}
	return json.Marshal(l)
}

func parseState(reply []byte) (State, error) {
	var m message[light]
	if err := json.Unmarshal(reply, &m); err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if len(m.Lights) != 1 {
		return State{}, fmt.Errorf("%w: %d lights, not 1", ErrUnreadable, len(m.Lights))
	}
	l := m.Lights[0]
	if l.On == nil || l.Brightness == nil || l.Temperature == nil || *l.Temperature <= 0 {
		return State{}, fmt.Errorf("%w: incomplete state", ErrUnreadable)
	}
	return State{On: *l.On != 0, Brightness: *l.Brightness, Mireds: *l.Temperature}, nil
}

// MiredsFromKelvin converts a colour temperature to the nearest the light is
// documented to take.
func MiredsFromKelvin(kelvin int) int {
	return min(max(reciprocal(kelvin), minMireds), maxMireds)
}

// KelvinFromMireds converts a colour temperature the light reported.
func KelvinFromMireds(mireds int) int { return reciprocal(mireds) }

func reciprocal(n int) int { return int(math.Round(1e6 / float64(n))) }
