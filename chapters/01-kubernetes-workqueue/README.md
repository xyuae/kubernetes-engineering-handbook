# Chapter 1 — Building a Kubernetes Workqueue from Scratch

Kubernetes controllers monitor resources and repeatedly reconcile observed state toward desired state. A workqueue coordinates which resource keys need another reconciliation.

This chapter builds a small Kubernetes-style queue incrementally in Go. It is a teaching implementation, not a drop-in replacement for client-go.

## Reading path

1. [Controller fundamentals](01-controller-fundamentals.md): declarative state, reconciliation, and why workqueues hold keys.
2. [A concurrent queue](02-concurrent-queue.md): mutexes, condition variables, deduplication, processing ownership, and graceful shutdown.
3. [Delayed scheduling](03-delayed-workqueue.md): min-heaps, deadline updates, timer wakeups, and shutdown races.
4. Upcoming: per-key retries, rate limiting, and observability.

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

Start with [Stage 1: FIFO](../../examples/workqueue/stage01_fifo/queue.go) and progress through [Stage 2: concurrency](../../examples/workqueue/stage02_concurrent/queue.go), [Stage 3: deduplication](../../examples/workqueue/stage03_deduplication/queue.go), [Stage 4: exclusive processing](../../examples/workqueue/stage04_processing/queue.go), and [Stage 5: graceful shutdown](../../examples/workqueue/stage05_shutdown/queue.go). Each directory contains runnable tests and is correct for its stated scope. The [consolidated reference](../../examples/workqueue/workqueue.go) is for comparison **after** the stages, not a starting point.

The next stage, delayed scheduling, is being developed in [PR #3](https://github.com/xyuae/kubernetes-engineering-handbook/pull/3) and is not yet available on `main`.

```bash
go test ./examples/workqueue/...
go test -race ./examples/workqueue/...
```
