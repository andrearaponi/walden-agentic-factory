package clocktest

import (
	"testing"
	"time"
)

func fired(ch <-chan time.Time) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestWait_NFR5_Clock(t *testing.T) {
	start := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
	c := New(start)
	if !c.Now().Equal(start) {
		t.Fatalf("Now = %v", c.Now())
	}

	if !fired(c.After(0)) {
		t.Error("After(0) did not fire at once")
	}

	blocked := make(chan struct{})
	go func() {
		c.BlockUntil(2)
		close(blocked)
	}()
	long := c.After(10 * time.Minute) // clock-bound
	short := c.After(200 * time.Millisecond)
	<-blocked

	c.Advance(199 * time.Millisecond)
	if fired(short) || fired(long) {
		t.Error("a timer fired before its time")
	}
	c.Advance(time.Millisecond)
	if !fired(short) {
		t.Error("the short timer did not fire at its time")
	}
	if fired(long) {
		t.Error("the long timer fired early")
	}
	c.Advance(10 * time.Minute) // clock-bound
	if !fired(long) {
		t.Error("the long timer did not fire")
	}
	if got, want := c.Now(), start.Add(10*time.Minute+200*time.Millisecond); !got.Equal(want) { // clock-bound
		t.Errorf("Now = %v, want %v", got, want)
	}

	asked := c.Asked()
	if len(asked) != 3 || asked[0] != 0 || asked[1] != 10*time.Minute || asked[2] != 200*time.Millisecond { // clock-bound
		t.Errorf("Asked = %v", asked)
	}
	if n := c.Count(200 * time.Millisecond); n != 1 {
		t.Errorf("Count(200ms) = %d", n)
	}
}
