# 1.8 — Building a Delayed Workqueue

The concurrent workqueue from [Section 1.3–1.7](02-concurrent-queue.md) guarantees deduplication and exclusive per-key processing. However, it cannot express a common controller requirement: **retry this resource later**.

When an API call fails transiently, re-enqueuing immediately can create a tight retry loop. A controller needs to defer a key without blocking a worker for the entire delay.

This lesson derives a delayed scheduler from first principles. We will implement it in a subsequent code example.

## 1.8.1 Start with the API

```go
func (q *WorkQueue) AddAfter(key string, delay time.Duration)
```

The call should return promptly. The key becomes eligible for the *ordinary* queue no earlier than its deadline, subject to goroutine scheduling and timer precision.

Consider:

```go
q.AddAfter("A", 10*time.Second)
q.AddAfter("B", 3*time.Second)
q.AddAfter("A", 2*time.Second)
```

If all three calls occur at approximately the same time, A should become eligible after roughly two seconds and B after three. A's original ten-second delayed request is superseded.

**Key distinction:** "eligible" does not mean "reconciled immediately." A worker must still obtain the key from `Get()`.

### Design requirements

- Concurrent producers may call `AddAfter`.
- Duplicate delayed requests retain the **earliest** deadline.
- No goroutine is created per delayed item.
- A scheduler sleeps when nothing is due.
- A newly submitted earlier deadline wakes the scheduler.
- Shutdown cancels delayed items that have not yet become eligible.
- When a deadline expires, the key is submitted through the existing `Add` path, preserving dirty/processing semantics.

## 1.8.2 Why not sleep in a worker?

A naive implementation is:

```go
func (q *WorkQueue) AddAfter(key string, delay time.Duration) {
    time.Sleep(delay)
    q.Add(key)
}
```

This blocks the caller. Spawning a goroutine around every sleep avoids blocking the caller but makes each delayed request consume its own timer and goroutine. With many delayed keys, this is unnecessarily expensive and harder to shut down cleanly.

Instead, **one scheduler goroutine** can manage all delayed deadlines.

## 1.8.3 Min-heap plus a hash map

A min-heap keeps the earliest deadline at the root. A hash map allows us to find an existing key without scanning the heap.

```go
type DelayedItem struct {
    key      string
    deadline time.Time
    index    int
}

// A heap of pointers to DelayedItem, ordered by deadline.
type MinHeap []*DelayedItem

// items maps keys to their corresponding heap entries.
// items map[string]*DelayedItem
```

The `index` field must be maintained whenever heap elements are swapped. That lets us call `heap.Fix(&h, item.index)` after reducing a deadline.

| Operation | Expected cost |
| --- | --- |
| Locate a delayed key in the map | O(1) |
| Peek at the earliest deadline | O(1) |
| Insert a new delayed item | O(log N) |
| Move an existing deadline earlier | O(log N) |
| Remove the earliest item | O(log N) |

All heap and map mutations must be protected by a mutex. A deadline belonging to an item must not be read without appropriate synchronization while another goroutine may modify it.

### Trace the execution

The heap contains A due at `T+10s`. At `T+1s`, a producer requests B at `T+4s`; at `T+2s`, it requests A at `T+3s`.

**Question:** Which key has the earliest deadline, and which call should cause the scheduler to recalculate its timer?

<details>
<summary>Show answer</summary>

A's deadline is updated from `T+10s` to `T+3s`, which is earlier than B's `T+4s`. A becomes the new minimum. Any insertion or update that may move the earliest deadline earlier should notify the scheduler. It is also correct, though less efficient, to notify after every successful heap change.

</details>

## 1.8.4 Why sync.Cond alone is not enough

Our basic queue uses `sync.Cond` because a worker can wait indefinitely for new work.

The delayed scheduler must wait for whichever happens first:

1. The earliest deadline expires.
2. A producer inserts an earlier deadline.
3. Shutdown begins.

Go's `sync.Cond.Wait()` does not accept a timeout. A `time.Timer` plus notification channels fits this requirement naturally.

```go
wakeup := make(chan struct{}, 1)
stop := make(chan struct{})
```

A buffered `wakeup` channel of capacity one coalesces notifications:

```go
select {
case wakeup <- struct{}{}:
default:
}
```

The channel carries **no work item**; it only means "reinspect the heap." The heap and map remain the source of truth.

The stop channel must have a well-defined owner responsible for closing it once. A production implementation also needs coordinated shutdown admission so no producer can schedule new work after shutdown.

## 1.8.5 The scheduler loop

The scheduler repeatedly:

1. Acquires the delayed-heap mutex.
2. Checks whether shutdown has started.
3. If the heap is empty, unlocks and waits for `wakeup` or `stop`.
4. Otherwise reads the current minimum and computes `time.Until(deadline)` while holding the mutex.
5. If the deadline has arrived, removes that item from the heap and map, unlocks, then submits its key through `Add`.
6. If the deadline is in the future, unlocks, starts a timer, and waits for the timer, a wakeup, or shutdown.
7. After either the timer or a wakeup, **restarts the loop and rechecks the heap under the mutex**.

### Why recheck after a timer fires?

Imagine the scheduler previously observed A due at ten seconds. A new B is inserted with an earlier deadline and a wakeup is sent. If the scheduler is delayed until ten seconds, the timer and wakeup may both be ready. Go's `select` does not give priority to one ready case.

Therefore, a timer event is **not permission to process a cached heap pointer without rechecking**. It is simply a reason to examine current shared state again.

### What if all workers are busy?

The scheduler still calls `Add(key)` when a deadline expires. The ordinary queue stores the key regardless of whether `cond.Signal()` wakes any worker. A busy worker discovers the pending key on its next `Get()`.

This is the same separation of *state* and *notification* used in the basic workqueue.

## 1.8.6 Shutdown and the in-flight boundary

Delayed work and ordinary queued work have different shutdown semantics in this design:

- Already-enqueued keys drain through normal `Get/Done` behavior.
- Delayed requests that have **not yet become eligible** are cancelled.
- New `AddAfter` calls are rejected after shutdown.
- A scheduler that has popped a due item but not yet called `Add` must have explicitly defined behavior during a concurrent shutdown.

A straightforward policy is to use the ordinary `Add` admission check as the final authority. If shutdown has begun, the due item is rejected. Do not hold the delayed-heap lock while invoking `Add`.

**Exercise:** Explain how you would prevent the scheduler from starving shutdown when thousands of items are already overdue. Hint: inspect shutdown on each iteration, including the branch that handles expired items.

## 1.8.7 From AddAfter to rate-limited retries

Once delayed scheduling works, the next extension is per-key exponential backoff:

```go
func (q *WorkQueue) AddRateLimited(key string)
func (q *WorkQueue) Forget(key string)
```

For example, after consecutive failures, retry after 1, 2, 4, 8, 16, 32 and then 60 seconds (capped). `Forget` resets the failure count after a successful reconciliation.

A real controller should also consider jitter, permanent versus transient errors, API-server throttling, and whether a key was updated independently while a retry was delayed. Those trade-offs are the subject of the next lesson.

## Interview questions

1. Why is a map not enough to schedule millions of delayed keys?
2. Why must a heap's `Swap` implementation update each item's index?
3. What happens if a producer adds a deadline earlier than the scheduler's current timer?
4. Why do timer expiry and wakeup notifications both cause a fresh heap inspection?
5. Why is a channel notification not itself the source of truth?
6. What is the distinction between a delayed key becoming eligible and a worker actually reconciling it?
7. How do shutdown semantics differ between already-enqueued work and not-yet-eligible delayed work?

**Next:** Implement the heap and scheduler, followed by per-key retry counts and exponential backoff.
