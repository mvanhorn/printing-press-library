package vista

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
)

func freeRedirect(t *testing.T) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	p := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return fmt.Sprintf("http://127.0.0.1:%d/callback", p)
}

func TestAuthorizeURIHasRandomStateAndS256(t *testing.T) {
	state, e := randomToken()
	if e != nil {
		t.Fatal(e)
	}
	other, _ := randomToken()
	if state == other || len(state) < 43 {
		t.Fatal("state is not random256bit")
	}
	v, _ := randomToken()
	s, e := authorizeURI("https://vistasocial.com/api/oauth/authorize", "public-client", DefaultRedirectURI, "read write", state, v)
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(s)
	q := u.Query()
	h := sha256.Sum256([]byte(v))
	want := map[string]string{"state": state, "response_type": "code", "redirect_uri": DefaultRedirectURI, "client_id": "public-client", "scope": "read write", "code_challenge_method": "S256", "code_challenge": base64.RawURLEncoding.EncodeToString(h[:])}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s=%q,want%q", k, q.Get(k), v)
		}
	}
}

func TestLoginRejectsStateBeforeTokenExchangeAndStoresPrivateMetadata(t *testing.T) {
	var exchanges atomic.Int32
	observedVerifier := make(chan string, 1)
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		_ = r.ParseForm()
		observedVerifier <- r.Form.Get("code_verifier")
		if r.Form.Get("code") != "one-time-test-code" || r.Form.Get("client_id") != "public-client" {
			t.Error("bad exchange form")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"TEST-ACCESS","refresh_token":"TEST-REFRESH","token_type":"Bearer","expires_in":3600,"scope":"read"}`)
	}))
	defer tokenServer.Close()
	configPath := filepath.Join(t.TempDir(), "config.toml")
	var notice LoginNotice
	callbackErrors := make(chan error, 1)
	c, e := Login(context.Background(), LoginOptions{ConfigPath: configPath, ClientID: "public-client", RedirectURI: freeRedirect(t), AuthorizeEndpoint: "https://provider.example/authorize", TokenEndpoint: tokenServer.URL, CallbackTimeout: time.Second, Notify: func(n LoginNotice) error {
		notice = n
		go func() {
			u, _ := url.Parse(n.AuthorizeURL)
			q := u.Query()
			redirect := q.Get("redirect_uri")
			resp, err := http.Get(redirect + "?state=wrong&code=bad")
			if err != nil {
				callbackErrors <- err
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 400 || exchanges.Load() != 0 {
				callbackErrors <- fmt.Errorf("invalid state accepted or exchanged")
				return
			}
			resp, err = http.Get(redirect + "?state=" + url.QueryEscape(q.Get("state")) + "&code=one-time-test-code")
			if err != nil {
				callbackErrors <- err
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 200 {
				callbackErrors <- fmt.Errorf("valid callback HTTP%d", resp.StatusCode)
				return
			}
			callbackErrors <- nil
		}()
		return nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	if e := <-callbackErrors; e != nil {
		t.Fatal(e)
	}
	if exchanges.Load() != 1 {
		t.Fatal("token exchange count!=1")
	}
	if c.RefreshToken != "TEST-REFRESH" || c.Scope != "read" || time.Until(c.Expiry) < 59*time.Minute {
		t.Fatalf("missing token metadata: tokenpresence=%v,scope=%s", c.RefreshToken != "", c.Scope)
	}
	u, _ := url.Parse(notice.AuthorizeURL)
	h := sha256.Sum256([]byte(<-observedVerifier))
	if u.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(h[:]) {
		t.Fatal("PKCE verifier did not match challenge")
	}
	p, _ := CredentialPath(configPath)
	fi, e := os.Stat(p)
	if e != nil {
		t.Fatal(e)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("permissions=%v", fi.Mode())
	}
	b, _ := os.ReadFile(p)
	var stored Credentials
	if e := json.Unmarshal(b, &stored); e != nil {
		t.Fatal(e)
	}
	if stored.ClientID != "public-client" || stored.RedirectURI == "" || stored.RefreshToken == "" {
		t.Fatal("stored metadata missing")
	}
}

func TestOAuthTokenRedirectNeverReplaysCredentials(t *testing.T) {
	var leaked atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1); fmt.Fprint(w, `{}`) }))
	defer dest.Close()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Location", dest.URL); w.WriteHeader(307) }))
	defer src.Close()
	_, err := exchange(context.Background(), nil, src.URL, url.Values{"refresh_token": {"TEST-REFRESH"}})
	if err == nil {
		t.Fatal("redirect unexpectedly succeeded")
	}
	if leaked.Load() != 0 {
		t.Fatal("token body replayed across redirect")
	}
}

func TestLoginTokenExchangeHasIndependentTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(90 * time.Millisecond)
		fmt.Fprint(w, `{"access_token":"TEST","token_type":"Bearer"}`)
	}))
	defer srv.Close()
	done := make(chan error, 1)
	_, err := Login(context.Background(), LoginOptions{ConfigPath: filepath.Join(t.TempDir(), "config.toml"), ClientID: "public", RedirectURI: freeRedirect(t), AuthorizeEndpoint: "https://provider.example/authorize", TokenEndpoint: srv.URL, CallbackTimeout: 180 * time.Millisecond, TokenTimeout: time.Second, Notify: func(n LoginNotice) error {
		go func() {
			time.Sleep(130 * time.Millisecond)
			u, _ := url.Parse(n.AuthorizeURL)
			resp, e := http.Get(u.Query().Get("redirect_uri") + "?state=" + url.QueryEscape(n.StateID) + "&code=test")
			if e == nil {
				_ = resp.Body.Close()
			}
			done <- e
		}()
		return nil
	}})
	if err != nil {
		t.Fatalf("exchange inherited callback timeout: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestCredentialStorageRefusesUnsafeFileAndPreservesOfficialMetadata(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	creds := &Credentials{AccessToken: "TEST", RefreshToken: "REFRESH", ClientID: "public", TokenEndpoint: TokenURL, Expiry: time.Now().Add(time.Hour), Scope: "read"}
	if e := SaveCredentials(p, creds); e != nil {
		t.Fatal(e)
	}
	got, e := LoadCredentials(p)
	if e != nil {
		t.Fatal(e)
	}
	if got.RefreshToken != "REFRESH" || got.ClientID != "public" || got.Scope != "read" {
		t.Fatal("metadata changed")
	}
	file, _ := CredentialPath(p)
	_ = os.Chmod(file, 0644)
	if _, e := LoadCredentials(p); e == nil {
		t.Fatal("unsafe credentials loaded")
	}
	_ = os.Chmod(file, 0600)
	if e := ClearCredentials(p); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		t.Fatal("logout left OAuth credential file")
	}
}

func TestLoginRejectsNonLoopbackAndMissingOutput(t *testing.T) {
	for _, uri := range []string{"https://evil.example/callback", "http://0.0.0.0:58726/callback", "http://127.0.0.1:58726/callback?secret=x"} {
		_, err := Login(context.Background(), LoginOptions{RedirectURI: uri})
		if err == nil {
			t.Errorf("accepted %s", uri)
		}
	}
	_, err := Login(context.Background(), LoginOptions{ClientID: "public", RedirectURI: freeRedirect(t)})
	if err == nil || !strings.Contains(err.Error(), "output") {
		t.Fatalf("missing-output mode not refused: %v", err)
	}
}

func TestRegisterRequestsPublicClientNoSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var d map[string]any
		_ = json.Unmarshal(b, &d)
		if d["token_endpoint_auth_method"] != "none" {
			t.Error("not a public client")
		}
		w.WriteHeader(201)
		fmt.Fprint(w, `{"client_id":"public"}`)
	}))
	defer srv.Close()
	id, e := register(context.Background(), nil, srv.URL, DefaultRedirectURI)
	if e != nil || id != "public" {
		t.Fatalf("register=%s,%v", id, e)
	}
}

func TestRefreshRetainsMetadataAndSerializesConcurrentRequests(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "OLD-REFRESH" || r.Form.Get("client_id") != "public" {
			t.Error("incorrect refresh form")
		}
		fmt.Fprint(w, `{"access_token":"NEXT-ACCESS","token_type":"Bearer","expires_in":3600}`)
	}))
	defer srv.Close()
	proxy := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		copy := req.Clone(req.Context())
		u, _ := url.Parse(srv.URL)
		copy.URL = u
		return http.DefaultTransport.RoundTrip(copy)
	})}
	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveCredentials(configPath, &Credentials{AccessToken: "OLD-ACCESS", RefreshToken: "OLD-REFRESH", ClientID: "public", TokenEndpoint: TokenURL, Scope: "read", SessionID: strings.Repeat("a", 32), RedirectURI: DefaultRedirectURI, Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := refreshCredentials(context.Background(), configPath, proxy)
			if err == nil && (c.AccessToken != "NEXT-ACCESS" || c.RefreshToken != "OLD-REFRESH" || c.Scope != "read" || c.RedirectURI != DefaultRedirectURI || c.SessionID != strings.Repeat("a", 32)) {
				err = fmt.Errorf("refreshed metadata missing")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("refresh requests=%d,want1", requests.Load())
	}
}

func TestScopeKeyPartitionsOAuthLoginsAndDoesNotExposeRESTKey(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	p := filepath.Join(t.TempDir(), "config.toml")
	c := &Credentials{AccessToken: "TEST", ClientID: "public", TokenEndpoint: TokenURL}
	if err := SaveCredentials(p, c); err != nil {
		t.Fatal(err)
	}
	one, err := ScopeKey(p)
	if err != nil {
		t.Fatal(err)
	}
	two, err := ScopeKey(p)
	if err != nil {
		t.Fatal(err)
	}
	if one != two || len(one) != 38 || !strings.HasPrefix(one, "oauth-") {
		t.Fatalf("unstable or invalid OAuth scope: %q,%q", one, two)
	}
	loaded, err := LoadCredentials(p)
	if err != nil || loaded.SessionID == "" {
		t.Fatal("legacy OAuth session not migrated")
	}
	loaded.SessionID, _ = newSessionID()
	if err := SaveCredentials(p, loaded); err != nil {
		t.Fatal(err)
	}
	three, err := ScopeKey(p)
	if err != nil {
		t.Fatal(err)
	}
	if one == three {
		t.Fatal("distinct OAuth login shared local scope")
	}
	t.Setenv("VISTA_SOCIAL_API_KEY", "SECRET-REST-KEY")
	rest, err := ScopeKey(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rest, "rest-") || strings.Contains(rest, "SECRET") || rest == three {
		t.Fatal("REST scope exposed key or collided")
	}
}

func TestScopeKeyRejectsMalformedSessionIdentity(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveCredentials(p, &Credentials{AccessToken: "TEST", ClientID: "public", TokenEndpoint: TokenURL, SessionID: "../../unsafe"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ScopeKey(p); err == nil {
		t.Fatal("unsafe session scope accepted")
	}
}

func TestLogoutWaitsForRefreshAndRemovesFinalCredentials(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveCredentials(p, &Credentials{AccessToken: "TEST-OLD", RefreshToken: "TEST-REFRESH", ClientID: "public", TokenEndpoint: TokenURL, Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		fmt.Fprint(w, `{"access_token":"TEST-NEXT","refresh_token":"TEST-ROTATED","expires_in":3600}`)
	}))
	defer srv.Close()
	proxy := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		copy := req.Clone(req.Context())
		copy.URL, _ = url.Parse(srv.URL)
		return http.DefaultTransport.RoundTrip(copy)
	})}
	refreshed := make(chan error, 1)
	go func() { _, err := refreshCredentials(context.Background(), p, proxy); refreshed <- err }()
	<-entered
	cleared := make(chan error, 1)
	go func() { cleared <- ClearCredentials(p) }()
	select {
	case err := <-cleared:
		unblock()
		t.Fatalf("logout completed before the credential transaction: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	unblock()
	if err := <-refreshed; err != nil {
		t.Fatal(err)
	}
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(p); err == nil {
		t.Fatal("in-flight refresh restored credentials after logout")
	}
}

func TestRefreshSerializesAcrossProcesses(t *testing.T) {
	if os.Getenv("VISTA_TEST_REFRESH_CHILD") == "1" {
		proxy := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			copy := req.Clone(req.Context())
			copy.URL, _ = url.Parse(os.Getenv("VISTA_TEST_REFRESH_SERVER"))
			return http.DefaultTransport.RoundTrip(copy)
		})}
		c, err := refreshCredentials(context.Background(), os.Getenv("VISTA_TEST_REFRESH_CONFIG"), proxy)
		if err != nil {
			t.Fatal(err)
		}
		if c.RefreshToken != "TEST-ROTATED" {
			t.Fatal("child did not read the rotated credential")
		}
		return
	}
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveCredentials(p, &Credentials{AccessToken: "TEST-OLD", RefreshToken: "TEST-REFRESH", ClientID: "public", TokenEndpoint: TokenURL, Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		fmt.Fprint(w, `{"access_token":"TEST-NEXT","refresh_token":"TEST-ROTATED","expires_in":3600}`)
	}))
	defer srv.Close()
	children := make([]*exec.Cmd, 2)
	for i := range children {
		children[i] = exec.Command(os.Args[0], "-test.run=^TestRefreshSerializesAcrossProcesses$", "-test.timeout=15s")
		children[i].Env = append(os.Environ(), "VISTA_TEST_REFRESH_CHILD=1", "VISTA_TEST_REFRESH_CONFIG="+p, "VISTA_TEST_REFRESH_SERVER="+srv.URL)
		if err := children[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for _, child := range children {
		if err := child.Wait(); err != nil {
			t.Fatalf("synthetic refresh child failed: %v", err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("one token generation caused %d refresh requests", requests.Load())
	}
}

func TestPendingLoginCannotOverwriteLogoutOrNewLogin(t *testing.T) {
	for _, action := range []string{"logout-empty", "logout-existing", "new-login"} {
		t.Run(action, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.toml")
			if action != "logout-empty" {
				if err := SaveCredentials(p, &Credentials{AccessToken: "TEST-OLD", ClientID: "public", TokenEndpoint: TokenURL}); err != nil {
					t.Fatal(err)
				}
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, `{"access_token":"TEST-PENDING","expires_in":3600}`)
			}))
			defer srv.Close()
			notices := make(chan LoginNotice, 1)
			done := make(chan error, 1)
			redirect := freeRedirect(t)
			go func() {
				_, err := Login(context.Background(), LoginOptions{ConfigPath: p, ClientID: "public", RedirectURI: redirect, TokenEndpoint: srv.URL, CallbackTimeout: time.Second, Notify: func(n LoginNotice) error { notices <- n; return nil }})
				done <- err
			}()
			n := <-notices
			if action == "new-login" {
				if err := SaveCredentials(p, &Credentials{AccessToken: "TEST-NEWER", ClientID: "public", TokenEndpoint: TokenURL}); err != nil {
					t.Fatal(err)
				}
			} else if err := ClearCredentials(p); err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(n.AuthorizeURL)
			resp, err := http.Get(u.Query().Get("redirect_uri") + "?state=" + url.QueryEscape(n.StateID) + "&code=test")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if err := <-done; err == nil || !strings.Contains(err.Error(), "changed while login") {
				t.Fatalf("pending login did not reject changed credential generation: %v", err)
			}
			c, err := LoadCredentials(p)
			if action == "new-login" {
				if err != nil || c.AccessToken != "TEST-NEWER" {
					t.Fatal("pending login overwrote newer credentials")
				}
			} else if err == nil {
				t.Fatal("pending login restored logged-out credentials")
			}
		})
	}
}

func holdTestCredentialLock(t *testing.T, configPath string) func() {
	t.Helper()
	p, err := CredentialPath(configPath)
	if err != nil {
		t.Fatal(err)
	}
	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- cliutil.WithFileLock(p, func() error { close(held); <-release; return nil })
	}()
	<-held
	var once sync.Once
	unblock := func() {
		once.Do(func() {
			close(release)
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(unblock)
	return unblock
}

func TestCredentialLockWaitHonorsRefreshAndLoginTimeout(t *testing.T) {
	for _, mode := range []string{"refresh", "login"} {
		t.Run(mode, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.toml")
			if err := SaveCredentials(p, &Credentials{AccessToken: "TEST", ClientID: "public", TokenEndpoint: TokenURL}); err != nil {
				t.Fatal(err)
			}
			unblock := holdTestCredentialLock(t, p)
			done := make(chan error, 1)
			redirect := freeRedirect(t)
			go func() {
				var err error
				if mode == "refresh" {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
					defer cancel()
					_, err = refreshCredentials(ctx, p, nil)
				} else {
					_, err = Login(context.Background(), LoginOptions{ConfigPath: p, ClientID: "public", RedirectURI: redirect, TokenTimeout: 5 * time.Millisecond, Notify: func(LoginNotice) error { return nil }})
				}
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("lock wait returned %v", err)
				}
			case <-time.After(time.Second):
				unblock()
				<-done
				t.Fatal("credential lock ignored request timeout")
			}
			// Canceling a waiter must not queue work to run after the holder exits.
			unblock()
			c, err := LoadCredentials(p)
			if err != nil || c.AccessToken != "TEST" {
				t.Fatal("canceled lock wait changed credentials")
			}
		})
	}
}

func TestScopeKeyReadsEstablishedSessionWithoutWaitingForRefresh(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveCredentials(p, &Credentials{AccessToken: "TEST", ClientID: "public", TokenEndpoint: TokenURL, SessionID: strings.Repeat("a", 32)}); err != nil {
		t.Fatal(err)
	}
	unblock := holdTestCredentialLock(t, p)
	done := make(chan error, 1)
	go func() {
		scope, err := ScopeKey(p)
		if err == nil && scope != "oauth-"+strings.Repeat("a", 32) {
			err = fmt.Errorf("scope changed during refresh")
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		unblock()
		<-done
		t.Fatal("established scope read waited for credential transaction")
	}
}
