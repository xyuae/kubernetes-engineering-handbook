// Package stage07_backoff adds per-key retry history to the standalone delayed queue.
package stage07_backoff

import (
	"sync"
	"time"

	stage06 "github.com/xyuae/kubernetes-engineering-handbook/examples/workqueue/stage06_delayed"
)

type Queue struct {
	*stage06.WorkQueue
	retryMu   sync.Mutex
	failures  map[string]int
	baseDelay time.Duration
	maxDelay  time.Duration
}

func New(baseDelay, maxDelay time.Duration) *Queue {
	if baseDelay <= 0 || maxDelay < baseDelay {
		panic("require 0 < baseDelay <= maxDelay")
	}
	return &Queue{
		WorkQueue: stage06.NewWorkQueue(),
		failures:  make(map[string]int),
		baseDelay: baseDelay,
		maxDelay:  maxDelay,
	}
}

// NextBackoff records one failure and returns a capped exponential delay.
// It separates retry policy from scheduling for composition in Stage 8.
func (q *Queue) NextBackoff(key string) time.Duration {
	q.retryMu.Lock()
	defer q.retryMu.Unlock()

	count := q.failures[key]
	if count < int(^uint(0)>>1) {
		count++
	}
	q.failures[key] = count

	delay := q.baseDelay
	for i := 1; i < count && delay < q.maxDelay; i++ {
		if delay >= q.maxDelay-delay {
			return q.maxDelay
		}
		delay *= 2
	}
	return delay
}

func (q *Queue) AddRateLimited(key string) {
	q.AddAfter(key, q.NextBackoff(key))
}

// Forget clears the retry history only. It does not cancel pending delayed
// work, remove a queued key, or interrupt an in-flight reconciliation.
func (q *Queue) Forget(key string) {
	q.retryMu.Lock()
	defer q.retryMu.Unlock()
	delete(q.failures, key)
}

func (q *Queue) NumRequeues(key string) int {
	q.retryMu.Lock()
	defer q.retryMu.Unlock()
	return q.failures[key]
}
