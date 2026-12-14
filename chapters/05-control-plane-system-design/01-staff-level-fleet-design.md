# Staff-level model interview: Kubernetes fleet management

Use this companion to the [failure-mode workshop](README.md). The scenario is 10,000 clusters, one million nodes, 20 regions, 500 tenants and a 99.99% management API availability target. All figures are illustrative. The ten sections allocate 57 minutes, leaving three minutes for summary and questions.

## 1. Requirements (5 minutes)

**Model answer:** I would clarify whether we manage infrastructure or cross-cluster workloads, whether clusters are regional, and what availability means for management APIs versus running workloads. Assume cluster lifecycle management, independent regional clusters, and workloads that survive management outages. Clarify peak operation rates, tenant skew, permitted concurrent mutations, regional partition behavior, and recovery point/time objectives (RPO/RTO).

**Staff signal:** Identify requirements that change architecture. **Pitfall:** Choose technologies before establishing scope.

## 2. Architecture (5 minutes)

**Model answer:** Separate global routing, identity, policy and inventory from regional lifecycle execution. Each regional cell owns authoritative cluster metadata and operation state, with replicas across zones. Each cluster has its own Kubernetes control plane and worker data plane. Global inventory is an asynchronous projection with freshness metadata. Avoid synchronous global dependencies for already authorized regional work.

```mermaid
flowchart TD
    C[Clients] --> G[Global routing and identity]
    G --> A[Regional API]
    Q[Regional quota service] --> A
    A --> D[(Regional durable state)]
    D --> I[Partitioned watch and cache]
    I --> F[Fair scheduler and retry queue]
    F --> W[Bounded controller workers]
    W --> P[Infrastructure provider]
    P --> K[Independent Kubernetes control planes]
    K --> N[Worker nodes]
    W --> D
    D --> V[Global inventory projection]
    A --> O[Observability]
    W --> O
```

**Staff signal:** Define authoritative state, ownership and dependencies. **Pitfall:** A nominally regional system still depends synchronously on a global service for every operation.

## 3. Capacity and database (5 minutes)

**Model answer:** Average region has 500 clusters and 50,000 nodes, but size for skew and peaks. At 4 MB per node, raw storage is 200 GB per region and 4 TB globally. One update per node per minute gives about 833 regional and 16,667 global writes/sec; at ten seconds this rises to 5,000 and 100,000. Exclude replication, indexes and transaction amplification from these initial estimates. Measure actual metadata and aggregate health instead of copying every Kubernetes heartbeat.

Choose strongly consistent regional or cell-based databases initially because isolation is explicit. A shared distributed database is viable if quorum placement, write locality, resource budgets and failure boundaries satisfy the SLO. Use asynchronous inventory projections for cross-region queries. Revisit cell size as utilization and operational overhead become measurable.

**Staff signal:** Make a decision with criteria for revisiting it. **Pitfall:** Storage capacity alone does not establish throughput or failure isolation.

## 4. Asynchronous API and durable state (5 minutes)

**Model answer:** Authenticate, authorize, default, validate and admit requests. Atomically commit desired state, operation intent and client deduplication record. Return HTTP 202 with an operation ID only after commit. Use a durable event/outbox or periodic reconciliation to discover pending work. A repeated client key with identical payload returns the existing operation; a conflicting payload is rejected.

```http
POST /v1/regions/us-east/clusters
Idempotency-Key: request-123
```

```json
{"name":"training-cluster","nodeCount":100,"version":"1.35"}
```

```json
{"operationId":"op-456","clusterId":"cluster-789","status":"Pending"}
```

Cluster records contain tenant, region, spec, status and generation. Operation records contain ID, resource ID, type, target generation, state, owner, lease expiry, fencing token and durable per-step intent. Expose GET operation status. Distinguish client request key, operation ID, resource identity and downstream idempotency key.

**Staff signal:** Close the commit-to-enqueue crash window. **Pitfall:** Treating an in-memory queue as durable execution state.

## 5. Controllers and concurrency (5 minutes)

**Model answer:** Watch regional partitions, share informer caches and enqueue resource keys into deduplicating rate-limited queues. Use bounded workers and serialize conflicting operations per resource while allowing independent resources to proceed. Start with leader election if throughput permits, then shard ownership by cluster or cell. Persist ownership and progress, and use backoff, jitter and retry budgets. Avoid holding workers during long provider waits: persist progress and requeue for later inspection.

Local dirty/processing sets only deduplicate within one queue instance. Distributed ownership needs a separate mechanism. Watch overlap and relists drive API load, not simply controller count. See [Chapter 1](../01-kubernetes-workqueue/README.md).

**Staff signal:** Separate execution concurrency from durable active operations. **Pitfall:** Increasing workers without measuring downstream bottlenecks.

## 6. Recovery and correctness (8 minutes)

**Model answer:** Assume a crash after an external side effect but before recording success. Persist intent before RPCs, claim ownership conditionally, increment a monotonic fencing token and inspect actual infrastructure. Reuse durable downstream idempotency keys or deterministic names with atomic uniqueness enforcement. Verify ownership and spec before adoption.

If a provider offers neither guarantee and listings are eventually consistent, a timeout followed by an empty listing cannot distinguish failure from hidden success. Exactly-once creation with eventual progress cannot be guaranteed. Record Unknown, reconcile with backoff, and use risk-based retry, compensation or manual escalation. A fixed wait proves nothing without a visibility bound. A fencing token works only where enforced; database fencing does not stop stale external requests.

See the [workshop](README.md) for the recovery diagrams and failure scenarios.

**Staff signal:** State impossibility boundaries explicitly. **Pitfall:** Assuming lease expiry stops a paused controller.

## 7. Multi-tenant protection (10 minutes)

Scenario: 20 API replicas, 200 workers, 500 tenants, 2,000 normal QPS and one tenant submitting 50,000 modifications.

**Model answer:** Protect each bottleneck separately: request admission, durable backlog, execution scheduling and downstream capacity. Reject excess requests with 429 and appropriate retry guidance; do not let retries amplify overload.

```mermaid
flowchart TD
    T[Tenant requests] --> A[Hierarchical API rate limits]
    A --> B[Pending and active operation quotas]
    B --> F[Per-tenant fair queues]
    F --> W[Bounded reconciliation workers]
    W --> D[Database and provider budgets]
    D --> R[Backoff and retry budget]
    R --> F
```

### 7.1 Distributed rate limiting

Independent replica-local buckets cannot enforce a strict shared limit. Use a regional allocator to atomically debit project, folder and organization budgets when granting batches of tokens. Replicas consume grants locally. Bind grants to an epoch or validity window, prevent double spending and account for outstanding grants when refilling or changing limits. Batching trades precision and utilization for fewer RPCs. Expired rate tokens should not simply be refunded as if unused; concurrency reservations require distinct release and reconciliation semantics. Define clock assumptions and maximum outstanding grants. For strict global quotas, preallocate bounded regional budgets; do not independently mint quota during partitions. Existing valid grants may be consumed under policy, while new grants fail closed or use an explicitly bounded fallback.

### 7.2 Fair execution

Use logical per-tenant queues with weighted deficit round robin or another cost-aware fair scheduler. Apply global worker bounds and per-tenant concurrency ceilings. For four equal-weight active tenants and 200 workers, the target share is 50 each; one active tenant may borrow up to 200 if downstream limits permit. When another tenant arrives, stop granting borrowed slots and reclaim them as short reconciliation steps complete. This is not an instantaneous guarantee with nonpreemptible work. Reserve headroom or bound step duration when latency guarantees require it. Track long-lived operations separately from worker occupancy.

### 7.3 Database protection

Separate budgets for expensive LISTs, mutations, background scans and recovery traffic. Use indexed pagination, bounded transaction retries, scoped watches, shared caches and cost-weighted admission. Reserve recovery capacity and apply downstream backpressure before saturation.

### 7.4 Hierarchy and utilization

Hard resource quotas are not elastic shares. Enforce all applicable hierarchy levels atomically or through bounded reservations. Borrow only elastic capacity under an explicit policy. Track queue age, rejection rates, per-tenant utilization and downstream saturation. Start with simple weighted fairness and tune using measurements.

| Mechanism | Bottleneck protected |
| --- | --- |
| Rate limit | Request frequency |
| Pending quota | Durable backlog |
| Active operation quota | Long-running operations |
| Fair scheduling | Tenant starvation |
| Bounded workers | Execution saturation |
| Cost-weighted admission | Expensive queries |
| Retry budget | Retry amplification |

**Staff signal:** Balance isolation and utilization across layers. **Pitfall:** Treating all requests as equal cost or equating token buckets with concurrency quotas.

## 8. Fleet upgrades (5 minutes)

**Model answer:** Model durable fleet, cluster, node pool and node-level progress. Roll out in cumulative waves of 0.1%, 1%, 5%, 25% and 100% as an illustrative policy, with health gates before expansion. Select representative canaries across hardware, regions and workload profiles. Upgrade control planes and workers in a supported version-skew order. Use surge or blue-green strategies, maintenance windows, disruption budgets and capacity checks. Respect eviction constraints rather than silently bypassing them. Pause on regression, resume safely, and roll back only when supported; otherwise fix forward. Persist rollout checkpoints and limit simultaneous failures across cells.

**Staff signal:** Define safety gates and reversibility. **Pitfall:** Assuming every datastore or control-plane upgrade can be rolled back.

## 9. Observability and SLOs (5 minutes)

**Model answer:** Measure user-visible API and operation outcomes separately. A successful 202 does not mean provisioning is healthy. Instrument queue age, reconciliation freshness, operation completion, retry rates, lease conflicts, database saturation and provider latency. Break down by region and tenant with controlled metric cardinality. Alert on error-budget burn and sustained queue age rather than only queue length.

| SLI | Illustrative target |
| --- | --- |
| Eligible management API availability | 99.99% |
| Read API P99 | 200 ms |
| Mutation admission P99 | 500 ms |
| Cluster provisioning P95 | 15 minutes |
| Pending operation age P99 | 60 seconds |
| Cluster health freshness | 2 minutes |

A 30-day time-based 99.99% SLO allows 4.32 minutes of downtime; request-based budgets count failed eligible requests instead. Define eligibility, measurement windows and treatment of quota rejections. Validate targets against real requirements.

**Staff signal:** Measure outcomes, not just component health. **Pitfall:** Healthy API metrics can hide an unhealthy asynchronous execution system.

## 10. Regional failure and disaster recovery (4 minutes)

**Model answer:** A global-to-region partition does not imply cluster failure. Local workloads and previously admitted operations continue only while required local dependencies are healthy. Mark global inventory stale or Unknown. Other regions remain independent. Do not automatically transfer regional ownership because the original owner may still execute. Disaster recovery requires explicit ownership transfer, enforcement at mutation boundaries, verified infrastructure state, tested backups and RPO/RTO. For regional workload resilience, prefer independent clusters with application-level replication and traffic failover.

**Staff signal:** Distinguish HA, isolation and disaster recovery. **Pitfall:** Recreating unreachable resources or failing over without fencing the old owner.

## Reusable answer framework

For each decision explain requirement, decision, rationale, failure behavior, trade-off and evolution trigger. For example: choose regional databases for isolation, accept reduced pooling efficiency and operational overhead, then revisit cell consolidation if measured utilization warrants it and failure boundaries remain acceptable.

| Dimension | Functional design | Staff-level extension |
| --- | --- | --- |
| Architecture | Components | Ownership and failure boundaries |
| Scaling | Replicas and workers | Bottleneck budgets and evolution |
| Reliability | Retries | Ambiguous outcomes and retry amplification |
| Concurrency | Locks | Invariants and enforcement boundaries |
| Tenancy | Rate limits | Fairness, cost and utilization |
| Rollout | Upgrade sequence | Health gates and reversibility |
| Observability | Metrics | User-visible SLIs and error budgets |

These are model answers, not a universal staff-level hiring rubric or a validated production specification. Practice the follow-ups without reading the answers. Open decisions include provider contracts, regional quota allocation, exact SLO definitions, capacity measurements and disaster recovery objectives.
