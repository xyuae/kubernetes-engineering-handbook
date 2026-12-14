package workqueue

import (
	"testing"
	"time"
)

// These annotated tests accompany Chapter 1's "Testing a Workqueue in Go" lesson.
// They intentionally begin with synchronous operations before introducing
// a goroutine, a channel, and a bounded wait.

// TestSingleKey is an Arrange / Act / Assert example.
func TestSingleKey(t *testing.T) {
	// Arrange: start with a clean queue.
	q := NewWorkQueue()
	defer func() {
		q.ShutDown()
		q.WaitForScheduler()
	}()

	// Act: add one resource and retrieve it.
	q.Add("A")
	key, shutdown := q.Get()

	// Assert: Get returns the inserted key and not a shutdown signal.
	if shutdown || key != "A" {
		t.Fatalf("Get() = (%q, %v); want (%q, false)", key, shutdown, "A")
	}

	// Finish processing. Each successful Get must be matched by Done.
	q.Done(key)
}

// TestDeduplicationExplained demonstrates how to test the absence of a
// second queued key without calling a blocking Get on an empty, running queue.
func TestDeduplicationExplained(t *testing.T) {
	q := NewWorkQueue()
	defer func() {
		q.ShutDown()
		q.WaitForScheduler()
	}()

	q.Add("A")
	q.Add("A") // Should be coalesced with the pending A.

	key, shutdown := q.Get()
	if shutdown || key != "A" {
		t.Fatalf("first Get() = (%q, %v); want (%q, false)", key, shutdown, "A")
	}
	q.Done(key)

	// Once shutdown begins, an empty Get returns promptly instead of waiting.
	q.ShutDown()
	key, shutdown = q.Get()
	if !shutdown || key != "" {
		t.Fatalf("second Get() = (%q, %v); want (%q, true)", key, shutdown, "")
	}
}

// TestWorkerReceivesOtherKey first holds A in processing. A second worker
// must receive B instead of a second concurrent copy of A.
func TestWorkerReceivesOtherKey(t *testing.T) {
	q := NewWorkQueue()
	defer func() {
		q.ShutDown()
		q.WaitForScheduler()
	}()

	q.Add("A")
	first, shutdown := q.Get()
	if shutdown || first != "A" {
		t.Fatalf("first Get() = (%q, %v); want A", first, shutdown)
	}

	// A receives a new event, but is still owned by the first worker.
	q.Add("A")
	q.Add("B")

	// Put the second worker's result into a channel for the test to assert.
	type result struct {
		key      string
		shutdown bool
	}
	received := make(chan result, 1)
	go func() {
		key, stopped := q.Get()
		received <- result{key: key, shutdown: stopped}
		if !stopped {
			q.Done(key)
		}
	}()

	select {
	case got := <-received:
		if got.shutdown || got.key != "B" {
			t.Fatalf("second worker = (%q, %v); want B", got.key, got.shutdown)
		}
	case <-time.After(time.Second):
		// Deferred shutdown releases a worker blocked in Get.
		t.Fatal("second worker did not receive B")
	}

	// Releasing A makes its update eligible for another reconciliation.
	q.Done(first)
	key, stopped := q.Get()
	if stopped || key != "A" {
		t.Fatalf("requeued Get() = (%q, %v); want A", key, stopped)
	}
	q.Done(key)
}
