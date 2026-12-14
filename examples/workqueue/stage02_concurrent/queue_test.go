package stage02_concurrent

import (
	"sync"
	"testing"
	"time"
)

func TestBlockingGetAndConcurrentProducers(t *testing.T) {
	q := New()
	result := make(chan string, 1)
	go func() { result <- q.Get() }()
	select {
	case <-result:
		t.Fatal("Get returned before Add")
	case <-time.After(15 * time.Millisecond):
	}
	q.Add("first")
	select {
	case got := <-result:
		if got != "first" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("Get did not wake")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Add("same")
		}()
	}
	wg.Wait()
	for i := 0; i < 20; i++ {
		if got := q.Get(); got != "same" {
			t.Fatal(got)
		}
	}
}
