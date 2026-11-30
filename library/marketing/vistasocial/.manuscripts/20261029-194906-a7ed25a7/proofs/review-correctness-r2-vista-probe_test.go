package vista
import("context";"errors";"path/filepath";"testing";"time")
func TestReviewR2CredentialLockIgnoresCallerDeadline(t *testing.T){
 p:=filepath.Join(t.TempDir(),"config.toml");if e:=SaveCredentials(p,&Credentials{AccessToken:"synthetic",ClientID:"public",SessionID:"00000000000000000000000000000001"});e!=nil {t.Fatal(e)}
 held:=make(chan struct{});release:=make(chan struct{});holderDone:=make(chan error,1)
 go func(){holderDone<-withCredentialLock(p,func(string)error{close(held);<-release;return nil})}();<-held
 ctx,cancel:=context.WithTimeout(context.Background(),time.Millisecond);defer cancel();done:=make(chan error,1);started:=time.Now();go func(){_,e:=refreshCredentials(ctx,p,nil);done<-e}()
 select{case e:=<-done:close(release);<-holderDone;t.Fatalf("lock unexpectedly honored context: %v",e);case <-time.After(80*time.Millisecond):}
 close(release);if e:=<-holderDone;e!=nil {t.Fatal(e)};e:=<-done;if !errors.Is(e,context.DeadlineExceeded){t.Fatal(e)};t.Logf("1ms credential deadline returned only after held lock was released, elapsed=%s",time.Since(started).Round(time.Millisecond))
}
