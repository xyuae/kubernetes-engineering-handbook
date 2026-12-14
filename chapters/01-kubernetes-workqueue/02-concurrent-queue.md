# Building a Kubernetes Workqueue

In the previous section, we explained why controllers enqueue resource *keys* instead of reconciling directly inside event handlers. Let's derive a workqueue rather than starting with the finished implementation.

## 1.3 Building a Simple FIFO Queue

**Run this stage:** [Stage 1 — single-goroutine FIFO](../../examples/workqueue/stage01_fifo/queue.go) ([tests](../../examples/workqueue/stage01_fifo/queue_test.go)). This code intentionally permits duplicate keys and does not claim thread safety.

FIFO stands for **first in, first out**. If we add `A`, then `B`, then `C`, the queue returns `A` first, followed by `B` and `C`.

**Figure 1 — FIFO preserves insertion order, including duplicates.**

```mermaid
flowchart LR
    Producer["Add(A), Add(B), Add(A)"] --> A1["A · first"]
    A1 --> B["B · second"]
    B --> A2["A · third"]
    A2 --> Consumer["Get() in FIFO order"]
```

Each entry is independent: a basic FIFO does not know whether two entries refer to the same Kubernetes resource.

### Trace the execution 1 — Basic FIFO

Starting from an empty FIFO, execute these operations in order:

```text
Add(A), Add(B), Add(A), Get(), Add(C), Get()
```

**Your task:** What values do the two `Get()` calls return? What remains in the FIFO, from front to back?

<details>
<summary>Show suggested answer</summary>

- First `Get()` returns **A**.
- Second `Get()` returns **B**.
- Remaining FIFO: **[A, C]**.

A basic FIFO preserves every insertion, including duplicate keys. It does not deduplicate resource events.

</details>

We can implement a single-goroutine FIFO in Go with a slice:

```go
type FIFO struct {
    items []string
}

func (q *FIFO) Add(key string) {
    q.items = append(q.items, key)
}

func (q *FIFO) Get() (string, bool) {
    if len(q.items) == 0 {
        return "", false
    }
    key := q.items[0]
    q.items[0] = "" // Release the reference held by the backing array.
    q.items = q.items[1:]
    return key, true
}
```

Try it:

```go
q := &FIFO{}
q.Add("default/pod-a")
q.Add("default/pod-b")
q.Add("default/pod-a")

// FIFO order:
// default/pod-a
// default/pod-b
// default/pod-a
```

This is a useful starting point, but it is **not safe for concurrent use** and it has no blocking wait or key deduplication.

### What breaks when we use it in a controller?

1. **Data races:** event handlers and workers can mutate the slice concurrently.
2. **Busy polling:** when the queue is empty, workers would repeatedly ask whether new items have arrived, or sleep and add latency.
3. **Duplicate work:** three events for the same key create three queue entries, even if only the latest resource state matters.
4. **Concurrent reconciliation:** with multiple workers, two entries for the same key can be processed simultaneously.

Each limitation motivates one additional mechanism. We will solve them in that order.

## 1.4 Making the Queue Thread-Safe

**Run this stage:** [Stage 2 — mutex and condition variable](../../examples/workqueue/stage02_concurrent/queue.go) ([tests](../../examples/workqueue/stage02_concurrent/queue_test.go)). It supports concurrent producers and blocking consumers, but duplicate keys remain possible and there is no shutdown API.

Multiple event handlers may call `Add` while multiple workers call `Get`. A `sync.Mutex` protects the queue and state maps. A `sync.Cond` lets an idle worker sleep without busy polling.

**Figure 2 — Producers, the synchronized queue, and workers.**

```mermaid
flowchart TB
    E1["Informer event handler"] -->|"Add(key)"| Q
    E2["Another event handler"] -->|"Add(key)"| Q
    subgraph S["Shared state protected by one mutex"]
        Q["FIFO of pending keys"]
        C["Condition variable"]
    end
    Q -->|"Get(): pop key"| W1["Worker 1"]
    Q -->|"Get(): pop key"| W2["Worker 2"]
    C -.->|"Signal(): wake one waiting Get"| W1
    C -.->|"Signal(): wake one waiting Get"| W2
    W1 -->|"Reconcile resource"| API["Informer cache / API server"]
    W2 -->|"Reconcile resource"| API
```

The dashed arrows represent notifications, **not** delivery of a key. A worker always acquires the mutex and checks the actual queue. A signal does not persist if no worker is waiting.

A worker waits while the queue is empty:

```go
for !q.shuttingDown && len(q.queue) == 0 {
    q.cond.Wait()
}
```

The loop matters: being notified does not guarantee that work remains available by the time the worker gets the mutex. Another worker may take it first.

`Wait` atomically releases the associated mutex while sleeping and reacquires it before returning. Signals do not store work or retain notification history—the queue is the source of truth. If all workers are busy, a signal may wake nobody; the pending key stays safely in the queue.

A producer calls `Signal()` after appending a new key. A worker calling `Get()` skips `Wait()` when the queue is already nonempty.

### Trace the execution 2 — Signal versus stored work

Two workers are processing A and B. Neither is waiting in `cond.Wait()`. A producer then adds C and calls `Signal()`.

**Your task:** Does C get lost? Does `Signal()` have to wake a worker for C to be processed? What happens when Worker 1 finishes A and calls `Get()`?

<details>
<summary>Show suggested answer</summary>

- **C is not lost.** Its key is already stored in the FIFO.
- Since no goroutine is waiting, `Signal()` wakes nobody; signals are **not buffered**.
- When Worker 1 calls `Get()`, it sees that the queue is nonempty and immediately retrieves **C** without calling `Wait()`.

The mutex protects shared state. The condition variable only helps idle workers sleep and wake efficiently.

</details>

**Question:** Does locking make this a Kubernetes-ready workqueue? Not yet. It makes the FIFO thread-safe, but duplicates and overlapping reconciliation are still possible.

## 1.5 Deduplication with a Dirty Set

**Run this stage:** [Stage 3 — pending-key deduplication](../../examples/workqueue/stage03_deduplication/queue.go) ([tests](../../examples/workqueue/stage03_deduplication/queue_test.go)). Deduplication applies while keys are pending; exclusive processing is not yet guaranteed.

Adding the same key repeatedly should not create duplicate pending work. A `dirty` set records whether the key has an outstanding change to reconcile.

`Add(key)`:

1. Reject additions after shutdown.
2. If already dirty, return.
3. Mark dirty.
4. If currently processing, leave it for `Done` to requeue.
5. Otherwise append to the FIFO and signal a sleeper.

**Figure 3 — How `Add(key)` uses both sets.**

```mermaid
flowchart TD
    A["Add(key)"] --> S{"Shutting down?"}
    S -->|Yes| R["Ignore"]
    S -->|No| D{"Already dirty?"}
    D -->|Yes| R
    D -->|No| M["Mark key dirty"]
    M --> P{"Currently processing?"}
    P -->|Yes| H["Do not enqueue yet; Done will handle it"]
    P -->|No| Q["Append key to FIFO"]
    Q --> N["Signal a waiting worker"]
```

Notice that **dirty** answers whether the resource has outstanding work, while **processing** answers whether a worker currently owns it.

### Trace the execution 3 — Deduplication

Assume A is not currently processing. Starting with an empty workqueue, call:

```text
Add(A), Add(A), Add(B), Add(A)
```

**Your task:** What is the queue's FIFO order? Which keys are dirty? Which keys are processing?

<details>
<summary>Show suggested answer</summary>

| Queue (front first) | Dirty set | Processing set |
| --- | --- | --- |
| **[A, B]** | **{A, B}** | **{}** |

Only the first `Add(A)` inserts A. Subsequent calls observe that A is already dirty and return without enqueuing it again.

</details>

A hash map gives expected O(1) key membership checks.

## 1.6 Preventing Concurrent Reconciliation

**Run this stage:** [Stage 4 — processing ownership and Done](../../examples/workqueue/stage04_processing/queue.go) ([tests](../../examples/workqueue/stage04_processing/queue_test.go)). It adds a processing set, preventing simultaneous handling of a key, including when a new event arrives mid-reconciliation.

A second set, `processing`, records the keys currently owned by workers. When `Get` pops a key, it removes that key from `dirty` and adds it to `processing`.

Why clear `dirty` at `Get`? A new update during reconciliation must be distinguishable from the update the worker is currently handling.

When `Done(key)` runs, it removes the key from `processing`. If the key became dirty again, it appends that key back to the FIFO. **Do not clear dirty in `Done`**: a queued key must stay dirty until a worker retrieves it.

| State | Dirty | Processing |
| --- | --- | --- |
| Idle | No | No |
| Pending | Yes | No |
| Running, no newer event | No | Yes |
| Running, newer event received | Yes | Yes |

**Figure 4 — Lifecycle of one key, including an update during reconciliation.**

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Pending: Add(A)
    Pending --> Pending: Add(A) deduplicated
    Pending --> Processing: Get() clears dirty
    Processing --> UpdatedWhileProcessing: Add(A) marks dirty
    Processing --> Idle: Done(A), no new update
    UpdatedWhileProcessing --> UpdatedWhileProcessing: Add(A) deduplicated
    UpdatedWhileProcessing --> Pending: Done(A) requeues once
```

The state names correspond to the table above: `Pending` means dirty and not processing; `Processing` means processing and not dirty; `UpdatedWhileProcessing` means both dirty and processing. The state diagram describes **one key**; other keys can be reconciled concurrently.

### Trace the execution 4 — Follow one key through its states

Start with an empty workqueue and execute:

```text
Add(A) → Get() returns A → Add(A) → Add(A)
```

**Your task:** Before `Done(A)`, is A in the FIFO, dirty set, or processing set? What changes immediately after `Done(A)`?

<details>
<summary>Show suggested answer</summary>

**Before `Done(A)`:**

| FIFO | Dirty | Processing |
| --- | --- | --- |
| [] | {A} | {A} |

The first `Get()` cleared A's original dirty flag and claimed it for processing. The next `Add(A)` marks it dirty again but does not enqueue it while it is processing. The second `Add(A)` is deduplicated.

**After `Done(A)`:**

| FIFO | Dirty | Processing |
| --- | --- | --- |
| [A] | {A} | {} |

`Done(A)` releases ownership and puts A back in the FIFO **exactly once**. It must **not** remove A from `dirty`: the pending entry needs that flag until the next `Get()`.

</details>

**Figure 5 — A two-worker sequence showing why `Done` must requeue.**

```mermaid
sequenceDiagram
    participant E as Event handler
    participant Q as Workqueue
    participant W1 as Worker 1
    participant W2 as Worker 2
    E->>Q: Add(A)
    W1->>Q: Get()
    Q-->>W1: A (processing)
    E->>Q: Add(A) while A is processing
    Note over Q: Dirty[A] = true, A is not queued yet
    W2->>Q: Get()
    Note over W2: Waits if no other key is pending
    W1->>Q: Done(A)
    Note over Q: A is enqueued once, still dirty
    Q-->>W2: Signal (work may be ready)
    W2->>Q: Get()
    Q-->>W2: A (next reconciliation)
```

`Signal` only wakes a waiter; the worker still must inspect the queue under the mutex. In this example Worker 1 does not immediately call `Get` again, so Worker 2 takes A.

### Trace the execution 5 — Can two workers process A?

Worker 1 receives A from `Get()`. While Worker 1 is reconciling A, an event handler calls `Add(A)`. Worker 2 is already waiting in `Get()`.

**Your task:** Can Worker 2 start reconciling A immediately? Which operation allows Worker 2 to receive A? Is Worker 2 guaranteed to be the worker that receives it?

<details>
<summary>Show suggested answer</summary>

- **No.** While A is in `processing`, `Add(A)` marks it dirty but does not put it in the FIFO.
- After Worker 1 calls **`Done(A)`**, A is queued again and a waiting worker can be signaled.
- **No particular worker is guaranteed** to retrieve A. Worker 1 might call `Get()` again before Worker 2 reacquires the mutex.

The guarantee is **at most one worker processes a given key at a time**, not which worker receives it next.

</details>

For example, `Add(A)`, `Get() → A`, `Add(A)`, `Done(A)` leaves A queued exactly once more.

## 1.7 Graceful Shutdown

**Run this stage:** [Stage 5 — graceful shutdown](../../examples/workqueue/stage05_shutdown/queue.go) ([tests](../../examples/workqueue/stage05_shutdown/queue_test.go)). It adds the admission cutoff, wakes blocked readers and drains queued work.

Shutdown stops admitting new work and wakes blocked workers. `Get` returns `shutdown=true` **only when the FIFO is empty**. Existing queued work can still be processed after shutdown has been initiated.

**Figure 6 — Graceful shutdown drains pending keys.**

```mermaid
flowchart TD
    S["ShutDown()"] --> A["Set shuttingDown = true"]
    A --> B["Broadcast to blocked workers"]
    B --> G{"Worker calls Get()"}
    G -->|"Queue has items"| W["Return key, shutdown = false"]
    W --> D["Reconcile and call Done(key)"]
    D --> G
    G -->|"Queue empty"| X["Return shutdown = true"]
    X --> E["Worker exits"]
    A --> N["New Add calls are ignored"]
```

Pending keys are **not cleared** by `ShutDown()`. A worker may still be processing when `ShutDown()` returns; the operation initiates shutdown rather than waiting for every worker to exit.

### Trace the execution 6 — Drain on shutdown

Assume the FIFO contains **[A, B]**, no key is processing, and `ShutDown()` is called. A producer then calls `Add(C)`.

**Your task:** What sequence of `Get()` return values is possible if one worker keeps processing and calling `Done()`? Will C be accepted? Does `ShutDown()` wait for A and B?

<details>
<summary>Show suggested answer</summary>

With a single worker, no new events, and no keys re-dirtied during processing:

```text
Get() → ("A", false)
Done("A")
Get() → ("B", false)
Done("B")
Get() → ("", true)
```

- **C is rejected** because shutdown has begun.
- **A and B are drained**, not discarded.
- `ShutDown()` **does not wait** for the worker to finish. It signals the shutdown state and returns.
- If multiple workers run, the completion order can differ. If a key was marked dirty before shutdown, `Done()` can still requeue it as outstanding work.

</details>

The simple `ShutDown` here is non-blocking: it does not wait for in-flight processing. A separate blocking drain operation would require tracking active workers and completion.

An important nuance: reconciliation may fail during shutdown. A successor controller must be able to reconcile from durable API state rather than rely on this in-memory queue.

## Implementation and tests

Follow the five stage-specific implementations and tests above in order. After Stage 5, study [how to understand and write Go workqueue tests](05-understanding-go-tests.md), including [annotated runnable tests](../../examples/workqueue/testing_walkthrough_test.go). Finally compare with the [consolidated reference](../../examples/workqueue/workqueue.go) and its [test suite](../../examples/workqueue/workqueue_test.go).

```bash
go test ./...
go test -race ./...
```

### Complexity

For `n` distinct outstanding keys: expected O(1) map operations, amortized O(1) FIFO append and pop, and O(n) state storage. `Get` may block indefinitely until work or shutdown is signaled.

### Design limitations

This educational implementation expects callers to match each successful `Get` with exactly one `Done`. It does not validate misuse, enforce a maximum queue capacity, schedule delayed work or implement failure backoff. Those are future chapter sections.

### Interview exercises

Try each question before expanding its suggested answer.

#### 1. Why do we need a condition variable when a mutex already protects the queue?

<details>
<summary>Show suggested answer</summary>

The mutex makes shared queue operations safe but cannot notify a consumer that an empty queue has become nonempty. Without a condition variable or an equivalent notification mechanism, a worker would have to poll or sleep. `sync.Cond.Wait()` atomically releases the mutex while waiting and reacquires it before returning. The worker tests the queue condition in a loop because being awakened does not guarantee that an item is still available.

</details>

#### 2. If all workers are busy when `Signal()` is called, is work lost?

<details>
<summary>Show suggested answer</summary>

No. `Signal()` does not retain a notification, but the queue retains the key under the mutex. When a busy worker finishes and calls `Get()`, it sees the nonempty queue and skips `Wait()`. The queue is the source of truth; the signal only wakes consumers that are sleeping.

</details>

#### 3. Why can't `dirty` and `processing` be replaced by a single boolean?

<details>
<summary>Show suggested answer</summary>

They answer different questions. `dirty` records whether a key has outstanding changes; `processing` records whether a worker currently owns that key. An update during processing requires **both** flags to be true so `Done()` can requeue exactly once without allowing two workers to reconcile the same key simultaneously. A single boolean cannot distinguish all four combinations: idle, pending, processing, and updated during processing.

</details>

#### 4. Trace two concurrent workers when `Add(A)` occurs while A is already running.

<details>
<summary>Show suggested answer</summary>

1. `Add(A)` marks A dirty and enqueues it.
2. Worker 1 calls `Get()`: A is removed from the FIFO, removed from `dirty`, and added to `processing`.
3. Another `Add(A)` marks A dirty again, but does not enqueue it because Worker 1 still owns it.
4. Worker 2 cannot get A yet. It may process another key or block.
5. Worker 1 calls `Done(A)`, removes A from `processing`, and appends A to the FIFO **without clearing dirty**.
6. A worker now retrieves A for another reconciliation. No two workers process A at the same time; either worker might be the next owner.

</details>
