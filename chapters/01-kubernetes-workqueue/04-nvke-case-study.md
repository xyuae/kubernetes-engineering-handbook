# 1.9 — Case Study: Delayed Reconciliation in NVIDIA Kubernetes Engine

> **Source study, not a copied implementation.** This lesson examines publicly available source in [NVIDIA Kubernetes Engine (NVKE)](https://github.com/dsx-ai-factory/nvke). The delayed-heap code in our own [example](../../examples/workqueue/delayed.go) is independently written for teaching and is **not claimed to be NVKE's implementation**. NVIDIA describes NVKE as public-preview software; its code and APIs may change.

## A real operational reason to retry later

NVKE provides a management plane for GPU infrastructure that can create and manage Kubernetes workload clusters. Its [nodepool controller](https://github.com/dsx-ai-factory/nvke/blob/main/controller/internal/controllers/nodepool/controller.go) reconciles node pools and can delay a retry when a control-plane mutation is temporarily blocked.

In the upstream `Controller.Reconcile` method, a specific `db.ErrControlPlaneMutationBlocked` condition returns a controller-runtime `reconcile.Result` with `RequeueAfter: 30 * time.Second` and no error. This is an example of **deliberate retry scheduling**, rather than a busy loop.

Reference: [NVKE nodepool controller.go](https://github.com/dsx-ai-factory/nvke/blob/main/controller/internal/controllers/nodepool/controller.go) (look for `ErrControlPlaneMutationBlocked` and `RequeueAfter`).

## Read the actual NVKE code, one decision at a time

The small snippets below come from [NVKE's NodePool controller at a pinned upstream revision](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L45-L107) (Apache-2.0). They are **excerpts**, not standalone Go programs: method receivers, dependencies, and error handling around the snippets are omitted. Follow the line links for the complete, compilable implementation.

### Step 1 — Turn a node change into a NodePool reconciliation

NVKE's manager setup registers both a NodePool source and a Node source. A Node event is mapped to the **owning NodePool key**, not treated as an instruction to reconcile an arbitrary node in the NodePool controller.

**Actual NVKE excerpt — node-to-pool mapping** ([lines 55–60](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L55-L60)):

```go
if node.NodePoolID == uuid.Nil {
    return nil, nil
}
return []dbreconcile.Key{dbreconcile.NodePoolKey(node.NodePoolID)}, nil
```

The two corresponding sources are [`NewNodePoolSource` and `NewNodeSource`](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L45-L53). This is the same fundamental idea as our [workqueue's `Add(key)`](../../examples/workqueue/workqueue.go): enqueue a **resource identity** so a controller can read current state later. It does **not** prove that NVKE stores keys in the same `dirty` and `processing` maps that we built.

**Question:** A Node has no NodePoolID. Which NodePool key does the mapper emit?

<details>
<summary>Show suggested answer</summary>

None. The function returns `nil, nil`. There is no parent NodePool to reconcile from this Node event. This is different from returning an error, which would mean the mapping operation itself failed.

</details>

### Step 2 — A blocked mutation becomes a delayed retry

The NodePool controller starts a database transaction with `RunInTx`, reads the NodePool by ID, and—for a control-plane pool—reads the parent cluster using `GetClusterForUpdate` before checking whether a mutation is blocked. If permitted, it obtains the NodePool through `GetNodePoolForUpdate` and calls `reconcileNodePool` within the same transaction. Outside the transaction, it treats the recognized blocked condition differently from an ordinary error. These reads and locks **do not, by themselves, establish a globally latest-state guarantee**; that depends on database transaction isolation and concurrency semantics.

**Actual NVKE excerpt — the retry decision** ([lines 103–106](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L103-L106)):

```go
if errors.Is(err, db.ErrControlPlaneMutationBlocked) {
    return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
}
return reconcile.Result{}, err
```

The error originates from the [cluster mutation guard](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L83-L90), and the transaction wraps [`reconcileNodePool`](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L92-L102). The returned `nil` error on the delayed path is important: the reconciler deliberately asks its framework to retry later instead of returning the blocked condition as an unhandled failure.

**Compare to our educational workqueue** ([`AddAfter`](../../examples/workqueue/delayed.go)):

```go
q.AddAfter("nodepool-123", 30*time.Second)
```

That one-line call is **our analogy**, not an NVKE call site. NVKE returns a controller-runtime `reconcile.Result` rather than calling our queue. The caller decides *when* to retry; the framework handles *how* to schedule it.

**Question:** Would replacing the delayed return with `return reconcile.Result{}, err` preserve the same retry behavior?

<details>
<summary>Show suggested answer</summary>

No. Returning a non-nil error asks the reconciliation framework to handle a failure according to its error/retry policy, whereas `RequeueAfter` with a nil error explicitly requests a retry after the selected delay. The exact scheduling/backoff semantics are the framework's responsibility, not defined by this NodePool function.

</details>

### Step 3 — Reconcile desired state without over-provisioning

A controller must calculate new desired state from objects that **already exist**, not blindly create the full requested capacity again. During a NodeSet migration, NVKE counts nodes still attached to non-current NodeSets. It allows a bounded surge and calculates the target for the current NodeSet.

**Actual NVKE excerpts — core arithmetic** ([lines 188–211](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L188-L211)):

```go
surgeNodes := min(nodePool.MaxSurge, nodesInNonCurrentNodeSets)
```

```go
currentNodeSetDesiredCount := max(0, nodePool.DesiredCount-nodesInNonCurrentNodeSets+surgeNodes)
currentNodeSetDesiredCount = min(currentNodeSetDesiredCount, nodePool.DesiredCount)
```

**Important context:** The upstream code also disables control-plane surge in certain cases when a control-plane VIP is missing; see [lines 192–195](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L192-L195). The formula alone is *not* the full rollout policy. NVKE then only updates the NodeSet when its desired count differs from the calculated target ([lines 213–220](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L213-L220)).

For a concrete example, assume a NodePool desires **6 nodes**, **2 nodes** still belong to older NodeSets, and `MaxSurge = 1`. With surge permitted, the current NodeSet target is `6 - 2 + min(1, 2) = 5`. When those two old nodes disappear, the target becomes `6`. This is a **worked example of the formula**, not a claim about any running NVIDIA cluster.

**Question:** With `DesiredCount = 6`, 2 old nodes, and `MaxSurge = 1`, why is the current NodeSet target 5 rather than 6?

<details>
<summary>Show suggested answer</summary>

Two nodes already exist outside the current NodeSet and must still count toward capacity. One additional node is permitted as surge while replacing them, so `6 - 2 + 1 = 5`. Targeting 6 immediately would ignore old nodes and exceed the desired-plus-allowed-surge capacity. The production code also applies the final cap and control-plane safety conditions.

</details>

### Step 4 — Compare already-loaded objects before replacing a NodeSet

A reconciliation often runs more than once. Here, NVKE first loads the current NodeSet from the database if the pool has a `CurrentNodeSetID`, then passes the **already-loaded** NodePool and NodeSet into a comparison helper. The helper does **not** fetch database state or determine whether other database records changed. See the [caller's reads and call site](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L134-L145).

**Actual NVKE excerpt** ([lines 234–237](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L234-L237)):

```go
if !db.NodePoolNeedsNewNodeSet(nodePool, currentNodeSet) {
    return nodePool, currentNodeSet, nil
}
```

**Actual NVKE helper — in-memory comparison** ([`node_sets.go` lines 48–51](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/db/node_sets.go#L48-L74)):

```go
func NodePoolNeedsNewNodeSet(nodePool NodePool, current NodeSet) bool {
    return nodePool.CurrentNodeSetID == nil ||
        !NodePoolMatchesNodeSet(nodePool, current)
}
```

[`NodePoolMatchesNodeSet`](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/db/node_sets.go#L48-L74) compares Kubernetes version, reserved memory, teleport settings, and provider-specific payloads in the supplied values. It performs **no SQL query or database call**.

The early return skips **creating a replacement NodeSet** when the compared configuration matches. It does **not** skip the database reads earlier in reconciliation, prevent all later reconciliation work, or prove end-to-end idempotency. If a replacement is needed, the function obtains a provider client and builds a NodeSet ([lines 239–247](https://github.com/dsx-ai-factory/nvke/blob/598ad6149d0c4210fa23363e97b23090f15441ac/controller/internal/controllers/nodepool/controller.go#L239-L247)). Correctness across concurrent transactions and downstream effects requires separate analysis.

**Question:** Why is a no-change guard especially valuable when a controller can be requeued by multiple event sources?

<details>
<summary>Show suggested answer</summary>

Different Node and NodePool events can cause repeated reconciliations for the same parent key. The caller has already loaded the relevant objects; the pure comparison avoids unnecessary **replacement NodeSet creation** when the configurations match. This is narrower than skipping the whole reconciliation or avoiding database reads. Transaction isolation and any external side effects require separate correctness guarantees.

</details>

### Put the concepts together

```text
Node or NodePool event
    → map event to NodePool key
    → read NodePool state within a database transaction
       ├── mutation blocked → RequeueAfter(30 seconds)
       ├── loaded NodePool and NodeSet configurations match → skip replacement
       └── desired state differs → calculate and persist target NodeSet state
```

The database reads occur in the calling reconciler; the `NodePoolNeedsNewNodeSet` helper only compares values passed to it. They should not be described as guaranteed to see the globally latest committed state without verifying the database implementation and isolation level. The branches are simplified teaching paths, not a complete NVKE control-flow diagram. Readers can now compare **key mapping**, **delayed retry**, **desired-state calculations**, and **no-op reconciliation** against the queue and controller patterns introduced earlier in the book.

## A simplified flow

```mermaid
flowchart TD
    A[NodePool change or related Node event] --> B[NVKE NodePool reconciler]
    B --> C[Read current state in a database transaction]
    C --> D{Control-plane mutation blocked?}
    D -->|Yes| E[Return delayed requeue request]
    D -->|No| F[Reconcile desired node-pool state]
    E --> G[Controller-runtime schedules later reconciliation]
    G --> B
    F --> H[Return result]
```

The diagram summarizes a path visible in the upstream code. It does not show every NVKE controller or guarantee that the entire operation is completed in one reconciliation.

## Compare the three layers

| Layer | Responsibility | Source |
| --- | --- | --- |
| Our educational `AddAfter` | Schedule a key in a local min-heap, then call `Add` when due | [delayed.go](../../examples/workqueue/delayed.go) |
| NVKE nodepool reconciler | Decide when a node pool needs another attempt | [nodepool/controller.go](https://github.com/dsx-ai-factory/nvke/blob/main/controller/internal/controllers/nodepool/controller.go) |
| NVKE reconciliation framework | Connect database-backed sources and controller reconciliation to controller-runtime | [dbreconcile](https://github.com/dsx-ai-factory/nvke/tree/main/controller/internal/controllers/dbreconcile) |

The important insight: **the reconciler decides *why* and *when* work should be retried; the scheduler decides *how* to wake it efficiently**. We should not assume that NVKE internally uses the same min-heap implementation we wrote.

## Follow the source together

1. Start at [NodePool Controller](https://github.com/dsx-ai-factory/nvke/blob/main/controller/internal/controllers/nodepool/controller.go): find `SetupWithManager`, `Reconcile`, and `RequeueAfter`.
2. Explore [dbreconcile](https://github.com/dsx-ai-factory/nvke/tree/main/controller/internal/controllers/dbreconcile): understand how its data sources emit keys and how reconciler requests are dispatched.
3. Compare our [delayed-workqueue code](../../examples/workqueue/delayed.go) and [tests](../../examples/workqueue/delayed_test.go) against the behavior a production-oriented controller needs.
4. Read the [NVIDIA architecture overview](https://docs.nvidia.com/nvke/documentation/overview/what-is-nvke) to understand management clusters, workload clusters, Cluster API, and bare-metal infrastructure providers.

## Questions to try before revealing the answers

### 1. Why return a delayed retry when a control-plane mutation is blocked, instead of retrying immediately?

<details>
<summary>Show suggested answer</summary>

The blocked condition may persist beyond the current reconciliation. Immediate retries can consume CPU and add database/API traffic without making progress. A delayed requeue avoids a hot loop, preserves the reconciliation model, and gives the external condition time to change. In NVKE's reviewed nodepool path, this particular condition requests a retry after 30 seconds.

</details>

### 2. Does NVKE's `RequeueAfter` prove that its controllers use our heap and channel implementation?

<details>
<summary>Show suggested answer</summary>

No. `RequeueAfter` is an API-level scheduling request from the reconciler. Our heap plus wakeup channel is one educational design for implementing similar semantics. NVKE integrates with controller-runtime and its own database-backed reconciliation components; the underlying scheduling internals must be checked in the actual dependencies or implementation before making such a claim.

</details>

### 3. What correctness rules must hold when a NodePool changes while its previous reconciliation is still executing?

<details>
<summary>Show suggested answer</summary>

The system needs consistent resource ownership and safe concurrency control. A later change must eventually trigger another reconcile, but two workers should not concurrently mutate the same logical resource without coordination. Reconcile against current desired state, use transactional or optimistic concurrency appropriately, and make external operations idempotent so retries do not duplicate effects. Our `dirty` and `processing` sets demonstrate one in-process coordination mechanism, not a substitute for distributed database safeguards.

</details>

## Source attribution

NVIDIA Kubernetes Engine is developed by NVIDIA and contributors and is distributed under the [Apache 2.0 license](https://github.com/dsx-ai-factory/nvke/blob/main/LICENSE). This handbook links to upstream sources and provides independently written, illustrative code rather than copying substantial upstream implementations.
