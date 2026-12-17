package philips

import (
	"context"
	"fmt"
	"time"
)

// read is one status read and who wants its result.
type read struct {
	results []chan readResult
}

type readResult struct {
	reading Reading
	err     error
}

func (r *read) want() <-chan readResult {
	result := make(chan readResult, 1)
	r.results = append(r.results, result)
	return result
}

func (r *read) finish(result readResult) {
	for _, ch := range r.results {
		ch <- result
	}
}

// Status reads the fan's state, which takes seconds. The error is ErrStateUnknown
// if the fan answers but does not report it.
//
// Every read makes the fan send its state unasked for some minutes, so do not
// read on a timer. One read runs at a time: another waits until the attempt that
// is running ends, and those that wait share a read. Ending ctx ends the wait,
// not the read.
func (c *Client) Status(ctx context.Context) (Reading, error) {
	result, err := c.requestRead()
	if err != nil {
		return Reading{}, err
	}
	select {
	case r := <-result:
		return r.reading, r.err
	case <-ctx.Done():
		return Reading{}, context.Cause(ctx)
	}
}

func (c *Client) requestRead() (<-chan readResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, ErrClosed
	}
	if c.reading == nil {
		c.reading = &read{}
		c.running.Go(c.runReads)
		return c.reading.want(), nil
	}
	if c.next == nil {
		c.next = &read{}
	}
	return c.next.want(), nil
}

func (c *Client) runReads() {
	for {
		result, overtaken := c.readStatus()
		c.mu.Lock()
		done := c.reading
		c.reading, c.next = c.next, nil
		if overtaken {
			c.reading.results = append(c.reading.results, done.results...)
		}
		more := c.reading != nil
		c.mu.Unlock()
		if !overtaken {
			done.finish(result)
		}
		if !more {
			return
		}
	}
}

// readStatus makes the attempts of one read. It is overtaken if an attempt
// fails while another read waits, whose result then serves for both.
func (c *Client) readStatus() (result readResult, overtaken bool) {
	if err := c.ready(c.ctx); err != nil {
		return readResult{err: err}, false
	}
	var err error
	requested := time.Now()
	for range statusAttempts {
		var reading Reading
		reading, err = c.attemptStatus()
		if err == nil {
			reading.Requested = requested
			return readResult{reading: reading}, false
		}
		if c.ctx.Err() != nil {
			return readResult{err: ErrClosed}, false
		}
		if c.readWaits() {
			return readResult{}, true
		}
	}
	if err := c.handshake(c.ctx); err != nil {
		return readResult{err: err}, false
	}
	return readResult{err: fmt.Errorf("%w: %w", ErrStateUnknown, err)}, false
}

func (c *Client) attemptStatus() (Reading, error) {
	ctx, cancel := context.WithTimeoutCause(c.ctx, c.timing.status, ErrNoReply)
	defer cancel()
	// The fan ignores a status request that does not subscribe.
	reply, err := c.exchange(ctx, message{
		code:    codeGet,
		token:   statusToken,
		observe: true,
		path:    []string{"sys", "dev", "status"},
	})
	if err != nil {
		return Reading{}, err
	}
	return reply.reading()
}

func (c *Client) readWaits() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.next != nil
}
