# Kubernetes Engineering Handbook

**Learn Kubernetes by building it.**

An open-source guide to Kubernetes internals, Go concurrency, controller engineering, distributed systems, and infrastructure interviews.

## Why this handbook?

Knowing how to operate Kubernetes is different from understanding how its control plane works. We start with an engineering problem, build a simple solution in Go, expose its failure modes, and iteratively improve it.

The examples are educational implementations—not production replacements for [client-go](https://github.com/kubernetes/client-go).

## Book roadmap

See [BOOK_PLAN.md](BOOK_PLAN.md) for the intended audience, multi-part chapter outline, coding projects, source-study principles, chapter quality checklist, and publication milestones. The plan is provisional; existing published drafts remain the source of truth for what is available today.

## Chapters

| Chapter | Topic | Status |
| --- | --- | --- |
| [01](chapters/01-kubernetes-workqueue/README.md) | Build a Kubernetes workqueue from scratch | In progress |
| [02](chapters/02-informers-and-caching/README.md) | Kubernetes informers and caching | Draft published |
| 03 | Controller and reconciliation patterns | Planned |
| 04 | Kubernetes API machinery | Planned |
| [05](chapters/05-control-plane-system-design/README.md) | Control plane system design | Draft in progress |

## Chapter 1: Workqueue

Start with [controller fundamentals](chapters/01-kubernetes-workqueue/01-controller-fundamentals.md), then follow the [progressive workqueue tutorial](chapters/01-kubernetes-workqueue/02-concurrent-queue.md) from basic FIFO through concurrency, deduplication, processing, and shutdown. Each section links to its independently runnable Go stage; the [consolidated reference](examples/workqueue/workqueue.go) is for comparison afterward.

If Go concurrency tests are unfamiliar, start with [Chapter 1's testing walkthrough](chapters/01-kubernetes-workqueue/05-understanding-go-tests.md), which explains the existing tests line by line. Continue with [rate-limited retries and token buckets](chapters/01-kubernetes-workqueue/06-rate-limited-workqueue.md), then optionally try the [sliding-window exercise](chapters/01-kubernetes-workqueue/07-sliding-window-exercise.md).

Run the examples:

```bash
go test ./...
go test -race ./...
```

## Chapter 2: Informers and Caching

Continue with [Chapter 2](chapters/02-informers-and-caching/README.md): learn how LIST/WATCH, Reflector, DeltaFIFO, Indexer and listers fit together. Build the basic local cache first, then introduce thread safety and defensive copying in separate runnable stages.

## Intended readers

Software engineers moving toward infrastructure, Kubernetes controller authors, engineers preparing for Kubernetes-oriented interviews, and anyone curious about concurrent control-plane software.

## Contributing

Corrections, examples and clarifications are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Licensed under the [Apache License, Version 2.0](LICENSE).
