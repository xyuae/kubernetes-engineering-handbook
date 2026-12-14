# Chapter 1 — Building a Kubernetes Workqueue from Scratch

Kubernetes controllers monitor resources and repeatedly reconcile observed state toward desired state. A workqueue coordinates which resource keys need another reconciliation.

This chapter builds a small Kubernetes-style queue incrementally in Go. It is a teaching implementation, not a drop-in replacement for client-go.

## Reading path

1. [Controller fundamentals](01-controller-fundamentals.md): declarative state, reconciliation, and why workqueues hold keys.
2. [A concurrent queue](02-concurrent-queue.md): mutexes, condition variables, deduplication, processing ownership, and graceful shutdown.
3. [Delayed scheduling](03-delayed-workqueue.md): min-heaps, deadline updates, timer wakeups, and shutdown races.
4. [Real-world NVKE case study](04-nvke-case-study.md): inspect NVIDIA's public nodepool reconciler and its delayed retry behavior.
5. [How to read and write Go workqueue tests](05-understanding-go-tests.md): arrange/act/assert, blocking calls, channels, WaitGroups, shutdown, and the race detector.
6. Upcoming: per-key retries, rate limiting, and observability.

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

## Code

See the [concurrent workqueue](../../examples/workqueue/workqueue.go), [delayed scheduler](../../examples/workqueue/delayed.go), and their [tests](../../examples/workqueue/delayed_test.go). For beginner-friendly explanations of the tests, start with [the testing walkthrough](05-understanding-go-tests.md) and its [annotated Go tests](../../examples/workqueue/testing_walkthrough_test.go). Run `go test ./...` and `go test -race ./...`.
