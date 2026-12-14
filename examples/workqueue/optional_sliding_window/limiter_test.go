package optional_sliding_window

import (
	"sync"
	"testing"
	"time"
)

func TestRollingWindowAndSeparateTenants(t *testing.T) {
	l := New(time.Second, 2)
	now := time.Unix(0, 0)
	if !l.Allow("A", now) || !l.Allow("A", now.Add(100*time.Millisecond)) {
		t.Fatal("initial requests rejected")
	}
	if l.Allow("A", now.Add(999*time.Millisecond)) {
		t.Fatal("rolling limit exceeded")
	}
	if !l.Allow("B", now.Add(999*time.Millisecond)) {
		t.Fatal("tenant B incorrectly limited")
	}
	if !l.Allow("A", now.Add(time.Second)) {
		t.Fatal("boundary request should be admitted")
	}
}

func TestCleanupExpiredTenants(t *testing.T) {
	l := New(time.Second, 1)
	now := time.Unix(0, 0)
	l.Allow("A", now)
	l.Allow("B", now)
	l.Cleanup(now.Add(2 * time.Second))
	if got := len(l.requests); got != 0 {
		t.Fatalf("retained %d idle tenants", got)
	}
}

func TestConcurrentAdmissionIsAtomic(t *testing.T) {
	l := New(time.Second, 10)
	now := time.Unix(0, 0)
	var wg sync.WaitGroup
	allowed := make(chan bool, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); allowed <- l.Allow("A", now) }()
	}
	wg.Wait()
	close(allowed)
	count := 0
	for ok := range allowed {
		if ok {
			count++
		}
	}
	if count != 10 {
		t.Fatalf("admitted %d instead of 10", count)
	}
}
