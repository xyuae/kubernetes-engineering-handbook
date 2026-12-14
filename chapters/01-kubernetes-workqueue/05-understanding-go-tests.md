# Testing a Workqueue in Go: From a Simple Assertion to Concurrency Tests

This tutorial explains *how to read, write, and debug* the tests in [`workqueue_test.go`](../../examples/workqueue/workqueue_test.go). It is designed to be read **after the basic `Add`/`Get` API has been introduced**, but before the longer concurrent tests.

The goal is not to memorize test code. It is to turn **a behavior requirement into a predictable sequence of operations and assertions**.

## 1. What is a test?

A Go test is a function named `TestXxx(t *testing.T)` in a file ending in `_test.go`.

A typical workqueue test follows four steps:

| Step | Meaning | Example |
| --- | --- | --- |
| **Arrange** | Create a new queue and decide the initial state | `q := NewWorkQueue()` |
| **Act** | Perform the operations whose behavior we want to check | `q.Add("A")` |
| **Assert** | Compare the result with the expected behavior | `key == "A"` |
| **Cleanup** | Release queue resources and end workers | `q.ShutDown()` |

The tests in this repository use Go's standard [`testing`](https://pkg.go.dev/testing) package, so no test framework is required.

## 2. Our simplest test: enqueue one key

Start with only one guarantee: **after adding A, the next Get returns A**.

```go
func TestSingleKey(t *testing.T) {
    q := NewWorkQueue()             // Arrange
    defer func() {
        q.ShutDown()
        q.WaitForScheduler()
    }()

    q.Add("A")                      // Act
    key, shutdown := q.Get()

    if shutdown || key != "A" {     // Assert
        t.Fatalf("Get() = (%q, %v); want (A, false)", key, shutdown)
    }

    q.Done(key)                     // A successful Get must have one Done.
}
```

Two return values matter: `Get()` returns a **key** and a **shutdown flag**. `shutdown == false` means a real key was received; `true` means the queue has no more pending keys and is shutting down.

`t.Fatalf` reports an error and stops the current test goroutine. Its formatted message includes the **actual value and the expected value**, which makes failures diagnosable.

The current reference implementation also starts a delayed scheduler in `NewWorkQueue()`, so cleanup calls both `ShutDown()` and `WaitForScheduler()`. At an earlier FIFO-only stage, there is no scheduler and no such cleanup API.

### Check your understanding

**Question:** Why does this test call `Done(key)` after checking the result?

<details>
<summary>Show suggested answer</summary>

`Get()` marks the key as being processed. Calling `Done(key)` releases that processing ownership, allowing a later event for the same key to be queued and reconciled. The workqueue contract expects exactly one `Done` per successful `Get`. Without it, a later test involving requeueing could appear stuck.

</details>

## 3. Read `TestDeduplication` line by line

The real test in [`workqueue_test.go`](../../examples/workqueue/workqueue_test.go) is compact. Here is the same scenario written with extra comments:

```go
func TestDeduplicationExplained(t *testing.T) {
    q := NewWorkQueue()
    defer func() {
        q.ShutDown()
        q.WaitForScheduler()
    }()

    q.Add("A")
    q.Add("A") // The second pending A should NOT create another entry.

    key, shutdown := q.Get()
    if shutdown || key != "A" {
        t.Fatalf("first Get() = (%q, %v); want (A, false)", key, shutdown)
    }
    q.Done(key)

    // Shutdown makes a second Get return instead of blocking forever.
    q.ShutDown()

    _, shutdown = q.Get()
    if !shutdown {
        t.Fatal("duplicate A was still pending after the first Get")
    }
}
```

**Key testing trick:** `Get()` is *blocking*. If the test simply called `Get()` a second time while the queue was empty and running, it could hang. By calling `ShutDown()`, the test can check that no duplicate key remains: an empty queue returns `shutdown == true`.

This only checks the observable contract. It deliberately does not assert private implementation details such as `len(q.queue)`.

### Trace before reading the answer

**Question:** After two `Add("A")` calls, what does the test expect from the *first* and *second* `Get()` calls?

<details>
<summary>Show suggested answer</summary>

The first `Get()` returns `("A", false)`. After `Done("A")` and `ShutDown()`, the second returns `("", true)`, showing that there is no duplicate A still pending.

</details>

## 4. Test a state transition, not just one method

The most important workqueue behavior is an update **during** processing. We can express it as a timeline:

```mermaid
sequenceDiagram
    participant T as Test
    participant Q as Workqueue
    T->>Q: Add(A)
    T->>Q: Get A
    Note over Q: A is processing and no longer dirty
    T->>Q: Add(A)
    Note over Q: A is marked dirty but remains in processing
    T->>Q: Done(A)
    Note over Q: A is requeued once for another reconciliation
    T->>Q: Get() → A
```

Read [`TestRequeueUpdateDuringProcessing`](../../examples/workqueue/workqueue_test.go) with this table in mind:

| Operation | Pending queue | Dirty set | Processing set |
| --- | --- | --- | --- |
| `Add(A)` | [A] | {A} | {} |
| `Get() → A` | [] | {} | {A} |
| `Add(A)` twice | [] | {A} | {A} |
| `Done(A)` | [A] | {A} | {} |
| `Get() → A` again | [] | {} | {A} |

The test verifies the behavior across **multiple methods**. This is often a stronger correctness test than testing `Add`, `Get`, and `Done` independently.

**Question:** Why is `dirty[A]` still true immediately after `Done(A)` requeues it?

<details>
<summary>Show suggested answer</summary>

A is now pending in the queue, so its outstanding work must remain represented by the dirty set. If `Done` cleared the flag prematurely, another `Add(A)` could enqueue a duplicate before a worker retrieves A. Only `Get()` clears the pending dirty flag as it takes ownership.

</details>

## 5. The first concurrency test: why use a goroutine and channel?

A test calling a blocking `Get()` synchronously cannot continue executing the code that might wake that `Get()`. We need a second goroutine:

```go
result := make(chan string, 1)

go func() {
    key, shutdown := q.Get()
    if !shutdown {
        result <- key
        q.Done(key)
    }
}()
```

The channel communicates the outcome from the worker goroutine to the test. Buffering it with capacity one means the sender can finish sending even if the test has not yet received the value.

The main test can check the result with a bounded wait:

```go
select {
case key := <-result:
    if key != "B" {
        t.Fatalf("got %q; want B", key)
    }
case <-time.After(time.Second):
    t.Fatal("worker did not return an item before the timeout")
}
```

A timeout prevents an indefinitely stuck test; it **does not prove precise scheduling order**. Under a heavily loaded CI machine, very short deadlines can cause flaky tests. Prefer explicit synchronization (channels or `sync.WaitGroup`) to sleeps when controlling the order of events.

### Understanding `TestExclusiveProcessing`

The actual test [`TestExclusiveProcessing`](../../examples/workqueue/workqueue_test.go) sets up this sequence:

1. Worker 1 takes A and keeps processing it.
2. The test calls `Add(A)`, recording a new update; A must **not** enter the queue while Worker 1 owns it.
3. The test calls `Add(B)`.
4. Worker 2 calls `Get()`. It must receive **B**, not A.
5. Only when Worker 1 calls `Done(A)` is A eligible again.

The important assertion is **not** that Worker 2 wakes at an exact millisecond. It is that no second worker can receive A while A is in the processing set.

**Question:** If `Add(A)` occurs while Worker 1 owns A and Worker 2 is waiting, why does the test add B?

<details>
<summary>Show suggested answer</summary>

B provides a key Worker 2 *is allowed* to process. If the implementation mistakenly enqueues A while it is already processing, the worker could take A instead of B and the test would fail. Receiving B verifies that A remained exclusive. The test later calls `Done(A)` to permit the second reconciliation.

</details>

## 6. What does `sync.WaitGroup` test?

In [`TestConcurrentProducers`](../../examples/workqueue/workqueue_test.go), multiple goroutines repeatedly add the same key:

```go
var wg sync.WaitGroup

for i := 0; i < 20; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()

        for j := 0; j < 50; j++ {
            q.Add("same-key")
        }
    }()
}

wg.Wait()
```

The `WaitGroup` means *all 20 producers have finished* before the test checks the queue. Without `wg.Wait()`, the assertion might execute before some producers called `Add`.

A `WaitGroup` does not itself protect `q` from data races. The queue implementation needs its own synchronization. Run the race detector to help catch accidental unsynchronized accesses.

**Question:** Why can 1,000 calls to `Add("same-key")` produce only one pending queue entry?

<details>
<summary>Show suggested answer</summary>

Because every call is for the same resource key and there are no intervening `Get()` operations. The first `Add` marks the key dirty and enqueues it; later `Add` calls see the dirty flag and return. The mutex makes the membership check and insertion atomic with respect to concurrent producers.

</details>

## 7. How to design your own workqueue test

Use this recipe:

1. **State the invariant** in one sentence, such as "A key cannot be processed by two workers simultaneously."
2. **Arrange a short operation sequence** that would break that invariant if the code were incorrect.
3. **Choose observable assertions**: returned keys, shutdown flags, or externally visible reconciliation counts.
4. **Control concurrency explicitly** with channels or `WaitGroup` where possible.
5. **Add cleanup and timeouts** to avoid stranded worker goroutines.
6. **Run repeated tests and the race detector**; fix flaky timing assumptions instead of simply increasing sleeps.

A useful progression is: first test a successful single key, then pending duplicates, then requeue during processing, then multiple workers, then shutdown and delayed retries.

### A test design exercise

**Question:** Design a test proving that `ShutDown()` rejects new keys but drains keys already pending. What operations and assertions should you use?

<details>
<summary>Show suggested answer</summary>

Add A, call `ShutDown()`, then try to add B. The first `Get()` should return `("A", false)`. Call `Done("A")`. The next `Get()` should return `("", true)`, proving that B was rejected. Since shutdown has already begun, an empty `Get()` returns promptly and the test will not block.

</details>

## 8. Troubleshooting common mistakes

| Symptom | Likely cause | Improvement |
| --- | --- | --- |
| `go test` hangs | Test called a blocking `Get` with no work or shutdown | Arrange an item first, or start `Get` in a goroutine and use a timeout |
| Test passes alone but fails in the full suite | Order or timing assumption | Add synchronization and avoid depending on exact goroutine scheduling |
| Race detector fails | Unsynchronized shared state | Guard state consistently; avoid reading private queue fields without the lock |
| A test leaves goroutines running | Missing cleanup or worker join | Use shutdown and explicit completion signals; join the scheduler if started |
| Test failure is hard to diagnose | Error does not show observed state | Include `got` and `want` in `t.Fatalf` messages |
| Timeout test is flaky | Sleep duration is being used as proof of ordering | Prefer a channel handshake or explicit state transition where possible |

A caveat: a timeout can *limit a wait*, but it is not a substitute for proving that a worker started waiting. When testing concurrent systems, prefer a handshake that confirms the desired precondition before asserting the outcome.

Also, avoid calling `t.Fatal` from background goroutines: send results to the parent test goroutine and make assertions there.

## 9. Run the tests one at a time

From the repository root:

```bash
# Follow the simple examples in this lesson:
go test ./examples/workqueue -run '^TestSingleKey$' -v

# Run the original deduplication test:
go test ./examples/workqueue -run '^TestDeduplication$' -v

# Run an existing concurrency test:
go test ./examples/workqueue -run '^TestExclusiveProcessing$' -v

# Repeat to expose unreliable scheduling assumptions:
go test ./examples/workqueue -count=20

# Detect unsynchronized memory access:
go test -race ./examples/workqueue
```

The first command refers to the companion [annotated test file](../../examples/workqueue/testing_walkthrough_test.go); the other commands exercise the original tests and their newer extensions.

**Next:** After understanding ordinary queue tests, study [`delayed_test.go`](../../examples/workqueue/delayed_test.go), where tests must handle timer deadlines, earlier-deadline updates, and scheduler shutdown.
