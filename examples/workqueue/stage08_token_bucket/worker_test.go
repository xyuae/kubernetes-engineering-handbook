package stage08_token_bucket

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Bounded workers constrain in-flight reconciliation, not downstream QPS.
func TestBoundedReconciliationWorkers(t *testing.T) {
	const workers = 4
	q := New(time.Millisecond, 10*time.Millisecond, 100, 10)
	var running, peak, finished atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				key, stopped := q.Get()
				if stopped {
					return
				}
				func() {
					defer q.Done(key)
					n := running.Add(1)
					for {
						old := peak.Load()
						if n <= old || peak.CompareAndSwap(old, n) {
							break
						}
					}
					time.Sleep(time.Millisecond)
					running.Add(-1)
					q.Forget(key)
					finished.Add(1)
				}()
			}
		}()
	}
	for i := 0; i < 20; i++ {
		q.Add(string(rune('A' + i)))
	}
	deadline := time.After(3 * time.Second)
	for finished.Load() < 20 {
		select {
		case <-deadline:
			t.Fatal("workers did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	q.ShutDown()
	q.WaitForScheduler()
	wg.Wait()
	if got := peak.Load(); got > workers {
		t.Fatalf("peak %d > %d", got, workers)
	}
}
