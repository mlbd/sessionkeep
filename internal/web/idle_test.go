package web

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// fakeClock is a clock the test moves by hand.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func idleServer(t *testing.T) (*Server, *fakeClock, chan error) {
	t.Helper()
	s, err := Listen(func([]string, []byte) ([]byte, []byte, int) { return nil, nil, 0 }, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	clock := &fakeClock{t: time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)}
	s.now, s.idleTick = clock.now, time.Millisecond
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	s.StopWhenIdle(time.Minute)
	return s, clock, done
}

func stopped(done chan error) bool {
	select {
	case <-done:
		return true
	case <-time.After(200 * time.Millisecond):
		return false
	}
}

func TestBackgroundDashboardStopsWhenIdle(t *testing.T) {
	t.Run("no requests", func(t *testing.T) {
		_, clock, done := idleServer(t)
		clock.add(59 * time.Second)
		if stopped(done) {
			t.Fatal("stopped before the idle time")
		}
		clock.add(2 * time.Second)
		if !stopped(done) {
			t.Fatal("still serving after 61 s without a request")
		}
	})
	t.Run("a request moves the stop", func(t *testing.T) {
		s, clock, done := idleServer(t)
		clock.add(30 * time.Second)
		resp, err := http.Get("http://" + s.Addr().String() + "/")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		clock.add(31 * time.Second) // 61 s after the start, 31 s after the request
		if stopped(done) {
			t.Fatal("stopped although a request came 31 s ago")
		}
		clock.add(30 * time.Second) // 91 s
		if !stopped(done) {
			t.Fatal("still serving 61 s after the last request")
		}
	})
}
