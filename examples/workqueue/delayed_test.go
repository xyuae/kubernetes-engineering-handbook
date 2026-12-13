package workqueue

import (
    "fmt"
    "sync"
    "testing"
    "time"
)

func delayedGetWithTimeout(t *testing.T, q *WorkQueue, timeout time.Duration) (string, bool) {
    t.Helper()
    type result struct { key string; stopped bool }
    received := make(chan result, 1)
    go func() {
        key, stopped := q.Get()
        received <- result{key, stopped}
    }()
    select {
    case got := <-received:
        return got.key, got.stopped
    case <-time.After(timeout):
        q.ShutDown()
        t.Fatal("timed out waiting for delayed work")
        return "", true
    }
}

func TestDelayedEarliestDeadlineWins(t *testing.T) {
    q := NewWorkQueue()
    defer func() { q.ShutDown(); q.WaitForScheduler() }()
    q.AddAfter("A", 300*time.Millisecond)
    q.AddAfter("B", 100*time.Millisecond)
    q.AddAfter("A", 40*time.Millisecond)
    q.AddAfter("A", 500*time.Millisecond) // Must not postpone A.

    key, stop := delayedGetWithTimeout(t, q, time.Second)
    if stop || key != "A" { t.Fatalf("first = %q, %v; want A", key, stop) }
    q.Done(key)
    key, stop = delayedGetWithTimeout(t, q, time.Second)
    if stop || key != "B" { t.Fatalf("second = %q, %v; want B", key, stop) }
    q.Done(key)

    q.mu.Lock()
    remaining := len(q.delayed)
    q.mu.Unlock()
    if remaining != 0 { t.Fatalf("heap has %d pending entries", remaining) }
}

func TestDelayedDuringProcessing(t *testing.T) {
    q := NewWorkQueue()
    defer func() { q.ShutDown(); q.WaitForScheduler() }()
    q.Add("A")
    key, stop := q.Get()
    if stop || key != "A" { t.Fatal("expected A") }
    q.AddAfter("A", 30*time.Millisecond)

    // Wait until the scheduler has marked the in-flight key dirty.
    deadline := time.After(time.Second)
    for {
        q.mu.Lock()
        dirty, processing := q.dirty["A"], q.processing["A"]
        q.mu.Unlock()
        if dirty && processing { break }
        select {
        case <-deadline: t.Fatal("A was not marked dirty")
        case <-time.After(time.Millisecond):
        }
    }

    q.Done("A")
    key, stop = delayedGetWithTimeout(t, q, time.Second)
    if stop || key != "A" { t.Fatalf("requeued %q, %v", key, stop) }
    q.Done(key)
}

func TestDelayedImmediateAndShutdown(t *testing.T) {
    q := NewWorkQueue()
    q.AddAfter("now", 0)
    q.AddAfter("later", time.Hour)
    q.ShutDown()
    q.AddAfter("rejected", 0)
    q.AddAfter("too-late", time.Second)
    q.ShutDown() // Idempotent.
    q.WaitForScheduler()

    key, stop := q.Get()
    if stop || key != "now" { t.Fatalf("got %q, %v; want now", key, stop) }
    q.Done(key)
    if _, stop := q.Get(); !stop { t.Fatal("queue should be fully drained") }
}

func TestDelayedManyConcurrentProducers(t *testing.T) {
    q := NewWorkQueue()
    var wg sync.WaitGroup
    for i := 0; i < 100; i++ {
        wg.Add(1)
        go func(i int) {
            defer wg.Done()
            q.AddAfter(fmt.Sprintf("key-%d", i%10), time.Hour+time.Duration(i)*time.Second)
        }(i)
    }
    wg.Wait()

    q.mu.Lock()
    heapLength, indexLength := len(q.delayed), len(q.delayedByKey)
    q.mu.Unlock()
    if heapLength != 10 || indexLength != 10 {
        t.Fatalf("heap=%d map=%d; want 10 each", heapLength, indexLength)
    }

    q.ShutDown()
    q.WaitForScheduler()
}

func TestDelayedSchedulerWakesFromEmptyHeap(t *testing.T) {
    q := NewWorkQueue()
    defer func() { q.ShutDown(); q.WaitForScheduler() }()
    q.AddAfter("only", 25*time.Millisecond)
    key, stop := delayedGetWithTimeout(t, q, time.Second)
    if stop || key != "only" { t.Fatalf("got %q, %v", key, stop) }
    q.Done(key)
}
