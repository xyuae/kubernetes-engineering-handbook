# From Polling to LIST/WATCH and a Local Cache

## 2.1 Why Do Controllers Need Informers?

Consider 20 controller workers responsible for 100,000 objects. A naive reconciliation handler might fetch an object directly from the API server every time it receives an event:

```go
func Reconcile(key string) error {
    obj, err := apiClient.Get(key)
    if err != nil {
        return err
    }
    return applyDesiredState(obj)
}
```

The pseudocode is intentionally minimal. The problem is not that direct GET requests are always wrong; some operations **need** a fresh API read. The problem is making them the default for every event, retry and read.

Repeated GETs multiply API-server requests, serialization work and network traffic. Large-scale LIST operations are especially expensive if many clients repeat them at once. An informer lets a controller watch changes once and serve many reads from process-local memory.

**Figure 1 — Direct reads versus an informer cache.**

```mermaid
flowchart LR
    subgraph Direct["Direct API reads"]
        W1["Worker A"] -->|"GET"| API1["API server"]
        W2["Worker B"] -->|"GET"| API1
        W3["Worker C"] -->|"GET"| API1
    end
    subgraph Cached["Informer-backed reads"]
        API2["API server"] -->|"LIST then WATCH"| Cache["Local cache"]
        X1["Worker A"] -->|"Get"| Cache
        X2["Worker B"] -->|"Get"| Cache
        X3["Worker C"] -->|"Get"| Cache
    end
```

The tradeoff is straightforward: **cached reads reduce load, but may lag behind the API server.**

### Trace the execution 1 — Counting API reads

Assume 20 workers each perform 100 reconciliations, and each reconciliation fetches one object directly.

**Question:** How many object GET requests are issued? What changes if the workers read from a warm informer cache instead?

<details>
<summary>Show suggested answer</summary>

The direct-read implementation issues **2,000 GET requests**. A cache-based implementation can serve these 2,000 reads locally, although the informer still uses API LIST/WATCH traffic and a controller may make extra direct API calls when freshness matters.

</details>

## 2.2 LIST and WATCH

LIST and WATCH have complementary roles:

- **LIST** provides an initial collection of objects and a collection `resourceVersion`.
- **WATCH** delivers subsequent events such as `ADDED`, `MODIFIED` and `DELETED` from a suitable starting version.

The objective is to initialize a local view and then keep it up to date incrementally.

**Figure 2 — Bootstrap from a snapshot, then follow changes.**

```mermaid
sequenceDiagram
    participant I as Informer client
    participant A as API server
    participant C as Local cache
    I->>A: LIST resources
    A-->>I: Objects + list resourceVersion
    I->>C: Install initial objects
    I->>A: WATCH from list resourceVersion
    A-->>I: ADDED / MODIFIED / DELETED events
    I->>C: Apply changes in watch order
```

For example:

```text
LIST returns: A, B                 snapshot resourceVersion: 100
WATCH event: MODIFIED A            later resourceVersion: 101
WATCH event: DELETED B             later resourceVersion: 102
WATCH event: ADDED C               later resourceVersion: 103
Local objects: A, C
```

The version labels above are illustrative. Kubernetes `resourceVersion` is **opaque** to clients: do not parse it as an integer or assume numerical ordering is a valid generic comparison. Preserve and pass the version as required by the Kubernetes API.

There are newer API mechanisms that can stream initial objects through a watch request; the classical LIST-then-WATCH pattern is still the most useful starting point for learning.

### Trace the execution 2 — Applying watch events

Starting from a LIST snapshot containing A and B, apply `MODIFIED(A)`, `DELETED(B)`, and `ADDED(C)`.

**Question:** Which keys remain in the cache?

<details>
<summary>Show suggested answer</summary>

**A and C.** A's local object is updated, B is removed and C is inserted. This assumes the events are applied in the correct stream order.

</details>

## 2.3 Building a Simple Local Cache

A minimal resource cache needs three operations:

- `Replace(snapshot)`: atomically install a complete set of objects from a LIST.
- `Apply(event)`: insert, modify or delete an object after receiving a valid ordered event.
- `Get(key)`: return an object to a reconciliation worker.

**Figure 3 — Snapshot replacement and incremental updates.**

```mermaid
flowchart TD
    SNAP["LIST snapshot"] --> REPLACE["Replace entire local map"]
    REPLACE --> MAP["Key → object cache"]
    EVT["WATCH event"] --> APPLY{"Event type"}
    APPLY -->|"ADDED or MODIFIED"| UPSERT["Upsert object"]
    APPLY -->|"DELETED"| DELETE["Remove object"]
    UPSERT --> MAP
    DELETE --> MAP
    MAP -->|"Get(key)"| WORKER["Reconciliation worker"]
```

A `sync.RWMutex` can guard the map. For this chapter's educational example, we also clone objects on writes and reads to prevent callers from mutating shared cached state through map or slice references.

Start with [Cache Stage 1 — single-goroutine local store](../../examples/cache/stage01_local_store/store.go) and its [tests](../../examples/cache/stage01_local_store/store_test.go). It supports snapshot replacement, upsert, delete and Get, but deliberately has no concurrency or defensive-copy guarantee. Inspect that limitation before moving to [Stage 2 — synchronized, copy-in/copy-out store](../../examples/cache/stage02_safe_store/store.go) and its [tests](../../examples/cache/stage02_safe_store/store_test.go).

The existing [full reference cache](../../examples/cache/cache.go) remains available at the **end** of the learning progression. None of these examples implements watch reconnection or guarantees that snapshots and event streams are coordinated; those responsibilities belong to real LIST/WATCH machinery.

### Trace the execution 3 — Avoiding shared-object mutation

Suppose `Get("ns/A")` returns an object with a `Labels` map. A worker modifies `Labels["team"]` without contacting the API server.

**Question:** What could happen if the cache returns its internal object directly?

<details>
<summary>Show suggested answer</summary>

The worker might mutate the cache's internal map, causing **data races**, corrupted shared state and apparent changes that never came from the API server. A defensive copy is a simple way to prevent this in our toy implementation. In client-go, informer-returned objects are generally treated as immutable; code that needs to modify an object should make a deep copy.

</details>
