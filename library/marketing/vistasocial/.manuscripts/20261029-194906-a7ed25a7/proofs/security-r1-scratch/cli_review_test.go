package cli
import (
 "bytes"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "sync/atomic"
 "testing"
 "vistasocial-pp-cli/internal/cliutil/testenv"
 "vistasocial-pp-cli/internal/config"
 "vistasocial-pp-cli/internal/vista"
)
func TestReviewGeneratedWriteDefault(t *testing.T){
 for _,h:=range []string{"normal","dogfood"}{t.Run(h,func(t *testing.T){
  testenv.Isolate(t);t.Setenv("PRINTING_PRESS_VERIFY","");t.Setenv("PRINTING_PRESS_DOGFOOD","");if h=="dogfood"{t.Setenv("PRINTING_PRESS_DOGFOOD","1")}
  var requests atomic.Int32
  srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){requests.Add(1);fmt.Fprint(w,`{"ok":true,"data":{}}`)}));defer srv.Close()
  p:=filepath.Join(t.TempDir(),"config.toml");if err:=os.WriteFile(p,[]byte(fmt.Sprintf("base_url = %q\n",srv.URL)),0600);err!=nil{t.Fatal(err)}
  f:=&rootFlags{};root:=newRootCmd(f);var out bytes.Buffer;root.SetOut(&out);root.SetErr(&out);root.SetArgs([]string{"posts","delete","--publication-id","synthetic-publication","--config",p,"--json","--no-learn"})
  if err:=root.Execute();err!=nil{t.Fatal(err)}
  if requests.Load()>0{t.Fatalf("BUG: generated posts delete issued %d HTTP mutation(s) with no confirmation in %s mode",requests.Load(),h)}
 })}
}
func TestReviewOAuthMCPStoreScope(t *testing.T){
 testenv.Isolate(t);t.Setenv("VISTA_SOCIAL_API_KEY","")
 cfg,err:=config.Load("");if err!=nil{t.Fatal(err)}
 if err:=vista.SaveCredentials(cfg.Path,&vista.Credentials{AccessToken:"SYNTHETIC",ClientID:"synthetic-client",TokenEndpoint:vista.TokenURL,SessionID:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"});err!=nil{t.Fatal(err)}
 want,err:=vistaDefaultDBPath("");if err!=nil{t.Fatal(err)}
 got,err:=MCPStorePath();if err!=nil{t.Fatal(err)}
 if got!=want{t.Fatalf("BUG: MCP SQL opens %s, OAuth sync writes %s",filepath.Base(got),filepath.Base(want))}
}
