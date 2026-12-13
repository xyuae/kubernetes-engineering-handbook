package workqueue

import (
    "container/heap"
    "time"
)

// delayedItem represents one pending key. The index is maintained by the heap
// so an earlier deadline can be applied with heap.Fix in O(log N).
type delayedItem struct {
    key string
    deadline time.Time
    index int
}

type delayedHeap []*delayedItem

func (h delayedHeap) Len() int { return len(h) }
func (h delayedHeap) Less(i, j int) bool { return h[i].deadline.Before(h[j].deadline) }
func (h delayedHeap) Swap(i, j int) {
    h[i], h[j] = h[j], h[i]
    h[i].index, h[j].index = i, j
}
func (h *delayedHeap) Push(x any) {
    item := x.(*delayedItem)
    item.index = len(*h)
    *h = append(*h, item)
}
func (h *delayedHeap) Pop() any {
    old := *h
    n := len(old)
    item := old[n-1]
    old[n-1] = nil
    item.index = -1
    *h = old[:n-1]
    return item
}

// AddAfter schedules a key no earlier than the given delay.
// Duplicate delayed entries retain the earliest requested deadline.
// Nonpositive delays enqueue immediately through Add.
func (q *WorkQueue) AddAfter(key string, delay time.Duration) {
    if delay <= 0 {
        q.Add(key)
        return
    }
    deadline := time.Now().Add(delay)

    q.mu.Lock()
    defer q.mu.Unlock()
    if q.shuttingDown {
        return
    }

    if existing := q.delayedByKey[key]; existing != nil {
        if !deadline.Before(existing.deadline) {
            return
        }
        existing.deadline = deadline
        heap.Fix(&q.delayed, existing.index)
    } else {
        item := &delayedItem{key: key, deadline: deadline}
        heap.Push(&q.delayed, item)
        q.delayedByKey[key] = item
    }

    // Notification is coalesced; the min-heap remains the source of truth.
    select {
    case q.schedulerWake <- struct{}{}:
    default:
    }
}

// runDelayedScheduler is the only scheduler goroutine. All heap/map accesses
// share q.mu, including shutdown. Never hold q.mu while waiting on a timer.
func (q *WorkQueue) runDelayedScheduler() {
    defer close(q.schedulerDone)

    for {
        q.mu.Lock()
        if q.shuttingDown {
            q.mu.Unlock()
            return
        }
        if len(q.delayed) == 0 {
            q.mu.Unlock()
            select {
            case <-q.schedulerWake:
            case <-q.schedulerStop:
                return
            }
            continue
        }

        remaining := time.Until(q.delayed[0].deadline)
        if remaining <= 0 {
            item := heap.Pop(&q.delayed).(*delayedItem)
            delete(q.delayedByKey, item.key)
            q.mu.Unlock()
            // Add enforces shutdown admission and normal deduplication.
            q.Add(item.key)
            continue
        }
        q.mu.Unlock()

        timer := time.NewTimer(remaining)
        select {
        case <-timer.C:
        case <-q.schedulerWake:
        case <-q.schedulerStop:
            timer.Stop()
            return
        }
        timer.Stop()
        // Timers and notifications can race: inspect the heap again.
    }
}
