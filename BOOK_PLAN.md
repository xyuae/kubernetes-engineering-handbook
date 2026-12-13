# Book Plan — Kubernetes Engineering Handbook

**Working title:** Kubernetes Engineering Handbook  
**Tagline:** Learn Kubernetes by building it.  
**Status:** Working editorial plan; not a published promise.

## 1. Vision and reader promise

Build the bridge between *using* Kubernetes and *engineering* Kubernetes-like infrastructure. Readers should be able to explain the design constraints behind core control-plane components, implement simplified versions in Go, test their concurrency and failure behavior, then recognize analogous patterns in publicly available production-oriented source.

**Reader promise:** By the end, a software engineer can design, implement, and reason about a controller; understand core Kubernetes control-plane data flows; and discuss scalability, consistency, and recovery trade-offs at senior/staff interview depth.

This is **not** a Kubernetes operations certification guide, a replacement for upstream documentation, or a collection of proprietary cloud infrastructure details.

## 2. Target audience and prerequisites

- **Primary:** Experienced software engineers who know basic Go and want to move into Kubernetes, platform engineering, cloud control planes, or distributed systems.
- **Secondary:** Kubernetes developers and senior/staff interview candidates who want deeper implementation and design practice.
- **Prerequisites:** Familiarity with Go goroutines, channels, mutexes, maps, HTTP, and containers. We introduce Kubernetes objects and control-plane components before requiring specialized knowledge.
- **Optional advanced track:** Readers with Kubernetes experience can skip the introductory sections and begin with invariants, failure scenarios, and design exercises.

## 3. What makes this handbook different

1. **First principles:** Start with a small implementation and explain where it breaks.
2. **Incremental code:** Each chapter adds one meaningful capability with runnable Go examples.
3. **State and invariants:** Clearly identify ownership, idempotency, resource versions, concurrency, and shutdown behavior.
4. **Real source studies:** Link to public Kubernetes, controller-runtime, and (where relevant) NVIDIA NVKE source. Distinguish verified upstream behavior from our illustrative designs.
5. **Interview practice:** Every learner-facing question has its own initially collapsed **Show suggested answer** disclosure, per [AGENTS.md](AGENTS.md).
6. **Tests that explain behavior:** Include race-detector tests, failure injection, and traceable execution timelines when practical.

## 3.1 Progressive, stage-by-stage source code (required)

**Do not expose the finished implementation at the start of a chapter.** Readers should encounter code in the order they would reasonably derive it:

1. Introduce the smallest valid solution for the assumptions stated at that stage.
2. Show a concrete limitation or failing scenario that motivates the next capability.
3. Add only the data structures or synchronization needed to address that limitation.
4. Demonstrate the change with a focused test and a short before/after explanation.
5. Repeat until the chapter reaches its full educational reference implementation.

Each major stage must have an **independently runnable code snapshot** and tests under an explicit versioned path. For Chapter 1, the proposed paths are:

```text
examples/workqueue/
├── stage01-fifo/             # Single-goroutine, no concurrency guarantee
├── stage02-concurrent/       # Mutex + condition variable
├── stage03-deduplication/    # Dirty-key tracking
├── stage04-processing/       # Exclusive ownership + Done
├── stage05-shutdown/         # Graceful drain
├── stage06-delayed/          # Heap-based AddAfter
├── stage07-rate-limited/     # Backoff + Forget
└── final/                    # Optional convenience reference
```

**Stages are learning checkpoints, not broken code:** each stage must be correct for its explicitly stated assumptions and scope. For example, Stage 1 is a valid single-goroutine FIFO; it is *not* advertised as safe for concurrent producers. Tests for future requirements should be introduced when readers encounter that requirement, rather than making earlier stages fail their normal test suites.

**Chapter navigation:** Link each section first to its own stage's source/tests and only then to later-stage or final code. Use a focused change summary or diff to explain what evolved. Avoid linking beginners directly to the final implementation as their primary code example. A final consolidated reference may remain available at the end of a chapter.

**Migration of existing examples:** Do not break existing links to `examples/workqueue/workqueue.go` while reorganizing. Treat the current implementation and pending delayed-scheduler PR as source material for stage snapshots, and migrate links in a reviewed PR with test coverage.

## 4. Proposed table of contents

### Part I — Building a Kubernetes controller (core path)

| Chapter | Working title | Build / exercise | Status |
| --- | --- | --- | --- |
| 1 | Workqueues and delayed reconciliation | Concurrent FIFO → dirty/processing sets → graceful shutdown → `AddAfter` → retries | [Ch. 1](chapters/01-kubernetes-workqueue/README.md) underway; delayed scheduler in PR #3 |
| 2 | Informers, LIST/WATCH, and local caches | Simplified watch-driven cache; cache consistency and ownership | [Ch. 2](chapters/02-informers-and-caching/README.md) draft exists |
| 3 | Building a reconciliation controller | Desired vs actual state, idempotency, finalizers, retries, status | Planned |
| 4 | Kubernetes API interactions | resourceVersion, optimistic concurrency, PATCH, watches, admission, CRDs | Planned |

**Part I capstone:** An original, small controller that manages a fictional resource lifecycle. It uses a queue, an informer-like event source, idempotent reconciliation, and tests for duplicate notifications and transient failures.

### Part II — Engineering for correctness and scale

| Chapter | Working title | Build / exercise |
| --- | --- | --- |
| 5 | Ownership, leases, and leader election | Leader handover, lost leases, fencing, and failover drills |
| 6 | Rate limiting, fairness, and multi-tenancy | Per-tenant and hierarchical admission limits; overload simulation |
| 7 | Durable asynchronous operations | API request → persisted intent → worker reconciliation → recovery |
| 8 | Scaling the control plane | Sharding, hot keys, watch fan-out, caches, quotas, and SLO analysis |

**Part II capstone:** Design a multi-tenant management service that survives retries, process crashes, and control-plane overload without duplicating expensive infrastructure operations.

### Part III — Production-oriented infrastructure case studies

| Chapter | Working title | Build / exercise |
| --- | --- | --- |
| 9 | Managed Kubernetes architecture | Management/control/data planes; regional boundaries; cluster provisioning |
| 10 | Cluster lifecycle and upgrades | Machine provisioning, rolling upgrades, rollback, drift reconciliation |
| 11 | GPU infrastructure and scheduling | GPU resource awareness, topology, fragmentation, node-pool behavior |
| 12 | Release engineering and reproducible builds | Versioned artifacts, rollout safety, build DAGs; NVKR as a possible source study |

**Part III capstone:** Design and review a simplified GPU Kubernetes management plane. Compare selected decisions to **verified** portions of public NVKE source without claiming that the educational code reproduces NVKE's internals.

> Chapter titles and ordering are provisional. Part I is the priority; later chapters should be adjusted based on reader feedback.

## 5. Standard chapter template

Every chapter should contain, where appropriate:

1. **Reader outcome** — a concrete skill the reader should gain.
2. **Motivating scenario** — an operational or development problem, with stated assumptions.
3. **Naive design** — the smallest understandable working approach.
4. **Failure analysis** — races, stale data, retries, crashes, or scalability limits.
5. **Improved design** — explain data structures, synchronization, state machines, and invariants.
6. **Runnable Go example** — code under `examples/`, with instructions for running it.
7. **Verification** — deterministic tests where possible; `go test ./...` and `go test -race ./...`.
8. **Real-system connection** — source links and an accurate, small architecture diagram when useful.
9. **Interview questions and exercises** — **every question has its own `<details><summary>Show suggested answer</summary>` section immediately after the prompt**.
10. **Limitations and next steps** — explicitly differentiate teaching simplifications from Kubernetes/client-go and production systems.

Answers should explain the *reasoning*, not merely provide a yes/no result. Preserve the repository-wide rule in [AGENTS.md](AGENTS.md).

## 6. Source-study policy: Kubernetes, NVKE, and NVKR

- **Kubernetes/client-go/controller-runtime:** Primary references for general queue, informer, and reconciliation semantics.
- **NVKE:** Case studies for cluster management, node pools, controller reconciliation, delayed retry behavior, and management-plane architecture. The [public NVKE source](https://github.com/dsx-ai-factory/nvke) includes [a nodepool reconciler](https://github.com/dsx-ai-factory/nvke/blob/main/controller/internal/controllers/nodepool/controller.go) that returns `RequeueAfter` when a control-plane mutation is blocked.
- **NVKR:** Potential later reference for reproducible builds and release artifacts; not a substitute for a Kubernetes controller or API-server implementation.
- **Claims:** Cite a specific upstream file, symbol, documentation page, and (for durable references) commit SHA. Verify what the source actually does before asserting a behavior.
- **Copyright and confidentiality:** Prefer independently authored examples. Preserve attribution and license obligations. Do not include proprietary Google or other employer code, incidents, or nonpublic architecture.

## 7. Editorial and engineering quality bar

A chapter can be marked **Complete** only when:

- The introduction states its scope and audience.
- Concepts are accurate and avoid conflating Kubernetes, controller-runtime, and our examples.
- Examples compile and tests pass; concurrency examples are exercised under `go test -race`.
- Key races, shutdown paths, failure cases, and assumptions are explained.
- Internal links and upstream references work.
- All learner-facing questions have individual, hidden-by-default **Show suggested answer** sections.
- Diagrams teach a real concept and are readable in GitHub Markdown (prefer Mermaid or committed source assets).
- A reviewer can reproduce the example without a cloud account or GPU unless prerequisites are clearly marked optional.

Use **Draft**, **Runnable draft**, **Reviewed**, and **Complete** as internal content states rather than treating published Markdown as automatically finished.

## 8. Milestones (scope-based, not calendar promises)

| Milestone | Release goal | Exit criteria |
| --- | --- | --- |
| **M0 — Foundation** | Repository, conventions, first lessons | README, license, Go module, CI, Chapters 1–2 drafts; already substantially present |
| **M1 — Strong first chapter** | Workqueue end to end | Merge and verify delayed scheduler, then per-key exponential backoff; example + tests + answer reveals |
| **M2 — Complete Part I** | Beginner-to-controller journey | Chapters 1–4 and a runnable controller capstone |
| **M3 — Scale and correctness** | Advanced system-design material | Chapters 5–8 with crash/overload scenarios and tests |
| **M4 — Real-world depth** | GPU infrastructure and source studies | Chapters 9–12, verified NVKE/NVKR references, and a final design exercise |
| **M5 — Reader-ready edition** | Cohesive first edition | Peer review, navigation, glossary, diagrams, consistent exercises, and documentation build checks |

## 9. Immediate backlog

**Priority A — Finish the current work:**

- Review and merge [PR #3](https://github.com/xyuae/kubernetes-engineering-handbook/pull/3): delayed scheduler, tests, and NVKE nodepool case study.
- Confirm the delayed example's shutdown policy, duplicate-deadline behavior, and race tests.
- Implement rate-limited retry and `Forget` with exponential backoff, cap, and reset tests.
- Show a minimal worker loop calling `reconcile`, `AddRateLimited`, `Forget`, and `Done`.

**Priority B — Make the tutorial cohesive:**

- Revisit the Chapter 1 reading path, diagrams, and code listings.
- Connect Chapter 1's queue to Chapter 2's cache in a small end-to-end demonstration.
- Write Chapter 3's idempotent reconciler incrementally, before adding a full Kubernetes API dependency.

**Priority C — Prepare for public readers:**

- Add a glossary, labels for experimental vs reviewed material, and source-link checks.
- Invite technical review after Part I becomes runnable end to end.
- Consider a generated documentation website only after the Markdown-first GitHub experience is strong.

## 10. Distribution and feedback

**Primary format:** Open-source GitHub Markdown with code/tests in the same repository.  
**Possible later format:** Static documentation website; optional PDF/ebook after editorial review.  
**Feedback loop:** GitHub Issues for inaccuracies and feature requests; PR review for technical correctness; mark chapter status transparently.

**Early success criteria** should be evidence-based rather than popularity targets: a new reader can run the examples, understand the state transitions, pass the exercises, and explain the trade-offs without access to a Kubernetes cluster.

## 11. Explicit non-goals for the first release

- Cover every Kubernetes subsystem exhaustively.
- Recreate Kubernetes or NVKE production code.
- Promise exact interview questions used by any employer.
- Require a GPU server, cloud account, or bare-metal lab to complete the fundamentals.
- Add a large website framework before the content and tests are solid.

---

*Maintainer decision point:* Keep the book broadly useful to engineers first, with interview questions as a recurring learning tool rather than its sole purpose.
