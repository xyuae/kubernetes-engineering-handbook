// Package workqueue implements a small, educational Kubernetes-style workqueue.
// It is not a substitute for the upstream client-go workqueue.
package workqueue

import "sync"

type WorkQueue struct {
    mu sync.Mutex
    cond *sync.Cond
    queue []string
    dirty map[string]bool
    processing map[string]bool
    shuttingDown bool
}

func NewWorkQueue() *WorkQueue {
    q := &WorkQueue{
        dirty: make(map[string]bool),
        processing: make(map[string]bool),
    }
    q.cond = sync.NewCond(&q.mu)
    return q
}

// Add marks a key for reconciliation. Duplicate outstanding keys are coalesced.
func (q *WorkQueue) Add(key string) {
    q.mu.Lock()
    defer q.mu.Unlock()

    if q.shuttingDown || q.dirty[key] {
        return
    }
    q.dirty[key] = true
    if q.processing[key] {
        return
    }
    q.queue = append(q.queue, key)
    q.cond.Signal()
}

// Get returns a key for exclusive processing.
// done is true only when shutdown has begun and no queued keys remain.
func (q *WorkQueue) Get() (key string, shutdown bool) {
    q.mu.Lock()
    defer q.mu.Unlock()

    for !q.shuttingDown && len(q.queue) == 0 {
        q.cond.Wait()
    }
    if len(q.queue) == 0 {
        return "", true
    }
    key = q.queue[0]
    q.queue[0] = "" // Avoid retaining the popped string in the backing array.
    q.queue = q.queue[1:]
    delete(q.dirty, key)
    q.processing[key] = true
    return key, false
}

// Done finishes one Get. Changes received during processing are requeued.
func (q *WorkQueue) Done(key string) {
    q.mu.Lock()
    defer q.mu.Unlock()

    delete(q.processing, key)
    if q.dirty[key] {
        q.queue = append(q.queue, key)
        q.cond.Signal()
    }
}

// ShutDown stops accepting work and wakes idle workers.
// Pending keys can still be retrieved and processed.
func (q *WorkQueue) ShutDown() {
    q.mu.Lock()
    defer q.mu.Unlock()

    q.shuttingDown = true
    q.cond.Broadcast()
}
