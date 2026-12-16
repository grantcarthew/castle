//go:build live

package elgato

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const writeVar = "CASTLE_LIVE_WRITE"

// lightAddresses are the lights under test, from CASTLE_LIVE_LIGHTS.
func lightAddresses(t *testing.T) []string {
	t.Helper()
	const name = "CASTLE_LIVE_LIGHTS"
	addresses := strings.FieldsFunc(os.Getenv(name), func(r rune) bool { return r == ',' })
	if len(addresses) == 0 {
		t.Skip(name + " lists no light addresses")
	}
	return addresses
}

func TestLiveRead(t *testing.T) {
	for _, address := range lightAddresses(t) {
		t.Run(address, func(t *testing.T) {
			start := time.Now()
			st, err := New(address).State(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%+v in %v", st, time.Since(start))
		})
	}
}

// TestLiveWrite turns each light off, changes it while it is off, and puts it
// back as it was.
func TestLiveWrite(t *testing.T) {
	if os.Getenv(writeVar) != "1" {
		t.Skip(writeVar + " is not 1")
	}
	for _, address := range lightAddresses(t) {
		t.Run(address, func(t *testing.T) {
			ctx := context.Background()
			c := New(address)
			before, err := c.State(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				ch := Change{On: &before.On, Brightness: &before.Brightness, Mireds: &before.Mireds}
				if got, err := c.Set(ctx, ch); err != nil || got != before {
					t.Errorf("not put back as it was: %+v, want %+v, error %v", got, before, err)
				}
			}()

			want := before
			want.On = false
			check := func(what string, ch Change) {
				t.Helper()
				if got, err := c.Set(ctx, ch); err != nil || got != want {
					t.Errorf("%s: %+v, want %+v, error %v", what, got, want, err)
				}
			}
			check("off", Change{On: &want.On})
			want.Brightness = 20
			if before.Brightness == want.Brightness {
				want.Brightness = 30
			}
			check("brightness while off", Change{Brightness: &want.Brightness})
			want.Mireds = 200
			if before.Mireds == want.Mireds {
				want.Mireds = 250
			}
			check("warmth while off", Change{Mireds: &want.Mireds})
		})
	}
}
