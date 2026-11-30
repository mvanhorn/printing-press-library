package cli
import("testing";"context";"fmt";"net/http";"net/http/httptest";"path/filepath";"os";"time";"sync/atomic";"vistasocial-pp-cli/internal/config";"vistasocial-pp-cli/internal/client";"vistasocial-pp-cli/internal/vista")
func TestReviewHeaderOverrideCannotMislabelSnapshot(t *testing.T){
 t.Setenv("VISTA_SOCIAL_API_KEY","");t.Setenv("PRINTING_PRESS_VERIFY","");t.Setenv("PRINTING_PRESS_DOGFOOD","")
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);if r.Header.Get("x-api-key")!="synthetic-account-b"{t.Error("wrong mock auth header")};w.Header().Set("Content-Type","application/json");fmt.Fprint(w,`{"ok":true,"data":[{"id":42,"name":"synthetic-other-account"}]}`)}));defer srv.Close()
 p:=filepath.Join(t.TempDir(),"config.toml")
 text:=fmt.Sprintf("base_url=%q\nauth_header=%q\n[headers]\nX-API-Key=%q\n",srv.URL,"synthetic-account-a","synthetic-account-b")
 if err:=os.WriteFile(p,[]byte(text),0600);err!=nil{t.Fatal(err)}
 cfg,err:=config.Load(p);if err!=nil{t.Fatal(err)}
 c:=client.New(cfg,time.Second,1000);if err=ApplyClientHooks(c);err!=nil{return}
 scope,err:=vista.ScopeKey(p);if err!=nil{t.Fatal(err)}
 op,_:=vista.Lookup("profilesSearch");db:=filepath.Join(t.TempDir(),"wrong-account.db")
 result,err:=captureVistaSnapshot(context.Background(),c,op,map[string]any{},1,db,scope)
 if err==nil{t.Fatalf("BUG: account-B response persisted as account-A scope, calls=%d stored=%d snapshot=%d",calls.Load(),result.Stored,result.ID)}
}
