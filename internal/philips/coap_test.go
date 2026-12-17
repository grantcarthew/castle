package philips

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(text, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The expected bytes were made with aiocoap 0.4.17, which aioairctrl uses.
func TestEncodeMatchesAiocoap(t *testing.T) {
	const token = "\xa1\xb2\xc3\xd4"
	tests := []struct {
		name string
		m    message
		want string
	}{
		{
			"sync",
			message{code: codePost, id: 0x1234, token: token, path: []string{"sys", "dev", "sync"}, payload: []byte("0A1B2C3D")},
			"54021234a1b2c3d4b3737973036465760473796e63ff3041314232433344",
		},
		{
			"status",
			message{code: codeGet, id: 0x1234, token: token, observe: true, path: []string{"sys", "dev", "status"}},
			"54011234a1b2c3d460537379730364657606737461747573",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hex.EncodeToString(tc.m.encode()); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name, datagram string
		token, payload string
		malformed      bool
	}{
		{name: "no token, options or payload", datagram: "50 45 0001"},
		{name: "observe, max-age and payload", datagram: "53 45 0001 616263 61 04 81 3c ff 6869", token: "abc", payload: "hi"},
		{name: "one-byte extensions", datagram: "50 45 0001 dd 01 02 000000000000000000000000000000 ff 6869", payload: "hi"},
		{name: "two-byte extensions", datagram: "50 45 0001 e1 0001 00 ff 6869", payload: "hi"},
		{name: "empty datagram", datagram: "", malformed: true},
		{name: "short header", datagram: "50 45 00", malformed: true},
		{name: "wrong version", datagram: "90 45 0001", malformed: true},
		{name: "token too long", datagram: "59 45 0001 000000000000000000", malformed: true},
		{name: "token cut short", datagram: "54 45 0001 616263", malformed: true},
		{name: "marker without payload", datagram: "50 45 0001 ff", malformed: true},
		{name: "option cut short", datagram: "50 45 0001 62 00", malformed: true},
		{name: "extension cut short", datagram: "50 45 0001 e0 00", malformed: true},
		{name: "reserved delta", datagram: "50 45 0001 f0", malformed: true},
		{name: "reserved length", datagram: "50 45 0001 0f", malformed: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := decode(unhex(t, tc.datagram))
			if errors.Is(err, errMalformed) != tc.malformed {
				t.Fatalf("error %v", err)
			}
			if m.token != tc.token || string(m.payload) != tc.payload {
				t.Errorf("token %q, payload %q, want %q and %q", m.token, m.payload, tc.token, tc.payload)
			}
		})
	}
}
