# 1.10 — Building a Rate-Limited Workqueue

**Reader outcomes:** Implement per-key exponential retries, reset retry history, reserve aggregate retry capacity, and distinguish rate limiting from a bounded worker pool. These are **educational, in-process** examples, not production replacements for client-go.

Prerequisites: [queue state and shutdown](02-concurrent-queue.md), [heap-based delays](03-delayed-workqueue.md). Start with our new [independent Stage 6 snapshot](../../examples/workqueue/stage06_delayed/workqueue.go) and its [tests](../../examples/workqueue/stage06_delayed/delayed_test.go); Stage 6 preserves the original reference implementation in a separate runnable directory.

## 1.10.1 Three separate bottlenecks

| Mechanism | Protects | Does not guarantee |
| --- | --- | --- |
| Per-key exponential backoff | One failing key from retrying too often | Aggregate requests from thousands of distinct failing keys |
| Shared token bucket | Average *retry scheduling* rate, with a permitted burst | Strict downstream API QPS across all ordinary events |
| Bounded workers | Maximum simultaneous reconciliations | Requests per second or bounded pending-key memory |

**Question:** Why can 20 workers still overwhelm an API that permits 50 requests/second?

<details>
<summary>Show suggested answer</summary>

Workers limit concurrency, not throughput. If operations finish very quickly, those same 20 workers can initiate far more than 50 requests per second. A downstream admission limiter must cover every request path, not just the retry scheduler.

</details>

## 1.10.2 Stage 7 — Exponential backoff and Forget

[Stage 7's runnable implementation](../../examples/workqueue/stage07_backoff/queue.go) wraps the delayed Stage 6 queue. It adds a mutex-protected failure-count map and reuses the existing scheduler.

~~~go
func (q *Queue) AddRateLimited(key string) {
    q.AddAfter(key, q.NextBackoff(key))
}
~~~

For the n-th consecutive failure, use delay = min(maxDelay, baseDelay × 2^(n−1)). With base 1s and max 5s, delays are **1s, 2s, 4s, 5s, 5s...**. The implementation avoids overflowing time.Duration when doubling and retains the retry count until explicitly reset.

**Forget deletes retry history, not queued work.** It neither cancels already scheduled deadlines nor interrupts processing. See [Stage 7 tests](../../examples/workqueue/stage07_backoff/queue_test.go) for retry caps, unknown keys, concurrent updates, and two transient failures followed by success.

**Exercise:** Implement thread-safe Forget and NumRequeues on a map of failure counts. Why must the read-only lookup lock?

<details>
<summary>Show suggested answer</summary>

~~~go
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
~~~

Concurrent Go map reads and writes require synchronization. Deleting an absent key is harmless. A missing map entry reads as zero.

</details>

## 1.10.3 Complete retrying worker loop

~~~go
for {
    key, shutdown := q.Get()
    if shutdown {
        return
    }
    func() {
        defer q.Done(key)
        if err := reconcile(key); err != nil {
            q.AddRateLimited(key)
            return
        }
        q.Forget(key)
    }()
}
~~~

The inner function ensures **Done runs after each key**, not when the entire worker exits. Start a fixed number of such worker goroutines and join them separately during shutdown. The [Stage 8 bounded-worker test](../../examples/workqueue/stage08_token_bucket/worker_test.go) illustrates a fixed concurrency limit. A real controller also classifies permanent and transient errors.

**Question:** Why do we still need Done after scheduling a retry?

<details>
<summary>Show suggested answer</summary>

Get marks the key as processing. If the delayed retry becomes due during processing, Add marks it dirty; Done releases processing ownership and makes that dirty key eligible again. Without Done, the key can remain stuck.

</details>

## 1.10.4 Stage 8 — Shared token-bucket reservations

[Stage 8's token bucket](../../examples/workqueue/stage08_token_bucket/bucket.go) stores a token balance, refill rate, burst cap, last-refill timestamp, and mutex. It lazily refills on Reserve rather than running another goroutine. Reserve returns a delay without sleeping.

~~~go
if now.After(b.lastRefill) {
    elapsed := now.Sub(b.lastRefill).Seconds()
    b.tokens = math.Min(b.burst, b.tokens+elapsed*b.rate)
    b.lastRefill = now
}
b.tokens--
if b.tokens >= 0 {
    return 0
}
return time.Duration(math.Ceil(-b.tokens / b.rate * float64(time.Second)))
~~~

**Negative balances represent future reservations.** With a 50-token/second refill rate and no tokens left, three simultaneous callers reserve approximately 20ms, 40ms and 60ms, not three identical 20ms waits. An injected clock makes the [bucket tests](../../examples/workqueue/stage08_token_bucket/bucket_test.go) deterministic.

**Question:** Why would returning 20ms for every concurrent empty-bucket call defeat the limiter?

<details>
<summary>Show suggested answer</summary>

Every retry would be scheduled for the same instant. Reserving future refill capacity under the mutex creates distinct due times instead of accidentally admitting a burst that exceeded the budget.

</details>

The [combined queue](../../examples/workqueue/stage08_token_bucket/queue.go) computes both delays and schedules the maximum:

~~~go
backoff := q.NextBackoff(key)
shared := q.bucket.Reserve(q.now())
if shared > backoff {
    backoff = shared
}
q.AddAfter(key, backoff)
~~~

**Accuracy boundary:** This is *retry scheduling* rate limiting, not guaranteed downstream QPS. A long per-key backoff can consume bucket capacity before the actual request executes. Other events and worker contention can shift the execution time; ordinary Add does not acquire a token. Duplicate AddRateLimited calls can consume multiple reservations for a key, and the delayed queue may retain an earlier deadline for that same key. Enforce true downstream admission **at the API-call boundary**, including ordinary and retry work; use distributed coordination for cross-process quotas.

**Question:** If backoff is 8 seconds and the bucket returns 200ms, when is the key eligible?

<details>
<summary>Show suggested answer</summary>

After 8 seconds for this request, assuming there is no earlier pending deadline for the same key. Eligibility does not guarantee immediate worker execution or downstream API admission.

</details>

## 1.10.5 Scaling and lifecycle

- Retry counters use O(F) memory for F distinct remembered keys, **not** one record per failure. Forget and resource-delete cleanup reclaim state.
- Delayed heap/index storage is O(D) for D distinct delayed keys; inserts/removals are O(log D).
- W workers bound active reconciliations, but do not bound ready-queue size or aggregate API rate.
- Shutdown drains already-ready keys and cancels not-yet-eligible delayed keys. WaitForScheduler does not join workers.
- The queue, retry counts and token bucket are in-memory and process-local. Restarts lose their state; real controllers use desired-state sources, relists and events for recovery.

**Exercise:** How could you apply a strict API quota to both new informer events and retries?

<details>
<summary>Show suggested answer</summary>

Apply admission immediately before each downstream request, regardless of how the key arrived. Do not hold the queue mutex while waiting. Support cancellation; test concurrency, bursts and sustained throughput. Multi-instance quotas require coordination across controller replicas.

</details>

Run and verify:

~~~bash
go test ./examples/workqueue/stage06_delayed -v
go test ./examples/workqueue/stage07_backoff -v
go test ./examples/workqueue/stage08_token_bucket -v
go test -race ./examples/workqueue/...
~~~

**Next:** [Optional advanced exercise: sliding-window limiting](07-sliding-window-exercise.md).
