package stage03_deduplication

import (
	"testing"
	"time"
)

func TestPendingKeyDeduplicated(t *testing.T) {
	q := New()
	q.Add("A")
	q.Add("A")
	q.Add("B")
	q.Add("A")
	result := make(chan string, 2)
	go func() { result <- q.Get(); result <- q.Get() }()
	for _, want := range []string{"A", "B"} {
		select {
		case got := <-result:
			if got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("Get blocked")
		}
	}
}

func TestAnotherAddAfterGetIsAllowed(t *testing.T) {
	q := New()
	q.Add("A")
	if q.Get() != "A" {
		t.Fatal("missing A")
	}
	q.Add("A")
	if q.Get() != "A" {
		t.Fatal("missing re-added A")
	}
}
