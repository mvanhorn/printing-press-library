package store
import("os";"path/filepath";"testing")
func TestReviewR2WritableLiteralQuestionMarkPath(t *testing.T){
 p:=filepath.Join(t.TempDir(),"literal?scope.db");s,e:=Open(p);if e!=nil {t.Fatal(e)};if e=s.Close();e!=nil {t.Fatal(e)}
 _,literal:=os.Stat(p);_,truncated:=os.Stat(filepath.Join(filepath.Dir(p),"literal"));t.Logf("Open(literal?scope.db): literal_file_exists=%v truncated_file_exists=%v",literal==nil,truncated==nil)
 ro,e:=OpenReadOnly(p);if e==nil {ro.Close()};t.Logf("read-only same requested path succeeds=%v",e==nil)
}
