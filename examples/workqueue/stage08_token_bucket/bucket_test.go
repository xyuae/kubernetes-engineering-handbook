package stage08_token_bucket

import (
	"sync"
	"testing"
	"time"
)

func TestFutureTokenReservations(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewTokenBucket(50, 1, now)
	for i, want := range []time.Duration{0, 20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond} {
		if got := b.Reserve(now); got != want {
			t.Fatalf("reservation %d: got %s, want %s", i, got, want)
		}
	}
	if got := b.Reserve(now.Add(100 * time.Millisecond)); got != 0 {
		t.Fatalf("expected refill, got %s", got)
	}
}

func TestBurstAndRefill(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewTokenBucket(10, 3, now)
	for i := 0; i < 3; i++ {
		if wait := b.Reserve(now); wait != 0 {
			t.Fatalf("initial burst %d waited", i)
		}
	}
	if got := b.Reserve(now); got != 100*time.Millisecond {
		t.Fatalf("expected 100ms, got %s", got)
	}
	if got := b.Reserve(now.Add(time.Second)); got != 0 {
		t.Fatalf("expected refilled capacity, got %s", got)
	}
}

func TestConcurrentReservationsDistinct(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewTokenBucket(50, 1, now)
	var wg sync.WaitGroup
	const count = 100
	results := make(chan time.Duration, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- b.Reserve(now) }()
	}
	wg.Wait()
	close(results)
	seen := map[time.Duration]bool{}
	for delay := range results {
		if seen[delay] {
			t.Fatalf("duplicate reserved time: %s", delay)
		}
		seen[delay] = true
	}
	if len(seen) != count || !seen[0] || !seen[1980*time.Millisecond] {
		t.Fatalf("unexpected reservation distribution: %d", len(seen))
	}
}

func TestCombinedRetryHistory(t *testing.T) {
	q := New(time.Millisecond, 10*time.Millisecond, 50, 2)
	defer func() { q.ShutDown(); q.WaitForScheduler() }()
	q.AddRateLimited("A")
	q.AddRateLimited("B")
	q.Forget("A")
	if q.NumRequeues("A") != 0 || q.NumRequeues("B") != 1 {
		t.Fatal("Forget must only reset the selected key")
	}
}
