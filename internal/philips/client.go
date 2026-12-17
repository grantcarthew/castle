// Package philips controls a Philips CX3550 fan over its encrypted CoAP
// protocol.
package philips

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"syscall"
	"time"
)

const (
	fanPort = 5683

	handshakeAttempts = 3
	statusAttempts    = 3
	writeAttempts     = 4

	maxDatagram = 64 << 10
	// receivePause keeps a socket that only gives errors from taking up a CPU.
	receivePause = 100 * time.Millisecond

	// statusToken marks every status request. The fan cannot cancel a
	// subscription, but replaces one that has the same source port and token,
	// so this must not change between launches.
	statusToken = "cstl"
	// tokenSize differs from the length of statusToken, so that no other
	// request can have that token.
	tokenSize = 3
)

var (
	// ErrPortInUse reports that another program has the local UDP port.
	ErrPortInUse = errors.New("already in use")
	// ErrUnreachable reports a fan that did not answer the handshake.
	ErrUnreachable = errors.New("the fan cannot be reached")
	// ErrStateUnknown reports a fan that answers but did not give its state. It
	// still takes writes.
	ErrStateUnknown = errors.New("the fan did not report its state")
	// ErrNoReply reports a request the fan did not answer.
	ErrNoReply = errors.New("no reply")
	// ErrRefused reports a request the fan answered with an error.
	ErrRefused = errors.New("refused by the fan")
	// ErrUnreadable reports a reply that is not what the fan should send.
	ErrUnreadable = errors.New("unreadable reply")
	// ErrNotAllowed reports a change that is not known to be safe. None of it
	// was sent.
	ErrNotAllowed = errors.New("not a setting the fan is known to take")
	// ErrReplaced reports a write that was not sent, because a later one for
	// the same control took its place.
	ErrReplaced = errors.New("replaced by a later change")
	// ErrClosed reports the use of a closed client.
	ErrClosed = errors.New("the fan client is closed")
)

// timing is how long to wait for the answer to one attempt.
type timing struct {
	handshake, status, write time.Duration
}

// Client talks to one fan. Its methods can be called from any goroutine.
type Client struct {
	host   string
	port   uint16
	timing timing
	pushed func(Reading, error)
	conn   *net.UDPConn

	// ctx ends when the client is closed, with the cause ErrClosed.
	ctx     context.Context
	cancel  context.CancelCauseFunc
	running sync.WaitGroup

	// session is held during a handshake or a write attempt, as both change
	// the key. It guards key and synced.
	session chan struct{}
	key     clientKey
	synced  bool

	mu       sync.Mutex
	closed   bool
	fan      netip.AddrPort
	lastID   uint16
	awaiting map[string]chan received
	reading  *read
	next     *read
	writing  bool
	queue    []queuedWrite
}

// received is a message from the fan and when it came.
type received struct {
	message
	at time.Time
}

// Open returns a client of the fan at address, a host name or IP address. It
// holds the UDP port localPort until it is closed, and sends the fan nothing.
//
// The client calls pushed with each state the fan sends unasked, or the error if
// it cannot be read, on a goroutine that receives nothing more until pushed
// returns. Do not call Close in it.
func Open(address string, localPort int, pushed func(Reading, error)) (*Client, error) {
	return open(address, fanPort, localPort, pushed, timing{
		handshake: time.Second,
		status:    15 * time.Second,
		write:     3 * time.Second,
	})
}

func open(host string, port uint16, localPort int, pushed func(Reading, error), tm timing) (*Client, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: localPort})
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("UDP port %d is %w", localPort, ErrPortInUse)
	}
	if err != nil {
		return nil, fmt.Errorf("opening UDP port %d: %w", localPort, err)
	}
	// The port is the same at every launch, so IDs that always started at 1
	// could pass for repeats of the last launch's requests.
	var id [2]byte
	_, _ = rand.Read(id[:])
	ctx, cancel := context.WithCancelCause(context.Background())
	c := &Client{
		host:     host,
		port:     port,
		timing:   tm,
		pushed:   pushed,
		conn:     conn,
		ctx:      ctx,
		cancel:   cancel,
		session:  make(chan struct{}, 1),
		lastID:   binary.BigEndian.Uint16(id[:]),
		awaiting: make(map[string]chan received),
	}
	// A host name is looked up in the handshake instead, as that can be slow.
	if ip, err := netip.ParseAddr(host); err == nil {
		c.fan = netip.AddrPortFrom(ip.Unmap(), port)
	}
	c.running.Go(c.receive)
	return c, nil
}

// Close ends what the client is doing and gives up the port. The fan goes on
// sending to it for some minutes if its state was read.
func (c *Client) Close() error {
	c.mu.Lock()
	closed := c.closed
	c.closed = true
	c.mu.Unlock()
	if closed {
		return nil
	}
	c.cancel(ErrClosed)
	err := c.conn.Close()
	c.running.Wait()
	if err != nil {
		return fmt.Errorf("closing the UDP port: %w", err)
	}
	return nil
}

// Check finds out whether the fan answers. It says nothing about whether the
// fan will report its state.
func (c *Client) Check(ctx context.Context) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stop := context.AfterFunc(c.ctx, func() { cancel(ErrClosed) })
	defer stop()
	return c.handshake(ctx)
}

// handshake gives up the session between attempts, so that a write does not
// wait for all of them.
func (c *Client) handshake(ctx context.Context) error {
	var err error
	for range handshakeAttempts {
		err = c.inSession(ctx, func() error { return c.sync(ctx) })
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	return err
}

// ready makes a handshake if there is no key.
func (c *Client) ready(ctx context.Context) error {
	var synced bool
	err := c.inSession(ctx, func() error {
		synced = c.synced
		return nil
	})
	if err != nil || synced {
		return err
	}
	return c.handshake(ctx)
}

func (c *Client) inSession(ctx context.Context, do func() error) error {
	select {
	case c.session <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	defer func() { <-c.session }()
	return do()
}

// sync gets a new key from the fan. Call it in the session.
func (c *Client) sync(ctx context.Context) error {
	c.synced = false
	key, err := c.requestKey(ctx)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if errors.Is(err, ErrClosed) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	c.key, c.synced = key, true
	return nil
}

func (c *Client) requestKey(ctx context.Context) (clientKey, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, c.timing.handshake, ErrNoReply)
	defer cancel()
	if err := c.lookUp(ctx); err != nil {
		return 0, err
	}
	var nonce [4]byte
	_, _ = rand.Read(nonce[:])
	reply, err := c.exchange(ctx, message{
		code:    codePost,
		token:   randomToken(),
		path:    []string{"sys", "dev", "sync"},
		payload: []byte(upperHex(nonce[:])),
	})
	if err != nil {
		return 0, err
	}
	return parseKey(reply.payload)
}

// lookUp finds the fan's IP address if it is configured by name.
func (c *Client) lookUp(ctx context.Context) error {
	if _, err := netip.ParseAddr(c.host); err == nil {
		return nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", c.host)
	if err != nil {
		return fmt.Errorf("looking up the fan: %w", err)
	}
	// The fan has only IPv4, but its name may have other addresses.
	ip := ips[max(slices.IndexFunc(ips, func(ip netip.Addr) bool { return ip.Unmap().Is4() }), 0)]
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fan = netip.AddrPortFrom(ip.Unmap(), c.port)
	return nil
}

// exchange sends a request and waits for the reply until ctx ends. Its error is
// then the cause of that.
func (c *Client) exchange(ctx context.Context, m message) (received, error) {
	reply := make(chan received, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return received{}, ErrClosed
	}
	c.lastID++
	m.id = c.lastID
	c.awaiting[m.token] = reply
	fan := c.fan
	c.mu.Unlock()
	defer c.forget(m.token)

	if _, err := c.conn.WriteToUDPAddrPort(m.encode(), fan); err != nil {
		return received{}, fmt.Errorf("sending to the fan: %w", err)
	}
	return c.await(ctx, m.token, reply)
}

func (c *Client) await(ctx context.Context, token string, reply <-chan received) (received, error) {
	select {
	case r := <-reply:
		return r, r.check()
	case <-ctx.Done():
	}
	// A reply can have come as the time ran out. Once the token is forgotten, no
	// other can.
	c.forget(token)
	select {
	case r := <-reply:
		return r, r.check()
	default:
		return received{}, context.Cause(ctx)
	}
}

func (c *Client) forget(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.awaiting, token)
}

func randomToken() string {
	var token [tokenSize]byte
	_, _ = rand.Read(token[:])
	return string(token[:])
}

// receive hands each message to the request it answers, until the client is
// closed.
func (c *Client) receive() {
	buf := make([]byte, maxDatagram)
	for {
		n, from, err := c.conn.ReadFromUDPAddrPort(buf)
		at := time.Now()
		if c.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			select {
			case <-time.After(receivePause):
			case <-c.ctx.Done():
			}
			continue
		}
		m, err := decode(append([]byte(nil), buf[:n]...))
		if err != nil {
			continue
		}
		c.deliver(received{message: m, at: at}, from)
	}
}

// deliver drops what nothing asked for, except a state, which the fan sends to
// its subscribers unasked.
func (c *Client) deliver(r received, from netip.AddrPort) {
	c.mu.Lock()
	known := netip.AddrPortFrom(from.Addr().Unmap(), from.Port()) == c.fan
	reply, awaited := c.awaiting[r.token]
	if known && awaited {
		delete(c.awaiting, r.token)
		reply <- r
	}
	c.mu.Unlock()
	if !known || awaited || r.token != statusToken || c.pushed == nil {
		return
	}
	c.pushed(r.reading())
}

// reading reads r as a status message.
func (r received) reading() (Reading, error) {
	if err := r.check(); err != nil {
		return Reading{}, err
	}
	st, err := parseState(r.payload)
	if err != nil {
		return Reading{}, err
	}
	return Reading{State: st, Received: r.at}, nil
}
