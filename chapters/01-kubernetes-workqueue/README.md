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

## Complete component interaction (Stages 6–8)

The following conceptual diagram combines the runnable queue stages with a controller's informer and worker loop. The examples implement the queue, not the entire Kubernetes controller.

```mermaid
flowchart TD
    API[Kubernetes API server] -->|LIST / WATCH| I[Shared informer and cache]
    I -->|Add key| Q
    subgraph Q[Base workqueue]
        F[FIFO ready queue]
        D[Dirty set]
        P[Processing set]
    end
    Q -->|Get| W[Fixed-size worker pool]
    W --> R[Reconciler]
    I -.->|Read cached state| R
    R -->|Read or update| A[Downstream API]
    R --> O{Result}
    O -->|Success| S[Forget retry history]
    O -->|Failure| L[AddRateLimited]
    L --> E[Per-key exponential backoff]
    L --> T[Shared token bucket reservation]
    E --> M[Maximum delay]
    T --> M
    M -->|AddAfter| H[Min-heap and key index]
    H --> C[Scheduler and single timer]
    C -->|Deadline reached: Add| Q
    S --> N[Done]
    M -->|After scheduling returns| N
    N -->|Release ownership; requeue if dirty| Q
    classDef normal fill:#e4efff,stroke:#4779b5,color:#172b4d
    classDef ready fill:#e3f3e9,stroke:#39815c,color:#183c29
    classDef retry fill:#fff0d8,stroke:#b77a26,color:#51350e
    class API,I,R,A normal
    class F,D,P,W,N,S ready
    class L,E,T,M,H,C retry
```

**Read the graph in three passes:** ordinary informer events go straight to Add; workers obtain exclusive per-key processing ownership through Get; failures reserve retry capacity and schedule delayed work without sleeping in the worker. Every successful Get requires exactly one Done, whether reconciliation succeeds or fails. Forget clears retry history, not pending delayed work. The scheduler can dispatch a due key before Done; the dirty set preserves that update.

The retry token bucket controls retry scheduling, not strict downstream API QPS. For strict admission, limit every API call at its execution boundary. See [rate-limited retries](06-rate-limited-workqueue.md).

### Updates during reconciliation

```mermaid
sequenceDiagram
    participant I as Informer
    participant Q as Workqueue
    participant W as Worker
    I->>Q: Add A (dirty and queued)
    W->>Q: Get
    Q-->>W: A (processing, clear dirty)
    I->>Q: Add A (dirty only)
    I->>Q: Add A (coalesced)
    W->>Q: Done A
    Note over Q: Clear processing and enqueue dirty A
    W->>Q: Get
    Q-->>W: A (second reconciliation)
    W->>Q: Done A
```

### Earlier delayed deadline

```mermaid
sequenceDiagram
    participant P as Producer
    participant H as Heap and key index
    participant S as Scheduler
    participant Q as Ready workqueue
    P->>H: AddAfter A, 10s
    P-->>S: Wake notification
    S->>H: Read earliest deadline
    Note over S: Wait on timer, wake signal, or shutdown
    P->>H: AddAfter A, 100ms
    Note over H: Update existing entry and fix heap
    P-->>S: Wake notification
    S->>H: Re-read earliest deadline
    Note over S: Adjust timer to earlier deadline
    S->>H: Pop due A and remove index entry
    S->>Q: Add A
```

The heap and ready queue share a mutex in Stage 6. The wake channel coalesces notifications; the scheduler rechecks the heap under the lock rather than trusting the notification to carry a deadline. Shutdown wakes workers, stops the scheduler, and discards pending delayed entries. Worker joining is separate.

## Code — follow the stages in order

Begin with [Stage 1: FIFO](../../examples/workqueue/stage01_fifo/queue.go), [Stage 2: concurrent queue](../../examples/workqueue/stage02_concurrent/queue.go), [Stage 3: deduplication](../../examples/workqueue/stage03_deduplication/queue.go), [Stage 4: exclusive processing](../../examples/workqueue/stage04_processing/queue.go), and [Stage 5: graceful shutdown](../../examples/workqueue/stage05_shutdown/queue.go). Each has runnable tests and a defined scope.

Next study [delayed scheduling](03-delayed-workqueue.md) and [standalone Stage 6](../../examples/workqueue/stage06_delayed/workqueue.go) with [delayed tests](../../examples/workqueue/stage06_delayed/delayed_test.go). Continue through [Stage 7 backoff](../../examples/workqueue/stage07_backoff/queue.go), [Stage 8 token bucket](../../examples/workqueue/stage08_token_bucket/queue.go), and the [optional rolling-window example](../../examples/workqueue/optional_sliding_window/limiter.go). The [testing walkthrough](05-understanding-go-tests.md) explains the [annotated tests](../../examples/workqueue/testing_walkthrough_test.go) before the compact [reference tests](../../examples/workqueue/workqueue_test.go).

Run `go test ./...` and `go test -race ./...`.
