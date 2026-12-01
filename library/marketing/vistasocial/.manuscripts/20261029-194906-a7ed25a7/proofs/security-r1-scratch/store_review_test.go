package store
import("path/filepath";"testing")
func TestReviewReadOnlyDSNPath(t *testing.T){
 p:=filepath.Join(t.TempDir(),"synthetic.db")
 writer,err:=Open(p);if err!=nil{t.Fatal(err)};if _,err=writer.DB().Exec("CREATE TABLE review_rows(id INTEGER)");err!=nil{t.Fatal(err)};writer.Close()
 ro,err:=OpenReadOnly(p+"?mode=rw&ignored=");if err!=nil{t.Fatal(err)};defer ro.Close()
 if _,err=ro.DB().Exec("WITH x AS (SELECT 1) INSERT INTO review_rows SELECT * FROM x");err==nil{t.Fatal("BUG: path URI query injected mode=rw and read-only connection allowed a write")}
}
