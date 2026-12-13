# 1.1–1.2 Controller Fundamentals and Why Workqueues Exist

## Reconciliation: desired versus observed state

Kubernetes is declarative: a user submits the state they want, rather than scripting every step required to achieve it.

For example, a Deployment declares a desired replica count. The Deployment controller manages ReplicaSets, and the ReplicaSet controller creates or removes Pods to approach its own desired count. These controllers are separate reconciliation loops.

A typical reconciliation follows three steps:

1. Read desired state.
2. Inspect observed state.
3. Make changes to narrow the gap.

The process repeats as resources change or failures occur.

**Idempotency matters.** A controller may see the same resource key repeatedly. Retrying should not accidentally provision duplicate infrastructure or apply destructive actions twice.

## Why not reconcile directly inside the event handler?

Imagine a controller watching thousands of resources. Performing reconciliation synchronously for every update has drawbacks:

- A slow API call can block event handling.
- Multiple notifications for the same resource can cause redundant work.
- Two workers might race while modifying the same resource.
- Immediate retries during an outage can overload the API server.
- Unbounded processing can exhaust CPU, memory or downstream capacity.

A workqueue **separates event ingestion from processing**. Event handlers enqueue resource identifiers; workers pull keys and reconcile them.

## Enqueue keys, not object snapshots

A common controller pattern is to enqueue `namespace/name`, not the full object. By the time a worker runs, several updates may have occurred.

The worker typically fetches the object using an informer-backed lister (its cache may be stale), and uses API-server reads or conflict retries when stronger freshness is needed. Controllers must account for resource deletion and concurrent modification.

A queue is **not an event history**. It tracks which resources require attention.

## Level-triggered reasoning

Suppose desired replicas change from 3 to 5 and then to 8 before reconciliation starts. The controller can read the latest desired state and converge toward 8; it need not reproduce every intermediate change.

That is why deduplicating keys is usually safe for well-designed reconcilers. It also explains why periodically resyncing or requeuing can be useful when notifications are missed.

## Invariants we will build toward

- A key is queued at most once while pending.
- A key is processed by at most one worker at a time.
- An event arriving *during* processing causes the key to be processed again.
- Shutdown rejects new work while allowing already-enqueued work to drain.

Continue to [the concurrent workqueue](02-concurrent-queue.md).
