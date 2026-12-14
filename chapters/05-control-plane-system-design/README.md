# Chapter 5 — Kubernetes control plane system design

## Fleet management workshop (draft)

Read the [complete staff-level model interview](01-staff-level-fleet-design.md) for ten example answers, multi-tenant protection, upgrade orchestration, observability and a reusable answer framework.

Design a platform for 10,000 clusters, one million worker nodes, 20 regions and 500 tenants. Support cluster creation/deletion, node pool scaling, upgrades and operation tracking. Target 99.99% management API availability, regional isolation and independent workload execution. These are hypothetical interview requirements, not production measurements.

### 5.1 Establish boundaries

Clarify whether clusters span regions, whether management operations must continue during partitions, and which availability SLO applies to which endpoint. Assume regional clusters spanning availability zones, each with an independent logical Kubernetes control plane. The management plane manages cluster lifecycle, the Kubernetes control plane manages workloads, and the data plane runs workloads.

```mermaid
flowchart TD
    G[Global routing and tenant policy] --> R1[Regional management A]
    G --> R2[Regional management B]
    R1 --> D1[(Regional durable state A)]
    R2 --> D2[(Regional durable state B)]
    R1 --> C1[Cluster control planes A]
    R2 --> C2[Cluster control planes B]
    C1 --> W1[Worker nodes A]
    C2 --> W2[Worker nodes B]
```

**Pitfall:** zones and regions are different failure domains. A stretched cluster is possible but WAN latency, quorum placement, networking and storage complicate recovery. A fleet of independent regional clusters is not one stretched cluster.

### 5.2 Failure isolation

| Failure | Expected response |
| --- | --- |
| One zone fails | Surviving replicas serve if quorum and capacity remain |
| Global-to-region partition | Local Kubernetes control planes continue, global connectivity becomes Unknown |
| Regional management database unavailable | Pause unsafe management mutations, workloads remain independent |
| Complete regional outage | Invoke explicit disaster recovery policy |

Do not recreate a cluster simply because it is unreachable. Unknown connectivity is not proof of infrastructure failure. Regional controllers can continue accepted work only if local durable state, authorization, quota reservations and provider dependencies remain available.

### 5.3 Database and controller placement

Average region: 500 clusters and 50,000 nodes. At an illustrative 4 MB per node, raw storage is 200 GB per region and 4 TB globally. At one write per node per minute, the fleet produces about 16,667 writes/sec before amplification. Actual metadata sizes and update frequencies must be measured; the management plane should generally aggregate health instead of duplicating every Kubernetes object or heartbeat.

A shared database improves utilization and may simplify cross-region queries, but does not inherently reduce network latency. Evaluate write locality, quorum placement, hot partitions, resource isolation, schema rollout blast radius, backup and recovery. Regional or cell-based databases are a reasonable baseline for this isolation requirement; a shared distributed database is viable if it meets the same guarantees. Global inventory can use asynchronous projections with explicit freshness.

Regional controllers should watch regional partitions rather than each watching the entire fleet. Overlapping watch scopes and relists, not merely controller count, determine much of the API load.

### 5.4 Asynchronous API and durable operations

Authenticate, authorize, default and validate the request. Atomically persist desired cluster state, operation intent and client request deduplication record. Return HTTP 202 with an operation ID after commit. Discover pending work via durable events or polling/reconciliation; an in-memory workqueue is not durable state.

```mermaid
sequenceDiagram
    participant C as Client
    participant A as Regional API
    participant D as Durable database
    participant W as Controller
    C->>A: Create cluster with request key
    A->>D: Commit desired state and operation
    D-->>A: Committed
    A-->>C: 202 and operation ID
    W->>D: Discover pending operation
    W->>D: Claim and persist progress
```

Distinguish client idempotency key, operation ID, resource ID and downstream idempotency key. A repeated client key should return the existing operation for the same request, not silently accept a different payload.

### 5.5 Reentry and stale ownership

Scenario: controller A creates 100 VMs and crashes before recording success. Controller B acquires ownership through a conditional transaction, increments a monotonic fencing token and loads durable intent. Reconcile actual provider state rather than blindly replaying persisted progress.

If downstream idempotency keys exist, reuse the same durable key. Otherwise, deterministic resource names can provide resource-level idempotency **only if the provider atomically enforces uniqueness**. Verify ownership and desired configuration before adopting existing resources.

A lease does not stop a paused controller from resuming. Fencing tokens protect mutations only at boundaries that enforce them. Conditional database writes reject stale progress updates but do not prevent stale external requests. Checking a lease immediately before an RPC still leaves a race.

### 5.6 Ambiguous outcomes and exactly-once limitations

Remove downstream idempotency, fencing, unique names and strongly consistent listing. A timed-out create may have succeeded but be invisible, or may have failed. Both look identical to a recovering controller. No local lock or transaction can guarantee both exactly-once external creation and eventual progress under these assumptions.

```mermaid
flowchart TD
    P[Persist intent before RPC] --> C[Create resource]
    C -->|Confirmed| S[Persist success]
    C -->|Ambiguous| U[Unknown outcome]
    U --> R[Reconcile provider state]
    R -->|Verified matching resource| S
    R -->|Still ambiguous| U
    R -->|Retry policy permits| C
    R -->|Risk too high| M[Manual review]
```

Use exponential backoff and jitter, durable intent, provider correlation metadata if available, and explicit retry policies. Absence in an eventually consistent listing is not proof of failure. A fixed waiting period does not prove absence without a provider visibility bound. For reversible provisioning, bounded duplication risk and safe compensating cleanup may be acceptable; for destructive operations, prefer conservative escalation. Cleanup requires verified ownership and safety.

### 5.7 Interview pitfalls checklist

- Define requirements and failure domains before selecting technology.
- Separate management connectivity from workload health.
- Do not infer regional isolation from database distribution alone.
- Size by throughput and failure behavior, not just bytes.
- Persist intent before external side effects and before acknowledging acceptance.
- Do not confuse operation tracking with request deduplication.
- Reconcile actual state after crashes.
- Ask which guarantees downstream APIs actually enforce.
- Do not claim fencing works without enforcement at the mutation boundary.
- Do not promise exactly-once external execution without sufficient downstream guarantees.

### 5.8 Practice exercises (model answers available, interactive practice pending)

1. Multi-tenant protection across 20 API replicas and 200 workers: distributed admission, fair execution, database protection and spare capacity.
2. Fleet upgrade orchestration: canaries, disruption budgets, rollout pause and rollback.
3. Observability and SLOs: define request and operation SLIs, regional health freshness and incident response.
4. End-to-end review: revisit dependencies, capacity estimates and failure scenarios.

This is a design workshop draft, not a complete production architecture. Global quota behavior during partitions, disaster recovery objectives and provider contracts remain open design decisions.
