package stage07_backoff

import (
	"sync"
	"testing"
	"time"
)

func TestBackoffCapAndForget(t *testing.T) {
	q := New(time.Second, 5*time.Second)
	defer func() { q.ShutDown(); q.WaitForScheduler() }()
	for i, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second} {
		if got := q.NextBackoff("A"); got != want {
			t.Fatalf("failure %d: got %s, want %s", i+1, got, want)
		}
	}
	q.NextBackoff("B")
	q.Forget("A")
	q.Forget("unknown")
	if q.NumRequeues("A") != 0 || q.NumRequeues("B") != 1 {
		t.Fatal("Forget reset the wrong key")
	}
	if got := q.NextBackoff("A"); got != time.Second {
		t.Fatalf("next failure after Forget = %s", got)
	}
}

func TestConcurrentFailureHistory(t *testing.T) {
	q := New(time.Millisecond, 10*time.Millisecond)
	defer func() { q.ShutDown(); q.WaitForScheduler() }()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); q.NextBackoff("A") }()
	}
	wg.Wait()
	if got := q.NumRequeues("A"); got != 100 {
		t.Fatalf("got %d retries", got)
	}
}

func TestWorkerFailsTwiceThenSucceeds(t *testing.T) {
	q := New(time.Millisecond, 10*time.Millisecond)
	defer func() { q.ShutDown(); q.WaitForScheduler() }()
	q.Add("A")
	completed := make(chan struct{})
	go func() {
		defer close(completed)
		for attempt := 1; attempt <= 3; attempt++ {
			key, stop := q.Get()
			if stop {
				return
			}
			func() {
				defer q.Done(key)
				if attempt < 3 {
					q.AddRateLimited(key)
					return
				}
				q.Forget(key)
			}()
		}
	}()
	select {
	case <-completed:
	case <-time.After(time.Second):
		t.Fatal("worker timed out")
	}
	if got := q.NumRequeues("A"); got != 0 {
		t.Fatalf("expected retry history reset, got %d", got)
	}
}
