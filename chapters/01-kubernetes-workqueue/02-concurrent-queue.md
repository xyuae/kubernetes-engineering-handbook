# 1.3–1.7 From a Basic FIFO to a Kubernetes-Style Workqueue

In the previous section, we explained why controllers enqueue resource *keys* instead of reconciling directly inside event handlers. Let's derive a workqueue rather than starting with the finished implementation.

## Step 1: Start with the smallest possible FIFO

FIFO stands for **first in, first out**. If we add `A`, then `B`, then `C`, the queue returns `A` first, followed by `B` and `C`.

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

## Step 2: Make the queue safe for concurrent workers

Multiple event handlers may call `Add` while multiple workers call `Get`. A `sync.Mutex` protects the queue and state maps. A `sync.Cond` lets an idle worker sleep without busy polling.

A worker waits while the queue is empty:

```go
for !q.shuttingDown && len(q.queue) == 0 {
    q.cond.Wait()
}
```

The loop matters: being notified does not guarantee that work remains available by the time the worker gets the mutex. Another worker may take it first.

`Wait` atomically releases the associated mutex while sleeping and reacquires it before returning. Signals do not store work or retain notification history—the queue is the source of truth. If all workers are busy, a signal may wake nobody; the pending key stays safely in the queue.

A producer calls `Signal()` after appending a new key. A worker calling `Get()` skips `Wait()` when the queue is already nonempty.

**Question:** Does locking make this a Kubernetes-ready workqueue? Not yet. It makes the FIFO thread-safe, but duplicates and overlapping reconciliation are still possible.

## Step 3: Deduplicate with a dirty set

Adding the same key repeatedly should not create duplicate pending work. A `dirty` set records whether the key has an outstanding change to reconcile.

`Add(key)`:

1. Reject additions after shutdown.
2. If already dirty, return.
3. Mark dirty.
4. If currently processing, leave it for `Done` to requeue.
5. Otherwise append to the FIFO and signal a sleeper.

A hash map gives expected O(1) key membership checks.

## Step 4: Track processing separately

A second set, `processing`, records the keys currently owned by workers. When `Get` pops a key, it removes that key from `dirty` and adds it to `processing`.

Why clear `dirty` at `Get`? A new update during reconciliation must be distinguishable from the update the worker is currently handling.

When `Done(key)` runs, it removes the key from `processing`. If the key became dirty again, it appends that key back to the FIFO. **Do not clear dirty in `Done`**: a queued key must stay dirty until a worker retrieves it.

| State | Dirty | Processing |
| --- | --- | --- |
| Idle | No | No |
| Pending | Yes | No |
| Running, no newer event | No | Yes |
| Running, newer event received | Yes | Yes |

For example, `Add(A)`, `Get() → A`, `Add(A)`, `Done(A)` leaves A queued exactly once more.

## Step 5: Graceful shutdown

Shutdown stops admitting new work and wakes blocked workers. `Get` returns `shutdown=true` **only when the FIFO is empty**. Existing queued work can still be processed after shutdown has been initiated.

The simple `ShutDown` here is non-blocking: it does not wait for in-flight processing. A separate blocking drain operation would require tracking active workers and completion.

An important nuance: reconciliation may fail during shutdown. A successor controller must be able to reconcile from durable API state rather than rely on this in-memory queue.

## Implementation and tests

Read [workqueue.go](../../examples/workqueue/workqueue.go), then [workqueue_test.go](../../examples/workqueue/workqueue_test.go).

```bash
go test ./...
go test -race ./...
```

### Complexity

For `n` distinct outstanding keys: expected O(1) map operations, amortized O(1) FIFO append and pop, and O(n) state storage. `Get` may block indefinitely until work or shutdown is signaled.

### Design limitations

This educational implementation expects callers to match each successful `Get` with exactly one `Done`. It does not validate misuse, enforce a maximum queue capacity, schedule delayed work or implement failure backoff. Those are future chapter sections.

### Interview exercises

1. Why do we need a condition variable when a mutex already protects the queue?
2. If all workers are busy when `Signal()` is called, is work lost?
3. Why can't `dirty` and `processing` be replaced by a single boolean?
4. Trace two concurrent workers when `Add(A)` occurs while A is already running.
