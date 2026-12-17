package philips

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

// brief is how long an attempt lasts that a test lets run out.
const brief = 200 * time.Millisecond

var exampleState = State{On: true, Mode: Natural, Beep: true}

type statusResult struct {
	reading Reading
	err     error
}

func readInBackground(c *Client) <-chan statusResult {
	done := make(chan statusResult, 1)
	go func() {
		r, err := c.Status(context.Background())
		done <- statusResult{r, err}
	}()
	return done
}

func receiveFrom[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(patience):
		t.Fatal("no result in time")
		panic("unreachable")
	}
}

func waits(c *Client) func() bool {
	return func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.next != nil
	}
}

func TestPortInUse(t *testing.T) {
	c := startFan(t).client(patient, 0, nil)
	if _, err := Open("127.0.0.1", localPort(c), nil); !errors.Is(err, ErrPortInUse) {
		t.Errorf("error %v, want ErrPortInUse", err)
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name      string
		silent    int
		wantErr   error
		wantSyncs int
	}{
		{"answers", 0, nil, 1},
		{"drops the first request", 1, nil, 2},
		{"silent", -1, ErrUnreachable, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := startFan(t)
			f.ignore(syncRequest, tc.silent)
			c := f.client(timing{handshake: brief}, 0, nil)
			if err := c.Check(context.Background()); !errors.Is(err, tc.wantErr) {
				t.Errorf("error %v, want %v", err, tc.wantErr)
			}
			if n := len(f.received(syncRequest)); n != tc.wantSyncs {
				t.Errorf("%d handshakes, want %d", n, tc.wantSyncs)
			}
			if n := len(f.received(statusRequest)); n != 0 {
				t.Errorf("%d status requests, want none", n)
			}
		})
	}
}

func TestOpenTiming(t *testing.T) {
	c, err := Open("127.0.0.1", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if want := (timing{handshake: time.Second, status: 15 * time.Second, write: 3 * time.Second}); c.timing != want {
		t.Errorf("waits %+v, want %+v", c.timing, want)
	}
}

func TestReplyAsTimeRunsOut(t *testing.T) {
	c := startFan(t).client(patient, 0, nil)
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(ErrNoReply)
	for range 100 {
		reply := make(chan received, 1)
		reply <- received{message: message{code: 0x45}}
		if _, err := c.await(ctx, statusToken, reply); err != nil {
			t.Fatalf("lost a reply that had come: %v", err)
		}
	}
	if _, err := c.await(ctx, statusToken, make(chan received)); !errors.Is(err, ErrNoReply) {
		t.Errorf("error %v, want ErrNoReply", err)
	}
}

func TestHostName(t *testing.T) {
	f := startFan(t)
	c := f.client(patient, 0, nil)
	c.host, c.fan = "localhost", netip.AddrPort{}
	if err := c.Check(context.Background()); err != nil {
		t.Error(err)
	}
}

func TestCheckCancelled(t *testing.T) {
	f := startFan(t)
	f.ignore(syncRequest, -1)
	c := f.client(patient, 0, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		f.await(syncRequest, 1)
		cancel()
	}()
	if err := c.Check(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnreachable) {
		t.Errorf("error %v, want only context.Canceled", err)
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name                      string
		silentSyncs, silentStatus int
		wantErr                   error
		wantRequests              int
	}{
		{"answers", 0, 0, nil, 1},
		{"drops the first attempt", 0, 1, nil, 2},
		{"silent", 0, -1, ErrStateUnknown, 3},
		{"unreachable", -1, 0, ErrUnreachable, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := startFan(t)
			f.ignore(syncRequest, tc.silentSyncs)
			f.ignore(statusRequest, tc.silentStatus)
			c := f.client(timing{handshake: brief, status: brief, write: patience}, 0, nil)
			before := time.Now()
			r, err := c.Status(context.Background())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error %v, want %v", err, tc.wantErr)
			}
			if n := len(f.received(statusRequest)); n != tc.wantRequests {
				t.Errorf("%d status requests, want %d", n, tc.wantRequests)
			}
			if err != nil {
				if errors.Is(err, ErrStateUnknown) && errors.Is(err, ErrUnreachable) {
					t.Errorf("error %v is both unknown and unreachable", err)
				}
				return
			}
			if r.State != exampleState {
				t.Errorf("state %+v, want %+v", r.State, exampleState)
			}
			if first := f.received(statusRequest)[0]; r.Requested.After(first.at) {
				t.Errorf("requested %v, after the first attempt reached the fan at %v", r.Requested, first.at)
			}
			if r.Requested.Before(before) || r.Received.Before(r.Requested) {
				t.Errorf("requested %v, received %v, asked for %v", r.Requested, r.Received, before)
			}
		})
	}
}

func TestFanLostDuringRead(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, -1)
	c := f.client(timing{handshake: brief, status: brief}, 0, nil)
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.ignore(syncRequest, -1)
	if _, err := c.Status(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Errorf("error %v, want ErrUnreachable", err)
	}
}

func TestWriteWhileStateUnknown(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, -1)
	c := f.client(timing{handshake: patience, status: 10 * time.Millisecond, write: patience}, 0, nil)
	if _, err := c.Status(context.Background()); !errors.Is(err, ErrStateUnknown) {
		t.Fatalf("error %v, want ErrStateUnknown", err)
	}
	if out := receiveFrom(t, c.Write(SetPower(false))); out.Err != nil {
		t.Error(out.Err)
	}
}

// The fan keeps a subscription for every port and token that reads its state.
func TestLaunchesSharePortAndToken(t *testing.T) {
	f := startFan(t)
	port := 0
	for range 3 {
		c := f.client(patient, port, nil)
		port = localPort(c)
		if _, err := c.Status(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	requests := f.received(statusRequest)
	if len(requests) != 3 {
		t.Fatalf("%d status requests, want 3", len(requests))
	}
	for _, r := range requests {
		if r.from != requests[0].from || r.token != requests[0].token {
			t.Errorf("request from %v with token %q, the first from %v with %q", r.from, r.token, requests[0].from, requests[0].token)
		}
	}
	if a, b, c := requests[0].id, requests[1].id, requests[2].id; a == b && b == c {
		t.Errorf("every launch used message ID %x", a)
	}
}

func TestPush(t *testing.T) {
	f := startFan(t)
	pushes := make(chan statusResult, 10)
	c := f.client(patient, 0, func(r Reading, err error) { pushes <- statusResult{r, err} })

	stranger, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: localPort(c)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stranger.Close() }()
	junk := [][]byte{{}, []byte("junk"), []byte("\x54\x45\x00\x01cstl\xffjunk")}
	for _, b := range junk {
		if _, err := stranger.Write(b); err != nil {
			t.Fatal(err)
		}
		if _, err := f.conn.WriteToUDP(b, stranger.RemoteAddr().(*net.UDPAddr)); err != nil {
			t.Fatal(err)
		}
	}

	f.push(localPort(c))
	if p := receiveFrom(t, pushes); !errors.Is(p.err, ErrUnreadable) {
		t.Errorf("a push that cannot be read gives %+v, want ErrUnreadable", p)
	}
	p := receiveFrom(t, pushes)
	if p.err != nil || p.reading.State != exampleState || !p.reading.Requested.IsZero() || p.reading.Received.IsZero() {
		t.Errorf("pushed %+v, want %+v with only the time received", p, exampleState)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 0 || len(pushes) != 0 {
		t.Errorf("%d requests and %d more pushes, want none", len(f.requests), len(pushes))
	}
}

func TestStrangersAreIgnored(t *testing.T) {
	f, stranger := startFan(t), startFan(t)
	pushes := make(chan statusResult, 10)
	c := f.client(patient, 0, func(r Reading, err error) { pushes <- statusResult{r, err} })
	stranger.set(func() { stranger.state[keyPower] = 0 })
	stranger.push(localPort(c))
	f.push(localPort(c))
	if r := receiveFrom(t, pushes); !r.reading.State.On {
		t.Error("took a state from another address")
	}

	f.ignore(statusRequest, 1)
	reading := readInBackground(c)
	f.await(statusRequest, 1)
	stranger.push(localPort(c))
	f.push(localPort(c))
	if r := receiveFrom(t, reading); r.err != nil || !r.reading.State.On {
		t.Errorf("took a reply from another address: %+v", r)
	}
}

func TestReadWaitsForAnother(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, 1)
	c := f.client(patient, 0, nil)
	first := readInBackground(c)
	f.await(statusRequest, 1)
	second := readInBackground(c)
	eventually(t, waits(c))
	third := readInBackground(c)
	eventually(t, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.next.results) == 2
	})
	if n := len(f.received(statusRequest)); n != 1 {
		t.Fatalf("%d status requests at once", n)
	}

	f.push(localPort(c))
	a, b, d := receiveFrom(t, first), receiveFrom(t, second), receiveFrom(t, third)
	for _, r := range []statusResult{a, b, d} {
		if r.err != nil {
			t.Fatal(r.err)
		}
	}
	if !b.reading.Requested.After(a.reading.Received) {
		t.Errorf("the second read was requested at %v, before the first ended at %v", b.reading.Requested, a.reading.Received)
	}
	if b != d {
		t.Errorf("reads that waited together got %+v and %+v", b, d)
	}
	if n := len(f.received(statusRequest)); n != 2 {
		t.Errorf("%d status requests, want 2", n)
	}
}

func TestSilentReadTakesTheNextResult(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, 3)
	c := f.client(timing{handshake: patience, status: brief}, 0, nil)
	first := readInBackground(c)
	f.await(statusRequest, 1)
	second := readInBackground(c)
	a, b := receiveFrom(t, first), receiveFrom(t, second)
	if a.err != nil || a != b {
		t.Errorf("got %+v and %+v, want the same reading", a, b)
	}
	// One attempt of the first read, then all three of the second.
	if n := len(f.received(statusRequest)); n != 4 {
		t.Errorf("%d status requests, want 4", n)
	}
}

func TestCancelledReadGoesOn(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, 1)
	c := f.client(patient, 0, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		f.await(statusRequest, 1)
		cancel()
	}()
	if _, err := c.Status(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v, want context.Canceled", err)
	}
	other := readInBackground(c)
	eventually(t, waits(c))
	f.push(localPort(c))
	if r := receiveFrom(t, other); r.err != nil {
		t.Error(r.err)
	}
}

func TestClose(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, -1)
	f.ignore(controlRequest, -1)
	c := f.client(patient, 0, nil)
	reading := readInBackground(c)
	f.await(statusRequest, 1)
	sent, queued := c.Write(SetPower(true)), c.Write(SetBeep(true))
	f.await(controlRequest, 1)
	if err := errors.Join(c.Close(), c.Close()); err != nil {
		t.Error(err)
	}
	_, statusErr := c.Status(context.Background())
	for name, err := range map[string]error{
		"read under way":  receiveFrom(t, reading).err,
		"write under way": receiveFrom(t, sent).Err,
		"queued write":    receiveFrom(t, queued).Err,
		"later read":      statusErr,
		"later write":     receiveFrom(t, c.Write(SetPower(true))).Err,
		"later check":     c.Check(context.Background()),
	} {
		if !errors.Is(err, ErrClosed) {
			t.Errorf("%s: error %v, want ErrClosed", name, err)
		}
	}
}
