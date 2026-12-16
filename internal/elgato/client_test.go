package elgato

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const goodReply = `{"numberOfLights":1,"lights":[{"on":1,"brightness":14,"temperature":262}]}`

var goodState = State{On: true, Brightness: 14, Mireds: 262}

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return newClient(srv.URL, 5*time.Second)
}

func TestNewAddress(t *testing.T) {
	tests := []struct{ address, want string }{
		{"192.0.2.1", "http://192.0.2.1:9123/elgato"},
		{"desk.lan", "http://desk.lan:9123/elgato"},
		{"2001:db8::1", "http://[2001:db8::1]:9123/elgato"},
	}
	for _, tc := range tests {
		if got := New(tc.address).base; got != tc.want {
			t.Errorf("New(%q) uses %s, want %s", tc.address, got, tc.want)
		}
	}
}

func TestRequests(t *testing.T) {
	ptr := func(n int) *int { return &n }
	on, off := true, false
	set := func(ch Change) func(*Client) error {
		return func(c *Client) error {
			st, err := c.Set(context.Background(), ch)
			if err == nil && st != goodState {
				return errors.New("wrong state")
			}
			return err
		}
	}
	tests := []struct {
		name         string
		do           func(*Client) error
		method, path string
		body         string
	}{
		{"read", func(c *Client) error {
			st, err := c.State(context.Background())
			if err == nil && st != goodState {
				return errors.New("wrong state")
			}
			return err
		}, "GET", "/elgato/lights", ""},
		{"on", set(Change{On: &on}), "PUT", "/elgato/lights", `{"numberOfLights":1,"lights":[{"on":1}]}`},
		{"off", set(Change{On: &off}), "PUT", "/elgato/lights", `{"numberOfLights":1,"lights":[{"on":0}]}`},
		{"brightness", set(Change{Brightness: ptr(50)}), "PUT", "/elgato/lights", `{"numberOfLights":1,"lights":[{"brightness":50}]}`},
		{"several", set(Change{On: &on, Brightness: ptr(2), Mireds: ptr(200)}), "PUT", "/elgato/lights", `{"numberOfLights":1,"lights":[{"on":1,"brightness":2,"temperature":200}]}`},
		{"identify", func(c *Client) error { return c.Identify(context.Background()) }, "POST", "/elgato/identify", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := serve(t, func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				if r.Method != tc.method || r.URL.Path != tc.path || string(body) != tc.body {
					t.Errorf("got %s %s %s, want %s %s %s", r.Method, r.URL.Path, body, tc.method, tc.path, tc.body)
				}
				if r.Header.Get("Origin") != "" || !r.Close {
					t.Errorf("origin %q, close %v", r.Header.Get("Origin"), r.Close)
				}
				if r.Method != http.MethodPost {
					_, _ = io.WriteString(w, goodReply)
				}
			})
			if err := tc.do(c); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestReplies(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		want       State
		wantStatus int
		unreadable bool
	}{
		{name: "unchanged by an out-of-range value", status: 200, body: goodReply, want: goodState},
		{name: "off", status: 200, body: `{"lights":[{"on":0,"brightness":0,"temperature":345}]}`, want: State{Mireds: 345}},
		{name: "forbidden", status: 403, wantStatus: 403},
		{name: "server error", status: 503, body: goodReply, wantStatus: 503},
		{name: "redirect", status: 302, wantStatus: 302},
		{name: "not JSON", status: 200, body: "hello", unreadable: true},
		{name: "empty", status: 200, unreadable: true},
		{name: "no lights", status: 200, body: `{"numberOfLights":0,"lights":[]}`, unreadable: true},
		{name: "incomplete", status: 200, body: `{"lights":[{"on":1}]}`, unreadable: true},
		{name: "no temperature", status: 200, body: `{"lights":[{"on":1,"brightness":5,"temperature":0}]}`, unreadable: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			brightness := 101
			got, err := c.Set(context.Background(), Change{Brightness: &brightness})
			if got != tc.want {
				t.Errorf("state %+v, want %+v", got, tc.want)
			}
			var code int
			if se, ok := errors.AsType[*StatusError](err); ok {
				code = se.Code
			}
			if code != tc.wantStatus || errors.Is(err, ErrUnreadable) != tc.unreadable || errors.Is(err, ErrNoResponse) {
				t.Errorf("error %v", err)
			}
			if n := requests.Load(); n != 1 {
				t.Errorf("%d requests, want 1: the light answered", n)
			}
		})
	}
}

func TestNoResponse(t *testing.T) {
	tests := []struct {
		name         string
		silent       int32
		wantErr      bool
		wantRequests int32
	}{
		{"answers the retry", 1, false, 2},
		{"never answers", 9, true, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if requests.Add(1) <= tc.silent {
					<-release
					return
				}
				_, _ = io.WriteString(w, goodReply)
			}))
			defer srv.Close()
			defer close(release)
			_, err := newClient(srv.URL, 100*time.Millisecond).State(context.Background())
			if (err != nil) != tc.wantErr || tc.wantErr && !errors.Is(err, ErrNoResponse) {
				t.Errorf("error %v", err)
			}
			if n := requests.Load(); n != tc.wantRequests {
				t.Errorf("%d requests, want %d", n, tc.wantRequests)
			}
		})
	}
}

func TestCancelledRequestIsNotRetried(t *testing.T) {
	var requests atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
		cancel()
		<-release
	}))
	defer srv.Close()
	defer close(release)
	if err := newClient(srv.URL, 5*time.Second).Identify(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v, want context.Canceled", err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

func TestConnectionsAreClosed(t *testing.T) {
	var opened atomic.Int32
	closed := make(chan struct{}, 10)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, goodReply)
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		switch s {
		case http.StateNew:
			opened.Add(1)
		case http.StateClosed:
			closed <- struct{}{}
		}
	}
	srv.Start()
	defer srv.Close()
	c := newClient(srv.URL, 5*time.Second)
	for range 3 {
		if _, err := c.State(context.Background()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Fatal("the connection outlived its request")
		}
	}
	if n := opened.Load(); n != 3 {
		t.Errorf("%d connections, want one for each of 3 requests", n)
	}
}

func TestWarmth(t *testing.T) {
	for kelvin, mireds := range map[int]int{2900: 344, 2950: 339, 4000: 250, 5000: 200, 6500: 154, 7000: 143} {
		if got := MiredsFromKelvin(kelvin); got != mireds {
			t.Errorf("%d K gives %d mireds, want %d", kelvin, got, mireds)
		}
	}
	if got := KelvinFromMireds(262); got != 3817 {
		t.Errorf("262 mireds gives %d K, want 3817", got)
	}
}
