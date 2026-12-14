# Informer Cache — Progressive Go Examples

These examples show the map/cache mechanics that precede a full informer. They do **not** implement Kubernetes LIST/WATCH recovery, DeltaFIFO, or API-server consistency guarantees.

| Stage | Source | New guarantee | Scope limitation |
| --- | --- | --- | --- |
| 1 | [Local store](stage01_local_store/store.go) | Replace snapshot, upsert, delete, read | Single goroutine; nested maps can alias |
| 2 | [Safe store](stage02_safe_store/store.go) | RWMutex and defensive copy-in/copy-out | Still not an informer or real watch client |
| Reference | [Consolidated cache](cache.go) | Original API with `Replace`, `Apply`, and `Get` | A standalone teaching model |

Each stage is independently runnable with tests:

```bash
go test ./examples/cache/stage01_local_store
go test ./examples/cache/stage02_safe_store
go test -race ./examples/cache/...
```

Stage 1's limitations are deliberate teaching assumptions; do not mutate returned nested maps concurrently. Read [Chapter 2](../../chapters/02-informers-and-caching/README.md) in order.
