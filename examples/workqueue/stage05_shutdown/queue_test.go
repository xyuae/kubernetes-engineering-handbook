package stage05_shutdown

import (
	"testing"
	"time"
)

func TestDrainAndRejectNewWork(t *testing.T) {
	q := New()
	q.Add("A")
	q.Add("B")
	q.ShutDown()
	q.Add("C")
	for _, want := range []string{"A", "B"} {
		got, stop := q.Get()
		if stop || got != want {
			t.Fatalf("got %s %v want %s", got, stop, want)
		}
		q.Done(got)
	}
	if _, stop := q.Get(); !stop {
		t.Fatal("expected shutdown")
	}
}

func TestRedirtyBeforeShutdownStillDrains(t *testing.T) {
	q := New()
	q.Add("A")
	key, _ := q.Get()
	q.Add("A")
	q.ShutDown()
	q.Done(key)
	got, stop := q.Get()
	if stop || got != "A" {
		t.Fatalf("got %q %v", got, stop)
	}
	q.Done(got)
	if _, stop = q.Get(); !stop {
		t.Fatal("expected drained")
	}
}

func TestBlockedWorkerExits(t *testing.T) {
	q := New()
	done := make(chan bool, 1)
	go func() {
		_, stop := q.Get()
		done <- stop
	}()
	q.ShutDown()
	select {
	case stop := <-done:
		if !stop {
			t.Fatal("not stopped")
		}
	case <-time.After(time.Second):
		t.Fatal("Get stuck")
	}
}
