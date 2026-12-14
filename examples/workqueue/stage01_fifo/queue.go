// Package stage01_fifo is a single-goroutine FIFO. It is not concurrency-safe.
package stage01_fifo

type Queue struct{ items []string }

func New() *Queue               { return &Queue{} }
func (q *Queue) Add(key string) { q.items = append(q.items, key) }

// Get returns false if empty, rather than blocking.
func (q *Queue) Get() (string, bool) {
	if len(q.items) == 0 {
		return "", false
	}
	key := q.items[0]
	q.items[0] = ""
	q.items = q.items[1:]
	return key, true
}
