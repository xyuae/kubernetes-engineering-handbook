// Package stage01_local_store is a single-goroutine map cache.
// Returned nested maps may alias the store; Stage 2 addresses this.
package stage01_local_store
type Object struct{Key,ResourceVersion string;Labels map[string]string}
type Store struct{items map[string]Object}
func New()*Store{return &Store{items:make(map[string]Object)}}
func(s *Store)Replace(snapshot []Object){next:=make(map[string]Object,len(snapshot));for _,o:=range snapshot{next[o.Key]=o};s.items=next}
func(s *Store)Upsert(o Object){s.items[o.Key]=o}
func(s *Store)Delete(key string){delete(s.items,key)}
func(s *Store)Get(key string)(Object,bool){o,ok:=s.items[key];return o,ok}
