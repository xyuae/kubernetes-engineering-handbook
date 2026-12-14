# Chapter 1 — Building a Kubernetes Workqueue from Scratch

Kubernetes controllers monitor resources and repeatedly reconcile observed state toward desired state. A workqueue coordinates which resource keys need another reconciliation.

This chapter builds a small Kubernetes-style queue incrementally in Go. It is a teaching implementation, not a drop-in replacement for client-go.

## Reading path

1. [Controller fundamentals](01-controller-fundamentals.md): declarative state, reconciliation, and why workqueues hold keys.
2. [A concurrent queue](02-concurrent-queue.md): mutexes, condition variables, deduplication, processing ownership, and graceful shutdown.
3. [Delayed scheduling](03-delayed-workqueue.md): min-heaps, deadline updates, timer wakeups, and shutdown races.
4. [Real-world NVKE case study](04-nvke-case-study.md): inspect NVIDIA's public nodepool reconciler and its delayed retry behavior.
5. [How to read and write Go workqueue tests](05-understanding-go-tests.md): arrange/act/assert, blocking calls, channels, WaitGroups, shutdown, and the race detector.
6. [Rate-limited retries](06-rate-limited-workqueue.md): per-key backoff, Forget, shared token bucket, and bounded workers.
7. [Optional sliding-window exercise](07-sliding-window-exercise.md): strict rolling-window admission and cleanup.

## Architecture

```mermaid
flowchart TD
    A[Kubernetes API server] -->|LIST/WATCH| B[Informer and local cache]
    B -->|enqueue resource key| C[Workqueue]
    C --> D[Worker 1]
    C --> E[Worker 2]
    D --> F[Reconcile latest state]
    E --> F
    F -->|API updates when needed| A
```

The production Kubernetes ecosystem has additional components, error handling, queue semantics, and shutdown behavior; we will introduce these as needed.

## Code — follow the stages in order

Begin with [Stage 1: FIFO](../../examples/workqueue/stage01_fifo/queue.go), [Stage 2: concurrent queue](../../examples/workqueue/stage02_concurrent/queue.go), [Stage 3: deduplication](../../examples/workqueue/stage03_deduplication/queue.go), [Stage 4: exclusive processing](../../examples/workqueue/stage04_processing/queue.go), and [Stage 5: graceful shutdown](../../examples/workqueue/stage05_shutdown/queue.go). Each has runnable tests and a defined scope.

Next study [delayed scheduling](03-delayed-workqueue.md) and [standalone Stage 6](../../examples/workqueue/stage06_delayed/workqueue.go) with [delayed tests](../../examples/workqueue/stage06_delayed/delayed_test.go). Continue through [Stage 7 backoff](../../examples/workqueue/stage07_backoff/queue.go), [Stage 8 token bucket](../../examples/workqueue/stage08_token_bucket/queue.go), and the [optional rolling-window example](../../examples/workqueue/optional_sliding_window/limiter.go). The [testing walkthrough](05-understanding-go-tests.md) explains the [annotated tests](../../examples/workqueue/testing_walkthrough_test.go) before the compact [reference tests](../../examples/workqueue/workqueue_test.go).

Run `go test ./...` and `go test -race ./...`.
