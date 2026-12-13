# 1.3–1.7 From a Concurrent FIFO to a Kubernetes-Style Workqueue

## Step 1: Protect shared state

Multiple event handlers may call `Add` while multiple workers call `Get`. A mutex serializes updates to the queue and state maps. A `sync.Cond` lets an idle worker sleep rather than spin when no work is available.

Always wait in a loop:

```go
for !q.shuttingDown && len(q.queue) == 0 {
    q.cond.Wait()
}
```

`Wait` atomically unlocks the associated mutex while sleeping and locks it again before returning. Notifications do not carry or retain work—the queue itself is the source of truth.

## Step 2: Deduplicate with a dirty set

Adding the same key repeatedly should not create duplicate pending work. A `dirty` set records whether the key has an outstanding change to reconcile.

`Add(key)`:

1. Reject additions after shutdown.
2. If already dirty, do nothing.
3. Mark dirty.
4. If currently processing, wait for `Done` to requeue it.
5. Otherwise append to the FIFO and signal a sleeper.

## Step 3: Track processing separately

`processing` is the set of keys owned by workers. When `Get` pops a key, it removes that key from `dirty` and adds it to `processing`.

Why clear `dirty` at `Get`? A new update during reconciliation must be distinguishable from the update the worker is currently handling.

When `Done(key)` runs, it removes the key from `processing`. If the key became dirty again, it appends that key back to the FIFO. **Do not clear dirty in `Done`**: a queued key must stay dirty until a worker retrieves it.

| State | Dirty | Processing |
| --- | --- | --- |
| Idle | No | No |
| Pending | Yes | No |
| Running, no newer event | No | Yes |
| Running, newer event received | Yes | Yes |

Example: `Add(A)`, `Get()→A`, `Add(A)`, `Done(A)` leaves A queued once more.

## Step 4: Graceful shutdown

Shutdown closes admission to new work and wakes blocked workers. `Get` returns `shutdown=true` **only when the FIFO is empty**. Existing queued work can still be processed after shutdown has been initiated.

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

### Interview exercise

Explain why `dirty` and `processing` cannot be replaced by a single boolean. Then trace the execution of two concurrent workers when `Add(A)` occurs while A is already running.
