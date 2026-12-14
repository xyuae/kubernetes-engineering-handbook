package stage08_token_bucket

import (
	"time"

	stage07 "github.com/xyuae/kubernetes-engineering-handbook/examples/workqueue/stage07_backoff"
)

// Queue combines two scheduling policies; it is NOT a strict API QPS limiter.
// Ordinary Add calls bypass this policy, as do downstream requests made by
// an already-running reconciliation.
type Queue struct {
	*stage07.Queue
	bucket *TokenBucket
	now    func() time.Time
}

func New(baseDelay, maxDelay time.Duration, rate float64, burst int) *Queue {
	now := time.Now
	return &Queue{
		Queue:  stage07.New(baseDelay, maxDelay),
		bucket: NewTokenBucket(rate, burst, now()),
		now:    now,
	}
}

func (q *Queue) AddRateLimited(key string) {
	backoff := q.NextBackoff(key)
	shared := q.bucket.Reserve(q.now())
	if shared > backoff {
		backoff = shared
	}
	q.AddAfter(key, backoff)
}
