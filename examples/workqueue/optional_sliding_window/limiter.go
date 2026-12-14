// Package optional_sliding_window demonstrates strict in-process rolling
// request admission, separate from delayed retry scheduling.
package optional_sliding_window

import (
	"sync"
	"time"
)

type Limiter struct {
	mu       sync.Mutex
	window   time.Duration
	limit    int
	requests map[string][]time.Time
}

func New(window time.Duration, limit int) *Limiter {
	if window <= 0 || limit <= 0 {
		panic("window and limit must be positive")
	}
	return &Limiter{window: window, limit: limit, requests: make(map[string][]time.Time)}
}

// Allow enforces at most limit admissions per tenant inside (now-window, now].
// Callers must provide nondecreasing time values for a given tenant.
func (l *Limiter) Allow(tenant string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.requests[tenant]
	cutoff := now.Add(-l.window)
	index := 0
	for index < len(recent) && !recent[index].After(cutoff) {
		index++
	}
	recent = recent[index:]
	if len(recent) >= l.limit {
		l.requests[tenant] = recent
		return false
	}
	l.requests[tenant] = append(recent, now)
	return true
}

// Cleanup reclaims idle tenant entries; the caller must invoke it.
func (l *Limiter) Cleanup(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	for tenant, recent := range l.requests {
		index := 0
		for index < len(recent) && !recent[index].After(cutoff) {
			index++
		}
		if index == len(recent) {
			delete(l.requests, tenant)
		} else {
			l.requests[tenant] = recent[index:]
		}
	}
}
