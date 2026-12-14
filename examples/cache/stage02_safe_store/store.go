// Package stage02_safe_store adds concurrency safety and copy-in/copy-out ownership.
package stage02_safe_store
import "sync"
type Object struct{Key,ResourceVersion string;Labels map[string]string}
type Store struct{mu sync.RWMutex;items map[string]Object}
func New()*Store{return &Store{items:make(map[string]Object)}}
func clone(o Object)Object{c:=o;if o.Labels!=nil{c.Labels=make(map[string]string,len(o.Labels));for k,v:=range o.Labels{c.Labels[k]=v}};return c}
func(s *Store)Replace(snapshot []Object){next:=make(map[string]Object,len(snapshot));for _,o:=range snapshot{next[o.Key]=clone(o)};s.mu.Lock();s.items=next;s.mu.Unlock()}
func(s *Store)Upsert(o Object){copied:=clone(o);s.mu.Lock();s.items[o.Key]=copied;s.mu.Unlock()}
func(s *Store)Delete(key string){s.mu.Lock();delete(s.items,key);s.mu.Unlock()}
func(s *Store)Get(key string)(Object,bool){s.mu.RLock();defer s.mu.RUnlock();o,ok:=s.items[key];if !ok{return Object{},false};return clone(o),true}
