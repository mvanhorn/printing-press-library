package vista
import("context";"path/filepath";"testing";"time";"vistasocial-pp-cli/internal/cliutil")
func TestReviewRefreshLockHonorsContext(t *testing.T){
 p:=filepath.Join(t.TempDir(),"config.toml")
 if err:=SaveCredentials(p,&Credentials{AccessToken:"SYNTHETIC",ClientID:"synthetic-client",TokenEndpoint:TokenURL});err!=nil{t.Fatal(err)}
 cp,_:=CredentialPath(p)
 held,release:=make(chan struct{}),make(chan struct{});unlocked:=make(chan error,1)
 go func(){unlocked<-cliutil.WithFileLock(cp,func()error{close(held);<-release;return nil})}()
 <-held
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Millisecond);defer cancel()
 done:=make(chan error,1);go func(){_,err:=refreshCredentials(ctx,p,nil);done<-err}()
 <-ctx.Done()
 blocked:=false
 select{case <-done:case <-time.After(20*time.Millisecond):blocked=true}
 close(release)
 if err:=<-unlocked;err!=nil{t.Fatal(err)}
 if blocked{<-done;t.Fatal("BUG: refresh ignored canceled context while waiting for credential lock")}
}
