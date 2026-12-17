package philips

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

//go:embed testdata/status.json
var exampleStatus []byte

// patience is how long a test waits for what should happen at once.
const patience = 5 * time.Second

// The options of each request castle makes, as bytes, so that the fake fan does
// not rely on the code under test to read them.
const (
	syncOptions    = "\xb3sys\x03dev\x04sync\xff"
	controlOptions = "\xb3sys\x03dev\x07control\xff"
	statusOptions  = "\x60\x53sys\x03dev\x06status"
)

type requestKind string

const (
	syncRequest    requestKind = "sync"
	statusRequest  requestKind = "status"
	controlRequest requestKind = "control"
)

// fakeRequest is a request the fake fan received.
type fakeRequest struct {
	kind  requestKind
	id    string
	token string
	from  netip.AddrPort
	at    time.Time
	// desired is what a control request writes.
	desired map[string]int
}

// fakeFan is a UDP server that acts as docs/philips-fan-cx3550.md describes.
type fakeFan struct {
	t    *testing.T
	conn *net.UDPConn

	mu       sync.Mutex
	state    map[string]any
	key      clientKey
	synced   bool
	requests []fakeRequest
	// silent is how many more requests of a kind the fan ignores, or negative
	// for all.
	silent map[requestKind]int
	// gate holds back the reply to every control request until it is closed.
	gate chan struct{}
}

func startFan(t *testing.T) *fakeFan {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeFan{t: t, conn: conn, key: 0x00A3F1C1, silent: make(map[requestKind]int)}
	if err := json.Unmarshal(exampleStatus, &f.state); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.serve()
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return f
}

// patient is for tests in which no attempt should run out of time.
var patient = timing{handshake: patience, status: patience, write: patience}

func (f *fakeFan) client(tm timing, localPort int, pushed func(Reading, error)) *Client {
	f.t.Helper()
	addr := f.conn.LocalAddr().(*net.UDPAddr)
	c, err := open("127.0.0.1", uint16(addr.Port), localPort, pushed, tm)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = c.Close() })
	return c
}

func (f *fakeFan) serve() {
	buf := make([]byte, maxDatagram)
	for {
		n, from, err := f.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		f.handle(string(buf[:n]), from)
	}
}

func (f *fakeFan) handle(datagram string, from netip.AddrPort) {
	size := int(datagram[0] & 0x0F)
	if datagram[0]>>4 != 0x5 {
		f.t.Errorf("not a non-confirmable request: %x", datagram)
	}
	r := fakeRequest{id: datagram[2:4], token: datagram[4 : 4+size], from: from, at: time.Now()}
	options := datagram[4+size:]

	f.mu.Lock()
	defer f.mu.Unlock()
	var reply []byte
	var gate chan struct{}
	switch {
	case datagram[1] == 2 && strings.HasPrefix(options, syncOptions):
		r.kind = syncRequest
		if nonce := strings.TrimPrefix(options, syncOptions); len(nonce) != 8 || strings.Trim(nonce, "0123456789ABCDEF") != "" {
			f.t.Errorf("sync sends %q, not 8 upper-case hex characters", nonce)
		}
		f.key += 0x100
		f.synced = true
		reply = []byte(f.key.String())
	case datagram[1] == 1 && options == statusOptions:
		r.kind = statusRequest
		reply = f.status()
	case datagram[1] == 2 && strings.HasPrefix(options, controlOptions):
		r.kind = controlRequest
		r.desired, reply = f.control(strings.TrimPrefix(options, controlOptions))
		gate = f.gate
	default:
		f.t.Errorf("unexpected request %q", datagram)
		return
	}
	f.requests = append(f.requests, r)
	if n := f.silent[r.kind]; n != 0 {
		f.silent[r.kind] = n - 1
		return
	}
	if gate == nil {
		f.sendTo(from, r.token, reply)
		return
	}
	go func() {
		<-gate
		f.sendTo(from, r.token, reply)
	}()
}

// control applies a write, and answers success whether the fan takes the value
// or not. A key the handshake did not lead to is the one thing it refuses.
func (f *fakeFan) control(payload string) (map[string]int, []byte) {
	text, err := decrypt([]byte(payload))
	if err != nil {
		f.t.Errorf("reading a write: %v", err)
		return nil, nil
	}
	key, err := parseKey([]byte(payload[:keyChars]))
	if err != nil || !f.synced || key != f.key+1 {
		return nil, []byte(`{"status":"failed"}`)
	}
	f.key = key
	var doc struct {
		State struct{ Desired map[string]any }
	}
	if err := json.Unmarshal(text, &doc); err != nil {
		f.t.Errorf("reading a write: %v", err)
	}
	desired := make(map[string]int)
	for name, value := range doc.State.Desired {
		if n, ok := value.(float64); ok {
			desired[name] = int(n)
		}
	}
	if f.silent[controlRequest] == 0 {
		for name, value := range desired {
			if name == keyRotation && value == rotationOn {
				value = 23040
			}
			f.state[name] = value
		}
	}
	return desired, []byte(`{"status":"success"}`)
}

func (f *fakeFan) status() []byte {
	text, err := json.Marshal(map[string]any{"state": map[string]any{"reported": f.state}})
	if err != nil {
		f.t.Error(err)
	}
	payload, err := encrypt(0x1234, text)
	if err != nil {
		f.t.Error(err)
	}
	return payload
}

func (f *fakeFan) sendTo(to netip.AddrPort, token string, payload []byte) {
	// The options are Observe 4 and Max-Age 60.
	b := fmt.Appendf(nil, "%c\x45\x00\x5b%s\x61\x04\x81\x3c\xff%s", 0x50|len(token), token, payload)
	if _, err := f.conn.WriteToUDPAddrPort(b, to); err != nil {
		f.t.Logf("fake fan: %v", err)
	}
}

// push sends the state to the client at port, as the fan does to a subscriber.
// A slow reply to a status request looks the same.
func (f *fakeFan) push(port int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendTo(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(port)), statusToken, f.status())
}

// ignore makes the fan silent to the next n requests of a kind, or to all if n
// is negative.
func (f *fakeFan) ignore(kind requestKind, n int) {
	f.set(func() { f.silent[kind] = n })
}

func (f *fakeFan) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeFan) reported(key string) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state[key]
}

// received returns the requests of a kind so far.
func (f *fakeFan) received(kind requestKind) []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []fakeRequest
	for _, r := range f.requests {
		if r.kind == kind {
			found = append(found, r)
		}
	}
	return found
}

// await waits until the fan has had n requests of a kind.
func (f *fakeFan) await(kind requestKind, n int) {
	f.t.Helper()
	eventually(f.t, func() bool { return len(f.received(kind)) >= n })
}

func eventually(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(patience); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it did not happen in time")
		}
	}
}

func localPort(c *Client) int { return c.conn.LocalAddr().(*net.UDPAddr).Port }
