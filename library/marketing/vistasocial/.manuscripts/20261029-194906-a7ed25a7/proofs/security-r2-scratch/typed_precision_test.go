package cli
import("testing";"strings";"os";"io")
func TestReviewTypedPrecision(t *testing.T){
 t.Setenv("VISTA_SOCIAL_API_KEY","")
 r,w,err:=os.Pipe();if err!=nil{t.Fatal(err)};defer r.Close()
 original:=os.Stderr;os.Stderr=w;defer func(){os.Stderr=original;w.Close()}()
 _,_,err=runRootArgs(t,"posts","save","--profile-id","[9007199254740993]","--message","synthetic","--dry-run","--json","--no-learn")
 w.Close();os.Stderr=original
 if err!=nil{t.Fatal(err)}
 raw,err:=io.ReadAll(r);if err!=nil{t.Fatal(err)}
 if !strings.Contains(string(raw),"9007199254740993"){t.Fatalf("BUG: typed numeric profile ID was rounded in request preview: %s",raw)}
}
