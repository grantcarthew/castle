// Package elgato controls an Elgato Key Light Air over its local HTTP API.
package elgato

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	port         = "9123"
	timeout      = 8 * time.Second
	attempts     = 2
	maxReplySize = 64 << 10
)

var (
	// ErrNoResponse reports a light that sent no HTTP response.
	ErrNoResponse = errors.New("no response")
	// ErrUnreadable reports an HTTP response whose body is not what the light
	// should send.
	ErrUnreadable = errors.New("unreadable reply")
)

// StatusError reports an HTTP response with an error status.
type StatusError struct{ Code int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("HTTP %d %s", e.Code, http.StatusText(e.Code))
}

// Client talks to one light. Let each request finish before the next: the
// light does not cope with several at once.
type Client struct {
	base string
	http *http.Client
}

// New returns a client of the light at address, a host name or IP address.
func New(address string) *Client {
	base := url.URL{Scheme: "http", Host: net.JoinHostPort(address, port)}
	return newClient(base.String(), timeout)
}

func newClient(base string, timeout time.Duration) *Client {
	return &Client{
		base: base + "/elgato",
		http: &http.Client{
			// The light holds 19 connections and never closes an idle one, so
			// none may outlive its request. Without a Proxy, proxy variables in
			// the environment do not apply to it.
			Transport:     &http.Transport{DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Timeout:       timeout,
		},
	}
}

// State reads the light's state.
func (c *Client) State(ctx context.Context) (State, error) {
	st, err := c.lights(ctx, http.MethodGet, nil)
	if err != nil {
		return State{}, fmt.Errorf("reading the light: %w", err)
	}
	return st, nil
}

// Set sends ch and returns the state the light is then in. The light ignores
// a value it does not accept, so compare the state with ch.
func (c *Client) Set(ctx context.Context, ch Change) (State, error) {
	body, err := json.Marshal(message[Change]{NumberOfLights: 1, Lights: []Change{ch}})
	if err != nil {
		return State{}, fmt.Errorf("encoding the change: %w", err)
	}
	st, err := c.lights(ctx, http.MethodPut, body)
	if err != nil {
		return State{}, fmt.Errorf("setting the light: %w", err)
	}
	return st, nil
}

// Identify makes the light flash.
func (c *Client) Identify(ctx context.Context) error {
	if _, err := c.send(ctx, http.MethodPost, "/identify", nil); err != nil {
		return fmt.Errorf("identifying the light: %w", err)
	}
	return nil
}

func (c *Client) lights(ctx context.Context, method string, body []byte) (State, error) {
	reply, err := c.send(ctx, method, "/lights", body)
	if err != nil {
		return State{}, err
	}
	return parseState(reply)
}

// send makes a request, trying again if no response comes.
func (c *Client) send(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	var err error
	for range attempts {
		var reply []byte
		reply, err = c.attempt(ctx, method, path, body)
		if !errors.Is(err, ErrNoResponse) || ctx.Err() != nil {
			return reply, err
		}
	}
	return nil, err
}

func (c *Client) attempt(ctx context.Context, method, path string, body []byte) (_ []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("making the request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoResponse, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Code: resp.StatusCode}
	}
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxReplySize))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	return reply, nil
}
