// Package stage05_shutdown adds graceful draining and an admission cutoff.
package stage05_shutdown

import "sync"

type Queue struct {
	mu                sync.Mutex
	cond              *sync.Cond
	items             []string
	dirty, processing map[string]bool
	shuttingDown      bool
}

func New() *Queue {
	q := &Queue{dirty: make(map[string]bool), processing: make(map[string]bool)}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *Queue) Add(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shuttingDown || q.dirty[key] {
		return
	}
	q.dirty[key] = true
	if q.processing[key] {
		return
	}
	q.items = append(q.items, key)
	q.cond.Signal()
}

func (q *Queue) Get() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for !q.shuttingDown && len(q.items) == 0 {
		q.cond.Wait()
	}
	if len(q.items) == 0 {
		return "", true
	}
	key := q.items[0]
	q.items[0] = ""
	q.items = q.items[1:]
	delete(q.dirty, key)
	q.processing[key] = true
	return key, false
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

// ShutDown wakes blocked workers and drains existing keys; it does not join workers.
func (q *Queue) ShutDown() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shuttingDown = true
	q.cond.Broadcast()
}
