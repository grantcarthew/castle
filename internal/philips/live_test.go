//go:build live

package philips

import (
	"context"
	"os"
	"testing"
	"time"
)

const (
	writeVar = "CASTLE_LIVE_WRITE"
	// livePort is castle's own. Any other leaves one more subscription on the
	// fan, which cannot be cancelled.
	livePort = 25683
	// pushWait is how long the fan gets to send its state after a write before
	// it is asked for it.
	pushWait = 5 * time.Second
)

// openLive opens the fan under test, from CASTLE_LIVE_FAN. The channel gives the
// states it sends unasked.
func openLive(t *testing.T) (*Client, <-chan Reading) {
	t.Helper()
	const name = "CASTLE_LIVE_FAN"
	address := os.Getenv(name)
	if address == "" {
		t.Skip(name + " is not set")
	}
	pushes := make(chan Reading, 100)
	c, err := Open(address, livePort, func(r Reading, err error) {
		t.Logf("pushed: %+v, error %v", r.State, err)
		if err == nil {
			pushes <- r
		}
	})
	if err != nil {
		t.Fatalf("%v (is castle running?)", err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c, pushes
}

func liveRead(t *testing.T, c *Client) (Reading, error) {
	t.Helper()
	start := time.Now()
	r, err := c.Status(context.Background())
	t.Logf("status %+v, error %v, in %v", r.State, err, time.Since(start))
	return r, err
}

func TestLiveRead(t *testing.T) {
	c, _ := openLive(t)
	start := time.Now()
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Logf("handshake in %v", time.Since(start))
	if _, err := liveRead(t, c); err != nil {
		t.Error(err)
	}
}

// confirmLive waits for a state from after replied that has the power and mode
// of want. The fan leaves many reads unanswered, so a push serves as well.
func confirmLive(t *testing.T, c *Client, pushes <-chan Reading, replied time.Time, want State) {
	t.Helper()
	matches := func(st State) bool { return st.On == want.On && st.Mode == want.Mode }
	timeout := time.After(pushWait)
	for {
		select {
		case r := <-pushes:
			if r.Received.After(replied) && matches(r.State) {
				t.Logf("confirmed by a push %v after the reply", r.Received.Sub(replied))
				return
			}
			continue
		case <-timeout:
		}
		break
	}
	r, err := liveRead(t, c)
	if err != nil || !r.Requested.After(replied) || !matches(r.State) {
		t.Errorf("not confirmed: %+v, error %v, want power %v and mode %d", r.State, err, want.On, want.Mode)
		return
	}
	t.Log("confirmed by a read")
}

// TestLiveWrite changes the fan's speed, and puts its mode and power back.
func TestLiveWrite(t *testing.T) {
	if os.Getenv(writeVar) != "1" {
		t.Skip(writeVar + " is not 1")
	}
	c, pushes := openLive(t)
	before, err := liveRead(t, c)
	if err != nil {
		t.Fatalf("nothing written, as there is no state to put back: %v", err)
	}
	restore := []Change{SetMode(before.State.Mode)}
	if !before.State.On {
		restore = append(restore, SetPower(false))
	}
	for _, ch := range restore {
		if err := ch.check(); err != nil {
			t.Fatalf("nothing written, as the state cannot be put back: %v", err)
		}
	}

	write := func(want State, changes ...Change) {
		t.Helper()
		var replied time.Time
		for _, ch := range changes {
			out := <-c.Write(ch)
			if out.Err != nil {
				t.Errorf("writing %v: %v", ch.values, out.Err)
				return
			}
			replied = out.Replied
		}
		confirmLive(t, c, pushes, replied, want)
	}
	defer write(before.State, restore...)

	mode := Speed1
	if before.State.Mode == mode {
		mode = Speed2
	}
	write(State{On: true, Mode: mode}, SetMode(mode))
}
