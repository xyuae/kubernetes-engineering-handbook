package cache

import (
    "sync"
    "testing"
)

func TestReplaceAndEvents(t *testing.T) {
    s := NewStore()
    s.Replace([]Object{{Key:"ns/a", ResourceVersion:"10"},{Key:"ns/b", ResourceVersion:"10"}})
    s.Apply(Event{Type:Modified, Object:Object{Key:"ns/a",ResourceVersion:"11"}})
    s.Apply(Event{Type:Deleted, Object:Object{Key:"ns/b"}})
    a, ok := s.Get("ns/a")
    if !ok || a.ResourceVersion != "11" || s.Len()!=1 { t.Fatalf("unexpected updated cache: %#v %v",a,ok) }
    s.Replace([]Object{{Key:"ns/c", ResourceVersion:"20"}})
    if _,ok:=s.Get("ns/a");ok { t.Fatal("Replace retained stale key") }
    if _,ok:=s.Get("ns/c");!ok { t.Fatal("Replace lost new key") }
}
func TestCopiesPreventAliasing(t *testing.T) {
    s := NewStore()
    input:=Object{Key:"ns/a",Labels:map[string]string{"team":"one"}}
    s.Replace([]Object{input})
    input.Labels["team"]="changed"
    got,_:=s.Get("ns/a")
    if got.Labels["team"]!="one" { t.Fatal("store aliased input") }
    got.Labels["team"]="mutated"
    again,_:=s.Get("ns/a")
    if again.Labels["team"]!="one" { t.Fatal("store exposed mutable internal map") }
}
func TestConcurrentReadsAndWrites(t *testing.T) {
    s := NewStore()
    var wg sync.WaitGroup
    for i:=0;i<4;i++ {
        wg.Add(1)
        go func() { defer wg.Done(); for j:=0;j<200;j++ {s.Apply(Event{Type:Modified,Object:Object{Key:"ns/a",Labels:map[string]string{"a":"b"}}})} }()
        wg.Add(1)
        go func() { defer wg.Done(); for j:=0;j<200;j++ {if obj,ok:=s.Get("ns/a");ok {obj.Labels["a"]="c"}} }()
    }
    wg.Wait()
}
