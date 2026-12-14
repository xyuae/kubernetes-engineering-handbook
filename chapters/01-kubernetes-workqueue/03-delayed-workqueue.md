# 1.8 — Building a Delayed Workqueue

The concurrent workqueue from [Section 1.3–1.7](02-concurrent-queue.md) guarantees deduplication and exclusive per-key processing. However, it cannot express a common controller requirement: **retry this resource later**.

When an API call fails transiently, re-enqueuing immediately can create a tight retry loop. A controller needs to defer a key without blocking a worker for the entire delay.

This lesson derives a delayed scheduler from first principles. Follow the independent [Stage 6 implementation](../../examples/workqueue/stage06_delayed/delayed.go) and [its tests](../../examples/workqueue/stage06_delayed/delayed_test.go) first; the [consolidated reference](../../examples/workqueue/delayed.go) remains for comparison after completing the stages.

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
<summary>Show suggested answer</summary>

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

### Notification coalescing — separate state from signals

A capacity-one channel alone does **not** guarantee a non-blocking producer: a normal send blocks when the buffer is full. The `select` with a `default` branch above is what makes the send non-blocking.

```mermaid
flowchart TD
    A[Producer A] --> H[Heap and key index]
    B[Producer B] --> H
    C[Producer C] --> H
    A -.-> W[Wake channel: capacity one]
    B -.-> W
    C -.-> W
    W -->|One pending signal| S[Scheduler]
    S -->|Reinspect under mutex| H
    H -->|Due keys| Q[Ready workqueue]
```

**Example:** While the scheduler is busy, three producers submit A due in 10 seconds, B in 5 seconds, and C in 100 milliseconds. The first producer fills the wake channel. The other two skip their sends because the channel is full. All three heap updates remain recorded, and when the scheduler consumes the pending signal, it sees C as the earliest deadline (assuming the submissions occur at approximately the same time).

The channel bounds pending notifications to one, not pending work to one. It does not bound heap memory or eliminate mutex contention.

**Correctness rules:**

- Publish the state change under the mutex before attempting to notify.
- Use a non-blocking send, and never close the wake channel while producers can send.
- On waking, inspect authoritative state under the same mutex. Do not treat a notification as a specific task or deadline.
- Recheck the predicate before sleeping again. A notification sent between unlocking and waiting remains buffered.
- Use a separate shutdown signal and coordinate admission with shutdown.

This pattern is appropriate for level-triggered reconciliation, cache refresh and configuration reload when the consumer needs the latest state. It is not appropriate for dropping distinct events whose individual delivery matters, such as audit records or payment transactions. Those need a queue or durable log with suitable delivery guarantees.

**Interview exercise:** A producer updates the heap while the scheduler is between unlocking and entering its select. Can the wakeup be lost?

<details>
<summary>Show suggested answer</summary>

The capacity-one buffer retains a pending signal even if the scheduler is not yet receiving. If the buffer is already full, an existing signal is sufficient because the scheduler rechecks the heap after consuming it. If the scheduler consumes the old signal before the producer sends, the new signal can occupy the freed slot. Publishing state before notification and rechecking under the mutex are essential to this reasoning.

</details>

**Testing exercise:** Pause the consumer, submit several distinct keys with different deadlines, and assert that all entries exist while the wake channel contains only one pending signal. Resume the scheduler and verify the earliest key becomes eligible first. Use synchronization rather than sleeps to establish the paused state.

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

<details>
<summary>Show suggested answer</summary>

A scheduler may have a heap full of overdue entries. If its loop repeatedly pops due items and calls `Add` without checking for shutdown, it can keep processing the backlog and delay termination.

Check a shutdown flag or closed stop channel **at the beginning of every loop iteration**, including the fast path for already-expired deadlines, and stop before dispatching additional work when shutdown has begun. Synchronize admission and shutdown state so new `AddAfter` calls cannot sneak in after shutdown. Once the scheduler exits, cancel any delayed items left in its heap; do not wait for their deadlines.

An ordinary workqueue's already-queued keys can still drain through `Get` and `Done`. The scheduler's pending delayed keys have a deliberately different policy: cancel those that were not admitted to the ordinary queue before shutdown.

</details>

## Implementation workshop: common concurrency pitfalls

This workshop follows the progression from the basic concurrent queue to delayed scheduling. Try each review question before reading the explanation. The snippets use the educational heap interface (Peek, Push, Pop, Fix, Len); implementing the heap itself is not required for this exercise. In production Go, consider container/heap.

### 1. Basic workqueue: membership tests and ownership

A new key must be accepted, not rejected. Returning when a key is *absent* from dirty or processing reverses the intended membership tests.

```go
if _, ok := q.dirty[key]; ok {
    return
}
q.dirty[key] = struct{}{}
if _, ok := q.processing[key]; ok {
    return
}
q.queue = append(q.queue, key)
q.cond.Signal()
```

Hold the queue mutex throughout. Mark dirty before checking processing, so an update arriving during reconciliation survives until Done. Get removes the dirty marker and claims processing ownership; Done releases ownership and requeues if dirty. Each successful Get requires exactly one Done. Wait on sync.Cond in a predicate loop and broadcast on shutdown.

### 2. Scheduler: never wait while holding the state mutex

Incorrect:

```go
q.mu.Lock()
delay := time.Until(q.heap.Peek().ReadyAt)
timer := time.NewTimer(delay)
<-timer.C
q.mu.Unlock()
```

A producer cannot insert an earlier deadline while the scheduler holds the lock. If the scheduler forgets to unlock altogether, its next Lock also deadlocks. Read the deadline under lock, release the lock, then wait.

### 3. Timer expiry is a notification, not a dispatch instruction

Incorrect: calling queue.Add on the previously peeked entry directly from the timer case. The entry remains in the heap and map, so it can be dispatched again. Another producer may also have inserted an earlier deadline. Sending to the scheduler's own wake channel is unnecessary and may block.

```mermaid
flowchart TD
    T[Timer expires] --> R[Reinspect heap under mutex]
    W[Wake notification] --> R
    R --> D{Current minimum due?}
    D -->|Yes| P[Pop and delete index entry]
    P --> A[Unlock and Add key]
    D -->|No| S[Unlock and wait again]
    A --> R
    S --> T
    S --> W
```

The timer and wake cases both return to the loop. Only the due-item path removes an entry and dispatches it. Copy the key while locked, then invoke the ordinary queue outside the delayed-state lock.

### 4. Control flow and timer cleanup

A continue or return inside select skips statements following the select. Stop the timer on every exit path from a wait. Check shutdown at the top of every iteration, including when many entries are overdue.

```go
select {
case <-timer.C:
case <-q.wakeCh:
case <-q.stopCh:
    timer.Stop()
    return
}
timer.Stop()
```

This simple version uses a fresh timer per wait, with at most one active timer. Reusing a timer is a separate optimization.

### 5. AddAfter: preserve the heap/map invariant

A delayed key must have exactly one heap entry and one matching index entry. Updating an existing entry and then unconditionally pushing another creates duplicates. Changing a deadline without Fix breaks heap ordering. Not notifying after inserting a new key can leave an empty scheduler asleep indefinitely.

```go
func (q *DelayingQueue) AddAfter(key string, delay time.Duration) {
    if delay <= 0 {
        q.queue.Add(key)
        return
    }
    readyAt := time.Now().Add(delay)
    q.mu.Lock()
    select {
    case <-q.stopCh:
        q.mu.Unlock()
        return
    default:
    }
    if e, ok := q.entries[key]; ok {
        if !readyAt.Before(e.ReadyAt) {
            q.mu.Unlock()
            return
        }
        e.ReadyAt = readyAt
        q.heap.Fix(e.Index)
    } else {
        e := &DelayedEntry{Key: key, ReadyAt: readyAt}
        q.heap.Push(e)
        q.entries[key] = e
    }
    q.mu.Unlock()
    select {
    case q.wakeCh <- struct{}{}:
    default:
    }
}
```

Compute one absolute deadline before locking and compare it with Before. A non-positive delay bypasses the delayed heap. Shutdown must coordinate admission under the same mutex, the ordinary queue must reject additions after shutdown, and the wake channel must remain open. Closing stopCh is not a substitute for these lifecycle guarantees.

**Pitfall:** unlocking in the shutdown case without returning falls through into unprotected heap mutations and a second Unlock. A select case does not exit its enclosing function. Prefer a deferred unlock when it makes ownership easier to audit.

### 6. Testing through interfaces

A sorted-slice fake implementing the heap interface lets us test scheduler behavior without writing a heap algorithm. Maintain entry indices in the fake and use a compile-time interface assertion. Test the production heap separately. A fake clock or timer plus synchronization barriers can make deadline tests deterministic.

| Test | Failure it detects |
| --- | --- |
| New key and duplicate key | Reversed membership tests or duplicate heap entries |
| Update during processing | Lost dirty marker |
| Earlier deadline while waiting | Lock held during wait or missing wake |
| Several producers while wake buffer is full | Blocking send or lost state |
| Timer expiry | Duplicate dispatch or stale index |
| Shutdown while waiting or with overdue work | Missing return or lifecycle leak |
| AddAfter after shutdown | Admission race or double unlock |
| Zero and negative delay | Unnecessary delayed scheduling |

Use bounded waits, join goroutines in cleanup, and run go test -race. These workshop snippets are explanatory, not a separately compiled implementation; use the linked Stage 6 implementation and tests for runnable reference.

### 7. Thirty-second interview review checklist

- Lock lifecycle: every path unlocks exactly once.
- Control flow: return, continue and break affect the intended scope.
- Invariants: heap and index agree, and processing ownership is exclusive.
- Blocking: no unexpected channel send or wait under a state mutex.
- Lifecycle: shutdown rejects new work, wakes waiters and terminates background goroutines.

The central lesson is that authoritative state, notifications and lifecycle signals have distinct responsibilities. Once these are correct, proceed to exponential backoff and shared retry rate limiting.

## 1.8.7 From AddAfter to rate-limited retries

Once delayed scheduling works, the next extension is per-key exponential backoff:

```go
func (q *WorkQueue) AddRateLimited(key string)
func (q *WorkQueue) Forget(key string)
```

For example, after consecutive failures, retry after 1, 2, 4, 8, 16, 32 and then 60 seconds (capped). `Forget` resets the failure count after a successful reconciliation.

A real controller should also consider jitter, permanent versus transient errors, API-server throttling, and whether a key was updated independently while a retry was delayed. Those trade-offs are the subject of the next lesson.

## Interview questions

Try answering each question before expanding its suggested answer. GitHub renders the **Show suggested answer** control as a collapsible section.

### 1. Why is a map not enough to schedule millions of delayed keys?

<details>
<summary>Show suggested answer</summary>

A map gives expected O(1) lookup for a particular key, but it does not efficiently identify the *earliest* deadline. Scanning every entry to find the next due key takes O(N) each time. A min-heap identifies the earliest deadline in O(1) and inserts/removes items in O(log N). Pairing it with a map gives efficient deduplication and deadline updates by key.

</details>

### 2. Why must a heap's `Swap` implementation update each item's index?

<details>
<summary>Show suggested answer</summary>

When we shorten an existing key's deadline, the map finds its `*DelayedItem`, and `heap.Fix` needs that item's **current** heap index. Heap operations rearrange elements, so leaving indices unchanged would make `heap.Fix` operate on the wrong position, violating heap ordering. Each swap must update both stored indices; `Push` and `Pop` must also maintain index lifecycle consistently.

</details>

### 3. What happens if a producer adds a deadline earlier than the scheduler's current timer?

<details>
<summary>Show suggested answer</summary>

The producer updates the heap under its mutex and sends a **non-blocking wakeup** notification. The scheduler stops or replaces the old timer, reacquires the mutex, reads the new minimum and waits for the earlier deadline. If multiple notifications coalesce, correctness is preserved because the heap—not the channel—is authoritative. This prevents the new item from waiting until the old, later deadline.

</details>

### 4. Why do timer expiry and wakeup notifications both cause a fresh heap inspection?

<details>
<summary>Show suggested answer</summary>

The heap can change after the scheduler computes its delay. A timer firing only says that the *previously observed* time has passed, while a wakeup only says that something may have changed. Both events require rechecking the minimum under the mutex. This also handles the case where both timer and wakeup channels are ready and Go's `select` chooses either one.

</details>

### 5. Why is a channel notification not itself the source of truth?

<details>
<summary>Show suggested answer</summary>

The wakeup channel is an optimization for waking a sleeping scheduler; its notifications can be coalesced and do not contain a definitive ordered task list. The map and heap store the actual pending keys and deadlines. Similarly, `sync.Cond.Signal()` does not store work: when no worker is asleep, the queue must still retain the key for the next `Get()`.

</details>

### 6. What is the distinction between a delayed key becoming eligible and a worker actually reconciling it?

<details>
<summary>Show suggested answer</summary>

When its deadline arrives, the scheduler calls `Add(key)`, making the key eligible for the ordinary workqueue. It may be deduplicated with already-pending work, or marked dirty while another worker processes the same key. The worker performs reconciliation only after a successful `Get()`. Thus deadline expiry is **not** a promise that reconciliation starts or finishes at that exact time; worker availability and existing queue state still matter.

</details>

### 7. How do shutdown semantics differ between already-enqueued work and not-yet-eligible delayed work?

<details>
<summary>Show suggested answer</summary>

Under this chapter's chosen policy, normal queued keys are **drained**: workers can continue calling `Get()` and `Done()` until no pending work remains. Delayed keys whose deadlines have not arrived are **cancelled** when shutdown begins, so shutdown does not wait for long retry timers. Concurrent expiry is resolved using the ordinary `Add()` admission check: if shutdown is already active, it rejects the key. A separate blocking drain mechanism would be needed to wait for all in-flight workers to finish.

</details>

## Run the example

The educational implementation extends the concurrent workqueue from the previous lesson. All ordinary queue and delayed-heap state share one mutex, simplifying shutdown admission and avoiding a second lock hierarchy.

- [workqueue.go](../../examples/workqueue/workqueue.go): existing `Add`, `Get`, `Done`, and `ShutDown` plus scheduler lifecycle.
- [delayed.go](../../examples/workqueue/delayed.go): heap, `AddAfter`, and scheduler loop.
- [delayed_test.go](../../examples/workqueue/delayed_test.go): earlier deadlines, duplicate keys, wakeups, concurrent producers, and shutdown.

```bash
go test ./examples/workqueue -v
go test -race ./examples/workqueue
```

The queue starts its one scheduler goroutine in `NewWorkQueue()`. Call `ShutDown()` to cancel pending delayed entries, and `WaitForScheduler()` to join the scheduler goroutine. The latter does not wait for reconciliation workers. Ordinary queued keys continue draining according to the original workqueue rules.

### Example usage

```go
q := workqueue.NewWorkQueue()
q.AddAfter("gpu-cluster-a", 10*time.Second)
q.AddAfter("gpu-cluster-b", 3*time.Second)
q.AddAfter("gpu-cluster-a", 2*time.Second) // Earlier deadline wins.

// Workers concurrently call q.Get(), reconcile(key), and q.Done(key).
// When terminating:
q.ShutDown()
q.WaitForScheduler()
```

### Apply this to GPU infrastructure

A cluster lifecycle controller might observe a GPU worker node waiting for an infrastructure dependency, then arrange a later reconciliation rather than spinning on repeated API requests. That scenario is **our illustrative use case**, not a claim that NVIDIA's NVKE source uses this exact delayed-heap implementation.

Continue with the [NVKE case study](04-nvke-case-study.md) to inspect public management-plane and nodepool controller directories and relate them to these concepts.

**Next:** [Stage 7 exponential backoff, Forget and Stage 8 shared token bucket](06-rate-limited-workqueue.md).
