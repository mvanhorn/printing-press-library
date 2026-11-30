package vista
import (
 "context"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)
func TestReviewLogoutDuringRefresh(t *testing.T) {
 p:=filepath.Join(t.TempDir(),"config.toml")
 if err:=SaveCredentials(p,&Credentials{AccessToken:"SYNTHETIC-OLD",RefreshToken:"SYNTHETIC-REFRESH",ClientID:"synthetic-client",TokenEndpoint:TokenURL,Expiry:time.Now().Add(-time.Hour)});err!=nil{t.Fatal(err)}
 entered:=make(chan struct{}); release:=make(chan struct{})
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){close(entered);<-release;fmt.Fprint(w,`{"access_token":"SYNTHETIC-NEXT","refresh_token":"SYNTHETIC-NEXT-REFRESH","expires_in":3600}`)}));defer srv.Close()
 client:=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){cp:=r.Clone(r.Context());cp.URL,_=url.Parse(srv.URL);return http.DefaultTransport.RoundTrip(cp)})}
 done:=make(chan error,1);go func(){_,err:=refreshCredentials(context.Background(),p,client);done<-err}()
 <-entered
 if err:=ClearCredentials(p);err!=nil{t.Fatal(err)}
 close(release)
 if err:=<-done;err!=nil{t.Fatal(err)}
 if _,err:=LoadCredentials(p);err==nil{t.Fatal("BUG: in-flight refresh restored credentials after logout completed")}
}
func TestReviewCrossProcessRefreshHelper(t *testing.T){
 if os.Getenv("VISTA_REVIEW_CHILD")!="1"{return}
 client:=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){cp:=r.Clone(r.Context());cp.URL,_=url.Parse(os.Getenv("VISTA_REVIEW_TOKEN_SERVER"));return http.DefaultTransport.RoundTrip(cp)})}
 if _,err:=refreshCredentials(context.Background(),os.Getenv("VISTA_REVIEW_CONFIG"),client);err!=nil{t.Fatal("synthetic refresh failed:",err)}
}
func TestReviewCrossProcessRefresh(t *testing.T){
 p:=filepath.Join(t.TempDir(),"config.toml")
 if err:=SaveCredentials(p,&Credentials{AccessToken:"SYNTHETIC-OLD",RefreshToken:"SYNTHETIC-REFRESH",ClientID:"synthetic-client",TokenEndpoint:TokenURL,Expiry:time.Now().Add(-time.Hour)});err!=nil{t.Fatal(err)}
 var requests atomic.Int32
 both:=make(chan struct{})
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){n:=requests.Add(1);if n==2{close(both)};<-both;if n==1{fmt.Fprint(w,`{"access_token":"SYNTHETIC-NEXT","refresh_token":"SYNTHETIC-ROTATED","expires_in":3600}`)}else{w.WriteHeader(400)}}));defer srv.Close()
 commands:=make([]*exec.Cmd,2)
 for i:=range commands{commands[i]=exec.Command(os.Args[0],"-test.run=^TestReviewCrossProcessRefreshHelper$","-test.timeout=10s");commands[i].Env=append(os.Environ(),"VISTA_REVIEW_CHILD=1","VISTA_REVIEW_CONFIG="+p,"VISTA_REVIEW_TOKEN_SERVER="+srv.URL);if err:=commands[i].Start();err!=nil{t.Fatal(err)}}
 failures:=0
 for _,c:=range commands{if err:=c.Wait();err!=nil{failures++}}
 if requests.Load()!=1 || failures>0{t.Fatalf("BUG: %d refresh requests for one expired rotating token; %d child request(s) failed",requests.Load(),failures)}
 _=strings.TrimSpace("")
}
