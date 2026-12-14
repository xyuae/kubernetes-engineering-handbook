# Optional advanced exercise — Sliding-window rate limiting

This optional lesson extends the [rate-limited workqueue chapter](06-rate-limited-workqueue.md) with an **API-admission** algorithm, not another delayed scheduler.

| Algorithm | Guarantee | State per key | Boundary behavior |
| --- | --- | --- | --- |
| Token bucket | Average rate with configurable burst | O(1) | Can burst after idleness |
| Fixed-window counter | Limit per wall-clock interval | O(1) | Two bursts can straddle a boundary |
| Sliding-window log | Exact count within any rolling interval | O(admitted events in window) | Strict rolling count |
| Sliding-window counter | Approximate rolling count | O(1) | Boundary approximation |

## Build a sliding-window log

The [runnable implementation](../../examples/workqueue/optional_sliding_window/limiter.go) and [tests](../../examples/workqueue/optional_sliding_window/limiter_test.go) implement independent per-tenant histories and an explicit Cleanup method.

~~~go
type Limiter struct {
    mu sync.Mutex
    window time.Duration
    limit int
    requests map[string][]time.Time
}

func (l *Limiter) Allow(tenant string, now time.Time) bool {
    // Prune timestamps at or before now-window.
    // Reject when limit admitted events remain.
    // Otherwise record now and admit.
}
~~~

The active interval is **(now-window, now]**. Provide a deterministic now for testing and assume timestamps are nondecreasing for each tenant. Check and append while holding the same mutex.

**Exercise:** With a one-second window and limit two, tenant A requests at 0ms, 100ms, 999ms and 1000ms. Which requests are allowed?

<details>
<summary>Show suggested answer</summary>

Allow 0ms and 100ms, reject 999ms, then allow 1000ms. At the exact 1000ms boundary the 0ms event is no longer in (0ms,1000ms].

</details>

**Exercise:** Why must checking and recording the request be one critical section?

<details>
<summary>Show suggested answer</summary>

Two callers might simultaneously see one open slot and both admit. The mutex ensures one request claims that slot before the next caller checks.

</details>

## Clean up and scale

An idle tenant can occupy the requests map forever unless stale histories are removed. The reference exposes Cleanup(now); the caller decides when to invoke it. The example does not enforce a global memory cap, nor shared quotas across replicas.

**Exercise:** How would you handle a million tenants that each send one request and never return?

<details>
<summary>Show suggested answer</summary>

Expire old timestamps and delete idle tenants using periodic cleanup or TTL eviction. Bound memory and consider an approximate counter if strict accuracy is unnecessary. Multiple processes need coordinated admission if their quotas are global.

</details>

~~~bash
go test ./examples/workqueue/optional_sliding_window -v
go test -race ./examples/workqueue/optional_sliding_window
~~~

Sliding-window API admission does not replace processing ownership, backoff, delayed scheduling, or Forget. Hierarchical and distributed rate limiting remain later-chapter topics.
