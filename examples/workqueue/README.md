# Workqueue — Progressive Go Examples

Build the queue one mechanism at a time. These are **independent snapshots**, not a single package that evolves automatically. Begin with Stage 1; do not start with the consolidated reference.

| Stage | Source | New guarantee | Deliberately not yet covered |
| --- | --- | --- | --- |
| 1 | [FIFO](stage01_fifo/queue.go) | Single-goroutine insertion order | Blocking or concurrent callers |
| 2 | [Concurrent FIFO](stage02_concurrent/queue.go) | Mutex-protected queue and blocking `Get` | Duplicate keys, shutdown |
| 3 | [Deduplication](stage03_deduplication/queue.go) | One pending copy of a key | Exclusive ownership after `Get` |
| 4 | [Processing ownership](stage04_processing/queue.go) | Per-key exclusive `Get` / `Done` | Shutdown |
| 5 | [Graceful shutdown](stage05_shutdown/queue.go) | Stop accepting new work; drain pending keys | Delayed retries |
| 6 | Delayed scheduling | Min-heap deadlines and scheduler wakeups | **Pending in [PR #3](https://github.com/xyuae/kubernetes-engineering-handbook/pull/3)** |
| 7 | Rate-limited retries | Per-key exponential backoff and reset | Planned |

Each stage's `*_test.go` covers its stated scope; earlier stages should not be judged against later-stage guarantees. Stage 3 intentionally shows why a dirty set alone does **not** prevent concurrent reconciliation of an already-dequeued key.

Try:

```bash
go test ./examples/workqueue/stage01_fifo
go test ./examples/workqueue/stage04_processing
go test -race ./examples/workqueue/...
```

After reaching Stage 5, compare with the existing [consolidated teaching implementation](workqueue.go) and [tests](workqueue_test.go). We preserve those paths for readers who already link to them.

Return to [Chapter 1](../../chapters/01-kubernetes-workqueue/README.md).
