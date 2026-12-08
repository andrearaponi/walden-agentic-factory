// Package clocktest is a clock that a test controls: time passes only when the
// test says so.
package clocktest

import (
	"sync"
	"time"
)

// Clock gives Now and After to code under test.
type Clock struct {
	mu      sync.Mutex
	changed *sync.Cond
	now     time.Time
	waiting []timer
	asked   []time.Duration
}

type timer struct {
	at time.Time
	ch chan time.Time
}

// New returns a clock that stands at now.
func New(now time.Time) *Clock {
	c := &Clock{now: now}
	c.changed = sync.NewCond(&c.mu)
	return c
}

// Now returns the time of the clock.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After returns a channel that gets the time once the clock has advanced by d,
// at once when d is not positive.
func (c *Clock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.asked = append(c.asked, d)
	if d <= 0 {
		ch <- c.now
	} else {
		c.waiting = append(c.waiting, timer{at: c.now.Add(d), ch: ch})
	}
	c.changed.Broadcast()
	return ch
}

// Advance moves the clock by d and fires the timers that are due.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	var left []timer
	for _, t := range c.waiting {
		if t.at.After(c.now) {
			left = append(left, t)
			continue
		}
		t.ch <- c.now
	}
	c.waiting = left
	c.changed.Broadcast()
}

// BlockUntil returns once n timers wait on the clock.
func (c *Clock) BlockUntil(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.waiting) < n {
		c.changed.Wait()
	}
}

// Asked returns the durations that After was called with, in order.
func (c *Clock) Asked() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.asked...)
}

// Count returns how many times After was called with d.
func (c *Clock) Count(d time.Duration) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, asked := range c.asked {
		if asked == d {
			n++
		}
	}
	return n
}
