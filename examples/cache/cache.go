// Package cache contains an educational, in-memory resource store.
// It is not a Kubernetes informer or an implementation of client-go.
package cache

import "sync"

// Object models a small subset of fields in a Kubernetes API object.
type Object struct {
    Key string
    ResourceVersion string
    Labels map[string]string
}

type EventType int
const (
    Added EventType = iota
    Modified
    Deleted
)

type Event struct {
    Type EventType
    Object Object
}

type Store struct {
    mu sync.RWMutex
    items map[string]Object
}

func NewStore() *Store { return &Store{items: make(map[string]Object)} }

func clone(o Object) Object {
    c := o
    if o.Labels != nil {
        c.Labels = make(map[string]string, len(o.Labels))
        for k,v := range o.Labels { c.Labels[k] = v }
    }
    return c
}

// Replace atomically installs a complete snapshot, like the result of a LIST.
func (s *Store) Replace(objects []Object) {
    next := make(map[string]Object, len(objects))
    for _, obj := range objects { next[obj.Key] = clone(obj) }
    s.mu.Lock()
    s.items = next
    s.mu.Unlock()
}

// Apply processes a change from an ordered event stream.
// It assumes the caller has already established a valid LIST/WATCH sequence.
func (s *Store) Apply(event Event) {
    s.mu.Lock()
    defer s.mu.Unlock()
    switch event.Type {
    case Added, Modified:
        s.items[event.Object.Key] = clone(event.Object)
    case Deleted:
        delete(s.items, event.Object.Key)
    }
}

// Get returns a deep copy. Callers cannot mutate the store through the result.
func (s *Store) Get(key string) (Object, bool) {
    s.mu.RLock()
    defer s.mu.RUnlock()
    o, ok := s.items[key]
    if !ok { return Object{}, false }
    return clone(o), true
}

func (s *Store) Len() int {
    s.mu.RLock()
    defer s.mu.RUnlock()
    return len(s.items)
}
