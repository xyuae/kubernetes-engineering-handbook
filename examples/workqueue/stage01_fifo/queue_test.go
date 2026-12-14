package stage01_fifo

import "testing"

func TestFIFOAndDuplicates(t *testing.T) {
	q := New()
	q.Add("A")
	q.Add("B")
	q.Add("A")
	for _, want := range []string{"A", "B", "A"} {
		got, ok := q.Get()
		if !ok || got != want {
			t.Fatalf("got %q %v, want %q", got, ok, want)
		}
	}
	if _, ok := q.Get(); ok {
		t.Fatal("expected empty FIFO")
	}
}
