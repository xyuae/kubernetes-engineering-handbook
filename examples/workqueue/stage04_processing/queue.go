// Package stage04_processing ensures only one worker owns a key at a time.
// Every successful Get must be paired with Done; this stage has no shutdown.
package stage04_processing

import "sync"

type Queue struct {
	mu                sync.Mutex
	cond              *sync.Cond
	items             []string
	dirty, processing map[string]bool
}

func New() *Queue {
	q := &Queue{dirty: make(map[string]bool), processing: make(map[string]bool)}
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
	if q.processing[key] {
		return
	}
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
	q.processing[key] = true
	return key
}

func (q *Queue) Done(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.processing, key)
	if q.dirty[key] {
		q.items = append(q.items, key)
		q.cond.Signal()
	}
}
