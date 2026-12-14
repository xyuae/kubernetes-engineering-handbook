package stage02_safe_store
import("sync";"testing")
func TestCopyInCopyOut(t *testing.T){s:=New();obj:=Object{Key:"A",Labels:map[string]string{"team":"one"}};s.Upsert(obj);obj.Labels["team"]="changed";got,_:=s.Get("A");if got.Labels["team"]!="one"{t.Fatal("input alias")};got.Labels["team"]="changed";got,_=s.Get("A");if got.Labels["team"]!="one"{t.Fatal("output alias")}}
func TestConcurrentAccess(t *testing.T){s:=New();var wg sync.WaitGroup;for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();for j:=0;j<200;j++{s.Upsert(Object{Key:"A",Labels:map[string]string{"team":"one"}});v,ok:=s.Get("A");if ok{v.Labels["team"]="local"}}}()};wg.Wait()}
