package stage01_local_store
import "testing"
func TestSnapshotAndEvents(t *testing.T){s:=New();s.Replace([]Object{{Key:"A"},{Key:"B"}});s.Upsert(Object{Key:"A",ResourceVersion:"2"});s.Delete("B");got,ok:=s.Get("A");if !ok||got.ResourceVersion!="2"{t.Fatal(got)};if _,ok:=s.Get("B");ok{t.Fatal("B should be deleted")}}
