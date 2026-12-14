// Package stage03_deduplication deduplicates pending keys but does NOT
// prevent overlapping processing after a key has left the FIFO.
package stage03_deduplication

import "sync"

type Queue struct {
	mu    sync.Mutex
	cond  *sync.Cond
	items []string
	dirty map[string]bool
}

func New() *Queue {
	q := &Queue{dirty: make(map[string]bool)}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *Queue) Add(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.dirty[key] {
		return
	}
	q.dirty[key] = true
	q.items = append(q.items, key)
	q.cond.Signal()
}

func (q *Queue) Get() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 {
		q.cond.Wait()
	}
	key := q.items[0]
	q.items[0] = ""
	q.items = q.items[1:]
	delete(q.dirty, key)
	return key
}
