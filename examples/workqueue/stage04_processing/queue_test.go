package stage04_processing

import (
	"testing"
	"time"
)

func TestRequeueOnlyAfterDone(t *testing.T) {
	q := New()
	q.Add("A")
	if q.Get() != "A" {
		t.Fatal("missing A")
	}
	q.Add("A")
	q.Add("A")
	q.Add("B")
	if got := q.Get(); got != "B" {
		t.Fatal(got)
	}
	q.Done("B")
	ready := make(chan string, 1)
	go func() { ready <- q.Get() }()
	select {
	case got := <-ready:
		t.Fatalf("A delivered while in flight: %s", got)
	case <-time.After(20 * time.Millisecond):
	}
	q.Done("A")
	select {
	case got := <-ready:
		if got != "A" {
			t.Fatal(got)
		}
		q.Done(got)
	case <-time.After(time.Second):
		t.Fatal("A not requeued")
	}
}
