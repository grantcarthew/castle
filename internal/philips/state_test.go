package philips

import (
	"encoding/json"
	"errors"
	"maps"
	"testing"
	"time"
)

func TestChanges(t *testing.T) {
	speed := func(mode, level int) map[string]int {
		return map[string]int{"D03102": 1, "D0310A": 1, "D0310C": mode, "D0310D": level}
	}
	tests := []struct {
		name string
		ch   Change
		want map[string]int
	}{
		{"on", SetPower(true), map[string]int{"D03102": 1}},
		{"off", SetPower(false), map[string]int{"D03102": 0}},
		{"speed 1", SetMode(Speed1), speed(1, 1)},
		{"speed 2", SetMode(Speed2), speed(2, 2)},
		{"speed 3", SetMode(Speed3), speed(3, 3)},
		{"natural", SetMode(Natural), speed(-126, 1)},
		{"sleep", SetMode(Sleep), speed(17, 2)},
		{"rotation on", SetRotation(true), map[string]int{"D0320F": 17242}},
		{"rotation off", SetRotation(false), map[string]int{"D0320F": 0}},
		{"beep on", SetBeep(true), map[string]int{"D03130": 100}},
		{"beep off", SetBeep(false), map[string]int{"D03130": 0}},
		{"timer off", SetTimer(0), map[string]int{"D03110": 0}},
		{"1 hour", SetTimer(1), map[string]int{"D03110": 2}},
		{"12 hours", SetTimer(12), map[string]int{"D03110": 13}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.ch.check(); err != nil {
				t.Error(err)
			}
			text, err := tc.ch.encode()
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				State struct{ Desired map[string]any }
			}
			if err := json.Unmarshal(text, &doc); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{"CommandType": "app", "DeviceId": "", "EnduserId": ""}
			for key, value := range tc.want {
				want[key] = float64(value)
			}
			if !maps.Equal(doc.State.Desired, want) {
				t.Errorf("writes %v, want %v", doc.State.Desired, want)
			}
		})
	}
}

// notAllowed are changes the fan must never be sent.
func notAllowed() map[string]Change {
	raw := func(key string, value int) Change {
		return Change{values: map[string]int{key: value}}
	}
	return map[string]Change{
		"no value":                 {},
		"unknown key":              raw("D0313B", 20),
		"backlight key":            raw("D03105", 0),
		"one bad key of two":       {values: map[string]int{"D03102": 1, "D03105": 0}},
		"power 2":                  raw("D03102", 2),
		"second mode key 0":        raw("D0310A", 0),
		"speed level 4":            raw("D0310D", 4),
		"reported rotation":        raw("D0320F", 23040),
		"beep 1":                   raw("D03130", 1),
		"timer 1":                  raw("D03110", 1),
		"mode 4":                   SetMode(4),
		"mode 0":                   SetMode(0),
		"a timer of 13 hours":      SetTimer(13),
		"a timer of minus 1 hours": SetTimer(-1),
	}
}

func TestNotAllowed(t *testing.T) {
	for name, ch := range notAllowed() {
		if err := ch.check(); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s: error %v, want ErrNotAllowed", name, err)
		}
	}
}

func TestParseState(t *testing.T) {
	const rest = `"D0310C":17,"D0320F":23040,"D03130":0,"D03110":3,"D03211":118`
	tests := []struct {
		name, text string
		want       State
		unreadable bool
	}{
		{
			name: "asleep, rotating, timer set",
			text: `{"state":{"reported":{"D03102":1,` + rest + `}}}`,
			want: State{On: true, Mode: Sleep, Rotating: true, TimerHours: 2, TimerLeft: 118 * time.Minute},
		},
		{name: "no power", text: `{"state":{"reported":{` + rest + `}}}`, unreadable: true},
		{name: "wrong type", text: `{"state":{"reported":{"D03102":"1",` + rest + `}}}`, unreadable: true},
		{name: "not JSON", text: "hello", unreadable: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := encrypt(1, []byte(tc.text))
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseState(payload)
			if got != tc.want || errors.Is(err, ErrUnreadable) != tc.unreadable {
				t.Errorf("got %+v, error %v, want %+v", got, err, tc.want)
			}
		})
	}
}
