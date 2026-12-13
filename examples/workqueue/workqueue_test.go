package workqueue

import (
    "sync"
    "testing"
    "time"
)

func TestDeduplication(t *testing.T) {
    q := NewWorkQueue()
    q.Add("A")
    q.Add("A")
    key, stop := q.Get()
    if stop || key != "A" { t.Fatalf("Get() = %q, %v", key, stop) }
    q.Done(key)
    q.ShutDown()
    if _, stop := q.Get(); !stop { t.Fatal("duplicate key remained queued") }
}

func TestRequeueUpdateDuringProcessing(t *testing.T) {
    q := NewWorkQueue()
    q.Add("A")
    key, stop := q.Get()
    if stop || key != "A" { t.Fatalf("first Get() = %q, %v", key, stop) }
    q.Add("A")
    q.Add("A")
    q.Done("A")
    q.ShutDown()
    key, stop = q.Get()
    if stop || key != "A" { t.Fatalf("requeue Get() = %q, %v", key, stop) }
    q.Done(key)
    if _, stop := q.Get(); !stop { t.Fatal("duplicate requeued item") }
}

func TestExclusiveProcessing(t *testing.T) {
    q := NewWorkQueue()
    q.Add("A")
    first, stop := q.Get()
    if stop || first != "A" { t.Fatal("expected first A") }

    result := make(chan string, 1)
    go func() {
        key, stopped := q.Get()
        if !stopped {
            result <- key
            q.Done(key)
        }
        close(result)
    }()

    q.Add("A")
    q.Add("B")
    select {
    case key := <-result:
        if key != "B" { t.Fatalf("expected B, got %q", key) }
    case <-time.After(time.Second):
        t.Fatal("worker did not receive B")
    }

    q.Done(first)
    q.ShutDown()
    key, stopped := q.Get()
    if stopped || key != "A" { t.Fatalf("expected requeued A; got %q %v", key, stopped) }
    q.Done(key)
    if _, stopped := q.Get(); !stopped { t.Fatal("expected shutdown") }
}

func TestShutdownDrainsAndRejectsNewWork(t *testing.T) {
    q := NewWorkQueue()
    q.Add("A")
    q.ShutDown()
    q.Add("B")
    key, stopped := q.Get()
    if stopped || key != "A" { t.Fatalf("expected pending A; got %q %v", key, stopped) }
    q.Done(key)
    if _, stopped := q.Get(); !stopped { t.Fatal("expected shutdown after drain") }
}

func TestShutdownWakesBlockedGet(t *testing.T) {
    q := NewWorkQueue()
    done := make(chan bool, 1)
    go func() {
        _, stopped := q.Get()
        done <- stopped
    }()
    q.ShutDown()
    select {
    case stopped := <-done:
        if !stopped { t.Fatal("expected shutdown") }
    case <-time.After(time.Second):
        t.Fatal("blocked Get did not wake up")
    }
}

func TestConcurrentProducers(t *testing.T) {
    q := NewWorkQueue()
    var wg sync.WaitGroup
    for i := 0; i < 20; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for j := 0; j < 50; j++ {
                q.Add("same-key")
            }
        }()
    }
    wg.Wait()
    q.ShutDown()
    key, stopped := q.Get()
    if stopped || key != "same-key" { t.Fatalf("expected same-key; got %q %v", key, stopped) }
    q.Done(key)
    if _, stopped := q.Get(); !stopped { t.Fatal("duplicate keys were queued") }
}
