// Package stage02_concurrent is a blocking concurrent FIFO; duplicates remain allowed.
package stage02_concurrent

import "sync"

type Queue struct {
	mu    sync.Mutex
	cond  *sync.Cond
	items []string
}

func New() *Queue {
	q := &Queue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *Queue) Add(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, key)
	q.cond.Signal()
}

// Get blocks until a key arrives. This stage intentionally has no shutdown API.
func (q *Queue) Get() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 {
		q.cond.Wait()
	}
	key := q.items[0]
	q.items[0] = ""
	q.items = q.items[1:]
	return key
}
