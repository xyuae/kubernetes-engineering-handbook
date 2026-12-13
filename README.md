# Kubernetes Engineering Handbook

**Learn Kubernetes by building it.**

An open-source guide to Kubernetes internals, Go concurrency, controller engineering, distributed systems, and infrastructure interviews.

## Why this handbook?

Knowing how to operate Kubernetes is different from understanding how its control plane works. We start with an engineering problem, build a simple solution in Go, expose its failure modes, and iteratively improve it.

The examples are educational implementations—not production replacements for [client-go](https://github.com/kubernetes/client-go).

## Chapters

| Chapter | Topic | Status |
| --- | --- | --- |
| [01](chapters/01-kubernetes-workqueue/README.md) | Build a Kubernetes workqueue from scratch | In progress |
| 02 | Informers and caching | Planned |
| 03 | Controller and reconciliation patterns | Planned |
| 04 | Kubernetes API machinery | Planned |
| 05 | Control plane system design | Planned |

## Chapter 1: Workqueue

Start with [controller fundamentals](chapters/01-kubernetes-workqueue/01-controller-fundamentals.md), then explore the [concurrent queue](chapters/01-kubernetes-workqueue/02-concurrent-queue.md). The [Go example](examples/workqueue/workqueue.go) includes tests covering deduplication, updates during processing, concurrent consumers, and shutdown.

Run the examples:

```bash
go test ./...
go test -race ./...
```

## Intended readers

Software engineers moving toward infrastructure, Kubernetes controller authors, engineers preparing for Kubernetes-oriented interviews, and anyone curious about concurrent control-plane software.

## Contributing

Corrections, examples and clarifications are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Licensed under the [Apache License, Version 2.0](LICENSE).
