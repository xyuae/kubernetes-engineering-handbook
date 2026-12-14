# Workqueue — Progressive Go Examples

Build the queue one mechanism at a time. These are **independent snapshots**, not a single package that evolves automatically. Begin with Stage 1; do not start with the consolidated reference.

| Stage | Source | New guarantee | Deliberately not yet covered |
| --- | --- | --- | --- |
| 1 | [FIFO](stage01_fifo/queue.go) | Single-goroutine insertion order | Blocking or concurrent callers |
| 2 | [Concurrent FIFO](stage02_concurrent/queue.go) | Mutex-protected queue and blocking `Get` | Duplicate keys, shutdown |
| 3 | [Deduplication](stage03_deduplication/queue.go) | One pending copy of a key | Exclusive ownership after `Get` |
| 4 | [Processing ownership](stage04_processing/queue.go) | Per-key exclusive `Get` / `Done` | Shutdown |
| 5 | [Graceful shutdown](stage05_shutdown/queue.go) | Stop accepting new work; drain pending keys | Delayed retries |
| 6 | [Standalone delayed queue](stage06_delayed/workqueue.go) | Min-heap scheduler and wakeups | No retry backoff; copied from tested reference |
| 7 | [Per-key exponential backoff](stage07_backoff/queue.go) | Retry counts, cap, Forget and reset | No aggregate admission policy |
| 8 | [Shared token bucket](stage08_token_bucket/queue.go) | Retry scheduling reservation and bounded-worker example | Not strict downstream API QPS |
| Optional | [Sliding-window log](optional_sliding_window/limiter.go) | Precise per-tenant rolling-window admission | No distributed quota coordination |

Each stage's `*_test.go` covers its stated scope; earlier stages should not be judged against later-stage guarantees. Stage 3 intentionally shows why a dirty set alone does **not** prevent concurrent reconciliation of an already-dequeued key.

Try:

```bash
go test ./examples/workqueue/stage01_fifo
go test ./examples/workqueue/stage04_processing
go test -race ./examples/workqueue/...
```

After Stage 5, follow [Stage 6](stage06_delayed/workqueue.go), [Stage 7](stage07_backoff/queue.go) and [Stage 8](stage08_token_bucket/queue.go). The original [consolidated reference](workqueue.go) and [tests](workqueue_test.go) remain unchanged. The advanced [sliding-window example](optional_sliding_window/limiter.go) is separate from retry scheduling.

Return to [Chapter 1](../../chapters/01-kubernetes-workqueue/README.md).
