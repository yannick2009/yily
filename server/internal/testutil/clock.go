package testutil

import (
	"sync"
	"time"
)

// FakeClock is a simple implementation of a clock that allows manual control over the current time. It is useful for testing time-dependent code without relying on the actual system clock.
type FakeClock struct {
	mu  sync.Mutex // mu protects access to the now field, ensuring that concurrent calls to Now and Advance are safe.
	now time.Time  // now holds the current time of the fake clock. It is initialized to a specific start time and can be advanced manually.
}

// NewFakeClock creates a new FakeClock initialized to the specified start time. It is safe to use in tests that require control over the current time.
func NewFakeClock(start time.Time) *FakeClock {
	return &FakeClock{
		now: start,
	}
}

// Now returns the current time of the fake clock. It is safe to call from multiple goroutines.
// Note: The returned time is a copy, so it cannot be modified to affect the clock's state.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward by the specified duration. It is safe to call from multiple goroutines.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
