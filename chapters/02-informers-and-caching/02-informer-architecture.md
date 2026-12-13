# Understanding the client-go Informer Pipeline

The simple store from the previous section is only one piece of the system. A production-grade controller also needs reliable stream consumption, buffering, event notifications and shared access.

## 2.4 Reflector and DeltaFIFO

The **Reflector** drives Kubernetes API observation. Conceptually, it obtains an initial state and follows subsequent changes, handling restarts and relists when required.

The Reflector places observed changes in a **DeltaFIFO**. Unlike the workqueue from Chapter 1, DeltaFIFO stages **object change deltas** for informer processing. It is not the user controller's workqueue and should not be conflated with it.

**Figure 4 — Two distinct queues with distinct responsibilities.**

```mermaid
flowchart TD
    API["API server"] -->|"LIST / WATCH"| REF["Reflector"]
    REF --> DF["DeltaFIFO: stage object changes"]
    DF --> HANDLE["Informer processing"]
    HANDLE --> INDEX["Indexer: object cache"]
    HANDLE --> EVENTS["Event handlers"]
    EVENTS --> WQ["Controller workqueue: resource keys"]
    WQ --> REC["Reconcile"]
    REC -->|"Read via lister"| INDEX
```

The division of labor matters:

| Component | Primary responsibility |
| --- | --- |
| Reflector | Observe resource collections and changes from the API |
| DeltaFIFO | Queue object changes for informer processing |
| Indexer | Store current objects and support indexed lookups |
| Shared informer | Maintain cache and dispatch notifications to registered handlers |
| Workqueue | Deduplicate resource keys and coordinate reconciliation |
| Reconciler | Compute and apply actions toward desired state |

The informer processing loop updates the cache and delivers notifications as appropriate. This chapter diagram is intentionally simplified; handler processing and internal buffering involve additional machinery.

### Trace the execution 4 — Which queue?

A Pod changes twice while a controller worker is busy.

**Question:** Which queue receives object-change information from the Reflector, and which queue should contain the Pod's `namespace/name` key for reconciliation?

<details>
<summary>Show suggested answer</summary>

**DeltaFIFO** receives the API observation changes for informer processing. The **controller workqueue** receives the Pod's key from an event handler. The controller workqueue can deduplicate multiple notifications for that key while preserving a later reconciliation when another update occurs during processing.

</details>

## 2.5 Shared Informers, Indexers and Listers

A **shared informer** allows multiple handlers and reconcilers inside one process to observe the same resource collection without independently maintaining duplicate LIST/WATCH pipelines.

An **Indexer** extends a key-value cache with lookup indexes. A **Lister** offers read-only access to cached objects, often using those indexes for efficient queries.

**Figure 5 — One informer, multiple consumers in the same process.**

```mermaid
flowchart TD
    API["API server"] -->|"LIST / WATCH"| SHARED["Shared informer"]
    SHARED --> IDX["Indexer"]
    SHARED --> H1["Handler A"]
    SHARED --> H2["Handler B"]
    H1 --> Q1["Queue A"]
    H2 --> Q2["Queue B"]
    Q1 --> R1["Controller A"]
    Q2 --> R2["Controller B"]
    R1 -->|"Lister"| IDX
    R2 -->|"Lister"| IDX
```

Sharing is normally **within a process** using a shared informer factory. Separate controller replicas do not automatically share an in-memory cache across processes. Multiple replicas can each maintain their own watches and cached state.

A cache is **not** a transactional source of truth. Reads can lag behind acknowledged API writes, and an object may be deleted between cache lookup and a subsequent API mutation.

### Trace the execution 5 — Two controllers

Controller A and Controller B both watch Pods in the same process. They each have their own workqueue but use the same shared informer.

**Question:** How many independent local informer caches are necessary for that collection? Do the two controllers need to share the same workqueue?

<details>
<summary>Show suggested answer</summary>

They can use **one shared informer and cache** for the same collection and configuration, while retaining **separate controller workqueues** because their reconciliation responsibilities are different.

</details>

## 2.6 Connect Informer Events to Chapter 1

The most common pattern is to register handlers that enqueue **keys**, leaving reconciliation and object lookup to the workers.

```go
// Illustrative pseudocode. The actual client-go handler APIs
// support additions, updates, and deletion tombstones.
onAddOrUpdate := func(namespace, name string) {
    queue.Add(namespace + "/" + name)
}
```

A reconciliation worker retrieves a key, reads its latest **available cached** object through a lister, and determines its next action. For changes, the worker calls the API server with appropriate authorization, conflict handling and idempotency.

**Figure 6 — The complete learning path so far.**

```mermaid
sequenceDiagram
    participant API as API server
    participant INF as Informer
    participant C as Local cache
    participant Q as Workqueue
    participant W as Worker
    API-->>INF: Resource change
    INF->>C: Update local object
    INF->>Q: Add(resource key)
    W->>Q: Get()
    Q-->>W: Key
    W->>C: Get cached object
    C-->>W: Current cached snapshot
    W->>API: Write changes if required
    W->>Q: Done(key)
```

This is the foundation for Chapter 3, where we will implement a complete controller and revisit what happens when writes fail or cache reads are stale.

### Trace the execution 6 — Why enqueue the key?

A Deployment-like resource changes its desired replica count from 3 to 5 and then 8 before a worker processes it.

**Question:** Why is queuing the key preferable to queuing both old object snapshots?

<details>
<summary>Show suggested answer</summary>

The worker can retrieve the latest **available** state and reconcile toward 8, instead of replaying obsolete intermediate desired states. The informer cache can still lag; controllers must tolerate another reconciliation when newer state arrives.

</details>
