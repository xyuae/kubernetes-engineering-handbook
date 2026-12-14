// Package stage08_token_bucket combines backoff with shared retry reservations.
package stage08_token_bucket

import (
	"math"
	"sync"
	"time"
)

// TokenBucket lazily refills; negative balance represents future reservations.
type TokenBucket struct {
	mu         sync.Mutex
	tokens     float64
	rate       float64
	burst      float64
	lastRefill time.Time
}

func NewTokenBucket(rate float64, burst int, now time.Time) *TokenBucket {
	if rate <= 0 || math.IsInf(rate, 0) || math.IsNaN(rate) || burst < 1 {
		panic("invalid token bucket configuration")
	}
	return &TokenBucket{
		tokens:     float64(burst),
		rate:       rate,
		burst:      float64(burst),
		lastRefill: now,
	}
}

// Reserve consumes one unit of present or future capacity and returns a delay.
// It never sleeps; the supplied timestamp makes tests deterministic.
func (b *TokenBucket) Reserve(now time.Time) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()

	if now.After(b.lastRefill) {
		elapsed := now.Sub(b.lastRefill).Seconds()
		b.tokens = math.Min(b.burst, b.tokens+elapsed*b.rate)
		b.lastRefill = now
	}
	b.tokens--
	if b.tokens >= 0 {
		return 0
	}
	return time.Duration(math.Ceil(-b.tokens / b.rate * float64(time.Second)))
}
