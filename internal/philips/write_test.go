package philips

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"
)

func TestWriteReachesTheFan(t *testing.T) {
	f := startFan(t)
	c := f.client(patient, 0, nil)
	for _, ch := range []Change{SetMode(Sleep), SetRotation(true), SetBeep(false), SetTimer(4)} {
		if out := receiveFrom(t, c.Write(ch)); out.Err != nil || out.Replied.IsZero() {
			t.Fatalf("outcome %+v", out)
		}
	}
	r, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (State{On: true, Mode: Sleep, Rotating: true, TimerHours: 4}); r.State != want {
		t.Errorf("state %+v, want %+v", r.State, want)
	}
	if n := len(f.received(syncRequest)); n != 1 {
		t.Errorf("%d handshakes, want 1 for all the writes", n)
	}
}

func TestWriteDuringRead(t *testing.T) {
	f := startFan(t)
	f.ignore(statusRequest, 1)
	c := f.client(patient, 0, nil)
	early := readInBackground(c)
	f.await(statusRequest, 1)

	out := receiveFrom(t, c.Write(SetPower(false)))
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	select {
	case r := <-early:
		t.Fatalf("the read ended before the fan answered it: %+v", r)
	default:
	}

	late := readInBackground(c)
	eventually(t, waits(c))
	f.push(localPort(c))
	if r := receiveFrom(t, early); r.err != nil || r.reading.Requested.After(out.Replied) {
		t.Errorf("the read from before the write: %+v, write answered %v", r, out.Replied)
	}
	if r := receiveFrom(t, late); r.err != nil || !r.reading.Requested.After(out.Replied) || r.reading.State.On {
		t.Errorf("the read from after the write: %+v, write answered %v", r, out.Replied)
	}
}

// A mode change turns the fan on, so the last "off" must be sent after it.
func TestQueuedWritesKeepTheLatest(t *testing.T) {
	f := startFan(t)
	gate := make(chan struct{})
	f.set(func() { f.gate = gate })
	c := f.client(patient, 0, nil)
	inFlight := c.Write(SetRotation(true))
	f.await(controlRequest, 1)

	firstOff, mode, lastOff := c.Write(SetPower(false)), c.Write(SetMode(Speed2)), c.Write(SetPower(false))
	if out := receiveFrom(t, firstOff); !errors.Is(out.Err, ErrReplaced) {
		t.Errorf("the first off ended with %v, want ErrReplaced", out.Err)
	}
	if n := len(f.received(controlRequest)); n != 1 {
		t.Errorf("%d writes in flight, want 1", n)
	}
	close(gate)
	for _, ch := range []<-chan Outcome{inFlight, mode, lastOff} {
		if out := receiveFrom(t, ch); out.Err != nil {
			t.Error(out.Err)
		}
	}
	if on := f.reported(keyPower); on != 0 {
		t.Errorf("power ends as %v, want 0", on)
	}
	writes := f.received(controlRequest)
	want := []Change{SetRotation(true), SetMode(Speed2), SetPower(false)}
	if len(writes) != len(want) {
		t.Fatalf("%d writes, want %d", len(writes), len(want))
	}
	for i, ch := range want {
		if !maps.Equal(writes[i].desired, ch.values) {
			t.Errorf("write %d is %v, want %v", i, writes[i].desired, ch.values)
		}
	}
}

func TestWriteRetries(t *testing.T) {
	tests := []struct {
		name       string
		prepare    func(*fakeFan)
		wantErr    error
		wantWrites int
		wantSyncs  int
	}{
		{"dropped once", func(f *fakeFan) { f.silent[controlRequest] = 1 }, nil, 2, 2},
		{"key forgotten", func(f *fakeFan) { f.synced = false }, nil, 2, 2},
		{"never answered", func(f *fakeFan) { f.silent[controlRequest] = -1 }, ErrNoReply, 4, 4},
		{"unreachable", func(f *fakeFan) { f.silent[controlRequest], f.silent[syncRequest] = -1, -1 }, ErrUnreachable, 1, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := startFan(t)
			c := f.client(timing{handshake: brief, write: brief}, 0, nil)
			if err := c.Check(context.Background()); err != nil {
				t.Fatal(err)
			}
			f.set(func() { tc.prepare(f) })
			if out := receiveFrom(t, c.Write(SetPower(false))); !errors.Is(out.Err, tc.wantErr) {
				t.Errorf("error %v, want %v", out.Err, tc.wantErr)
			}
			if n := len(f.received(controlRequest)); n != tc.wantWrites {
				t.Errorf("%d writes sent, want %d", n, tc.wantWrites)
			}
			if n := len(f.received(syncRequest)); n != tc.wantSyncs {
				t.Errorf("%d handshakes, want %d", n, tc.wantSyncs)
			}
		})
	}
}

// Both change the key, so one must not start during the other.
func TestCheckWaitsForWrite(t *testing.T) {
	f := startFan(t)
	gate := make(chan struct{})
	f.set(func() { f.gate = gate })
	c := f.client(patient, 0, nil)
	written := c.Write(SetPower(false))
	f.await(controlRequest, 1)
	checked := make(chan error, 1)
	go func() { checked <- c.Check(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	if n := len(f.received(syncRequest)); n != 1 {
		t.Errorf("%d handshakes during the write, want only the one before it", n)
	}
	close(gate)
	if out := receiveFrom(t, written); out.Err != nil {
		t.Error(out.Err)
	}
	if err := receiveFrom(t, checked); err != nil {
		t.Error(err)
	}
}

func TestNotAllowedSendsNothing(t *testing.T) {
	f := startFan(t)
	c := f.client(patient, 0, nil)
	for name, ch := range notAllowed() {
		if out := receiveFrom(t, c.Write(ch)); !errors.Is(out.Err, ErrNotAllowed) {
			t.Errorf("%s: error %v, want ErrNotAllowed", name, out.Err)
		}
	}
	// This would come after anything the writes above sent.
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 1 {
		t.Errorf("%d requests, want only the check's handshake", len(f.requests))
	}
}
