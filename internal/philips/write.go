package philips

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Outcome is how a write ended.
type Outcome struct {
	// Replied is when the fan replied, if Err is nil. The fan replies the same
	// to a change it ignores, so only a later reading shows that it took one.
	Replied time.Time
	Err     error
}

type queuedWrite struct {
	change  Change
	outcome chan Outcome
}

// Write queues ch and returns at once. The channel gives one outcome.
//
// Writes are sent one at a time, in the order of the calls, without waiting for
// status reads. A write takes the place of one for the same control that is not
// sent yet, but goes to the back of the queue: a mode change also turns the fan
// on, so a later "off" must be sent after it.
func (c *Client) Write(ch Change) <-chan Outcome {
	w := queuedWrite{change: ch, outcome: make(chan Outcome, 1)}
	if err := ch.check(); err != nil {
		w.outcome <- Outcome{Err: err}
		return w.outcome
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		w.outcome <- Outcome{Err: ErrClosed}
		return w.outcome
	}
	c.queue = slices.DeleteFunc(c.queue, func(old queuedWrite) bool {
		if old.change.control != ch.control {
			return false
		}
		old.outcome <- Outcome{Err: ErrReplaced}
		return true
	})
	c.queue = append(c.queue, w)
	if !c.writing {
		c.writing = true
		c.running.Go(c.runWrites)
	}
	return w.outcome
}

func (c *Client) runWrites() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.writing = false
			c.mu.Unlock()
			return
		}
		w := c.queue[0]
		c.queue = slices.Delete(c.queue, 0, 1)
		c.mu.Unlock()
		replied, err := c.send(w.change)
		w.outcome <- Outcome{Replied: replied, Err: err}
	}
}

func (c *Client) send(ch Change) (time.Time, error) {
	text, err := ch.encode()
	if err != nil {
		return time.Time{}, err
	}
	for range writeAttempts {
		var replied time.Time
		err = c.inSession(c.ctx, func() error {
			var err error
			replied, err = c.attemptWrite(text)
			return err
		})
		if err == nil {
			return replied, nil
		}
		if c.ctx.Err() != nil {
			return time.Time{}, ErrClosed
		}
	}
	return time.Time{}, fmt.Errorf("setting the fan: %w", err)
}

// attemptWrite sends text once, after a handshake if there is no key or the
// last attempt failed. Call it in the session.
func (c *Client) attemptWrite(text []byte) (time.Time, error) {
	if !c.synced {
		if err := c.sync(c.ctx); err != nil {
			return time.Time{}, err
		}
	}
	replied, err := c.postControl(text)
	c.synced = err == nil
	return replied, err
}

func (c *Client) postControl(text []byte) (time.Time, error) {
	c.key++
	payload, err := encrypt(c.key, text)
	if err != nil {
		return time.Time{}, err
	}
	ctx, cancel := context.WithTimeoutCause(c.ctx, c.timing.write, ErrNoReply)
	defer cancel()
	reply, err := c.exchange(ctx, message{
		code:    codePost,
		token:   randomToken(),
		path:    []string{"sys", "dev", "control"},
		payload: payload,
	})
	if err != nil {
		return time.Time{}, err
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(reply.payload, &result); err != nil {
		return time.Time{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if result.Status != "success" {
		return time.Time{}, fmt.Errorf("%w: status %q", ErrRefused, result.Status)
	}
	return reply.at, nil
}
