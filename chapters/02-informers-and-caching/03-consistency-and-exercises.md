# Consistency, Recovery and Scalability

A cache removes many unnecessary API calls, but it creates new failure modes. This section makes the tradeoffs explicit.

## 2.7 Cache Consistency and WATCH Recovery

### Stale reads are expected

A successful API write may become visible to another component before a controller's informer has processed the corresponding event. The controller might briefly read an older object from its local cache.

This means:

- Cache reads are efficient but **not linearizable**.
- A reconciler should be idempotent and safe to retry.
- API mutations should use appropriate concurrency control, typically including `resourceVersion` preconditions where applicable.
- When a decision requires fresher state, use a direct API request or another suitable consistency mechanism.

**Figure 7 — A cached read can lag behind an API write.**

```mermaid
sequenceDiagram
    participant W as Worker
    participant API as API server
    participant INF as Informer
    participant CACHE as Cache
    W->>API: Update object
    API-->>W: Success
    W->>CACHE: Get(object)
    CACHE-->>W: Older cached version
    API-->>INF: Watch update arrives later
    INF->>CACHE: Update cache
    W->>CACHE: Get(object) again
    CACHE-->>W: Updated cached version
```

The correct response to an API conflict is normally to refresh the relevant state, recompute the intended change and retry with limits or backoff—not blindly overwrite someone else's update.

### What if WATCH disconnects?

A watch is a long-running request, not a guaranteed permanent connection. Clients must reconnect, and sometimes they cannot resume from a version the API server still retains.

When an older requested `resourceVersion` is no longer available, the API may return **HTTP 410 Gone**. The client must recover by establishing a fresh snapshot and resuming from a suitable version. A simple reconnect using the same expired version is insufficient.

**Figure 8 — Recovery after an expired watch version.**

```mermaid
flowchart TD
    WATCH["Watch changes"] --> END{"Watch ended?"}
    END -->|No| WATCH
    END -->|Yes| RETRY["Attempt to re-establish watch"]
    RETRY --> GONE{"Version expired, HTTP 410?"}
    GONE -->|No| WATCH
    GONE -->|Yes| LIST["Obtain fresh consistent snapshot"]
    LIST --> REPLACE["Rebuild or replace cached view"]
    REPLACE --> NEW["Resume from fresh resourceVersion"]
    NEW --> WATCH
```

This figure is a conceptual recovery outline. Real `client-go` handles additional error conditions, backoff, watch bookmarks, stream lifecycle and synchronization. Modern Kubernetes can also provide initial state through watch streaming; consult the Kubernetes API documentation for version-specific details.

### Trace the execution 7 — Recovering from 410

A cache was built from LIST version `rv-old`. After a disconnect, the client tries to WATCH from `rv-old`, but the API returns HTTP 410.

**Question:** Should it repeatedly retry the same old version, or rebuild its view?

<details>
<summary>Show suggested answer</summary>

It must **re-establish a fresh state**, normally by LIST/relist (or an API-supported equivalent initial-events path), and start observing changes from a suitable new version. Simply retrying an expired version cannot reconstruct events that are no longer available.

</details>

## 2.8 Performance and Scalability

At scale, informer design raises questions beyond correctness:

| Pressure | Why it matters | Potential mitigation |
| --- | --- | --- |
| Many controllers LIST simultaneously | Bursts in API and storage work | Spread startup times; share informers within processes |
| Large cached collections | High memory usage | Narrow selectors where appropriate; consider metadata-only views |
| Slow event handlers | Notification lag | Keep handlers lightweight; enqueue keys |
| Watch disconnections | Reconnect and relist work | Backoff, observability, appropriate version handling |
| Hot resource updates | Repeated reconciliation attempts | Deduplication and rate-limited workqueues |
| Cache staleness | Incorrect assumptions about current state | Idempotency, version-aware writes, direct reads when necessary |

**Watch bookmarks** can provide progress markers for a watch; do not assume they arrive at a fixed frequency. A bookmark does not mean every handler has finished processing the corresponding state.

One nuance: a controller process with ten shared-informer consumers may use one cache for a resource collection; ten separately deployed processes generally each have their own cache unless another architecture explicitly shares data.

## 2.9 Interview and Coding Exercises

Attempt each exercise before clicking **Show suggested answer**.

### 1. Design: You have 100,000 Pods and 20 workers. Compare direct GET per reconcile, polling every second, and a shared informer.

<details>
<summary>Show suggested answer</summary>

A direct GET on each reconciliation makes request volume proportional to processing frequency, adds per-reconcile latency, and increases API-server load. Polling 100,000 Pods individually every second would be approximately **100,000 GETs per second**, even when nothing changes (a batched LIST has different costs and still creates substantial repeated traffic). A shared informer performs LIST/WATCH to maintain a local cache, so 20 workers can read cached objects without an API request per reconciliation. Trade-offs include cache memory, watch traffic, eventual consistency, initial synchronization, and recovery after watch interruptions.

</details>

### 2. Correctness: A controller updates an object successfully, then its informer returns the old version. How can it avoid an incorrect follow-up mutation?

<details>
<summary>Show suggested answer</summary>

Treat the informer cache as potentially stale. Use `metadata.resourceVersion` preconditions or optimistic concurrency for writes; on a conflict, re-read current state and recompute the desired mutation rather than blindly retrying a stale patch. For destructive or expensive side effects, obtain sufficiently fresh state and use idempotency or fencing as appropriate. A cache read alone does not prove the latest state.

</details>

### 3. Recovery: A watch disconnects and its resource version expires. Explain how to re-establish a coherent cache.

<details>
<summary>Show suggested answer</summary>

When a watch resource version is too old (commonly HTTP 410 Gone), the controller must re-establish a valid snapshot, typically via LIST, and resume WATCH from an appropriate resource version. The informer/Reflector machinery coordinates the replacement snapshot and subsequent events; arbitrary blind retries with the expired version cannot recover. Reconciliation should remain idempotent because events may be duplicated or coalesced around recovery.

</details>

### 4. Concurrency: Why must informer objects be treated as immutable? What can go wrong with shallow copies of nested maps?

<details>
<summary>Show suggested answer</summary>

Informer cache objects can be shared among handlers and workers. Mutating a shared object risks data races and corrupting the cache's view for other readers. A shallow struct copy still aliases nested maps, slices, or pointers. Deep-copy the Kubernetes object before modifying it (for example, `obj.DeepCopy()`), and use API writes with appropriate concurrency checks. Reading from the cache does not grant ownership of its returned object.

</details>

### 5. Architecture: Explain DeltaFIFO versus the controller workqueue and why they are not interchangeable.

<details>
<summary>Show suggested answer</summary>

`DeltaFIFO` is part of the informer pipeline; it accumulates object-change deltas used to keep the local cache synchronized and notify event handlers. The **controller workqueue** tracks resource keys requiring reconciliation and can deduplicate or requeue the same key based on processing state and errors. DeltaFIFO's concern is delivering cache updates; the controller workqueue's concern is scheduling reconciliation. They operate at different layers and have different ownership and retry semantics.

</details>

## Production references

- [Kubernetes API concepts](https://kubernetes.io/docs/reference/using-api/api-concepts/)
- [client-go architecture](https://github.com/kubernetes/client-go/blob/master/ARCHITECTURE.md)
- [Kubernetes sample controller](https://github.com/kubernetes/sample-controller)

Next: **Chapter 3 — Building a Kubernetes Controller**, combining the informer from this chapter with the workqueue from Chapter 1.
