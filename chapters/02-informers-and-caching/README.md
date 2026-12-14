# Chapter 2 — Kubernetes Informers and Caching

**From LIST/WATCH to event-driven controllers**

Chapter 1 built a workqueue to coordinate which resource keys need reconciliation. Chapter 2 answers the next question: **how does a controller discover changes and read resource state without overwhelming the API server?**

Consider a controller managing 100,000 resources with 20 reconciliation workers. Fetching each object directly for every event or retry increases latency and API-server load. A local, watch-driven cache helps—but introduces questions about startup, ordering, stale reads, recovery and memory ownership.

## Reading path

| Section | Topic | Reading |
| --- | --- | --- |
| 2.1–2.3 | Why informers, LIST/WATCH, and a local store | [From polling to a cache](01-list-watch-and-cache.md) |
| 2.4–2.6 | Reflector, DeltaFIFO, shared informers, and workqueues | [Informer architecture](02-informer-architecture.md) |
| 2.7–2.9 | Consistency, recovery, scalability, and exercises | [Reliability and exercises](03-consistency-and-exercises.md) |

## Architecture at a glance

```mermaid
flowchart TD
    API["Kubernetes API server"] -->|"LIST / WATCH"| REF["Reflector"]
    REF -->|"Change deltas"| FIFO["DeltaFIFO"]
    FIFO -->|"Process changes"| INF["Informer processing loop"]
    INF -->|"Update objects"| IDX["Indexer / local cache"]
    INF -->|"Notify handlers"| EH["Event handlers"]
    EH -->|"Add(key)"| WQ["Workqueue: Chapter 1"]
    WQ --> WORK["Reconciliation workers"]
    WORK -->|"Lister / cached Get"| IDX
    WORK -->|"Write changes via API"| API
```

This is a simplified conceptual diagram. The cache stores objects; the workqueue stores **keys that need attention**. Different kinds of state and synchronization are involved.

## Hands-on code

Follow [Stage 1 — local store](../../examples/cache/stage01_local_store/store.go) ([tests](../../examples/cache/stage01_local_store/store_test.go)), then [Stage 2 — concurrency and defensive copying](../../examples/cache/stage02_safe_store/store.go) ([tests](../../examples/cache/stage02_safe_store/store_test.go)). After understanding both, compare with the [consolidated cache](../../examples/cache/cache.go) and its [tests](../../examples/cache/cache_test.go).

```bash
go test ./...
go test -race ./...
```

The example demonstrates atomic snapshot replacement, event application and defensive copying. It does **not** implement Kubernetes LIST/WATCH, DeltaFIFO, informer delivery guarantees or reconnect logic.

## References

- [Kubernetes API concepts: efficient detection of changes](https://kubernetes.io/docs/reference/using-api/api-concepts/#efficient-detection-of-changes)
- [client-go architecture](https://github.com/kubernetes/client-go/blob/master/ARCHITECTURE.md)
- [Kubernetes sample controller explanation](https://github.com/kubernetes/sample-controller/blob/master/docs/controller-client-go.md)
