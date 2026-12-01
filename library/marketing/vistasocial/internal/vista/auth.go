package vista

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
)

const MCPURL = "https://mcp.vistasocial.com/mcp"
const AuthorizeURL = "https://vistasocial.com/api/oauth/authorize"
const TokenURL = "https://vistasocial.com/api/oauth/token" // #nosec G101 -- Public OAuth endpoint URL, not a credential.
const RegistrationURL = "https://vistasocial.com/api/oauth/clients"
const DefaultRedirectURI = "http://127.0.0.1:58726/callback"

type Credentials struct {
	SessionID     string    `json:"session_id,omitempty"`
	AccessToken   string    `json:"access_token"`
	RefreshToken  string    `json:"refresh_token,omitempty"`
	TokenType     string    `json:"token_type"`
	Expiry        time.Time `json:"expiry,omitempty"`
	Scope         string    `json:"scope,omitempty"`
	ClientID      string    `json:"client_id"`
	RedirectURI   string    `json:"redirect_uri"`
	TokenEndpoint string    `json:"token_endpoint"`
}

type LoginNotice struct {
	AuthorizeURL string    `json:"authorize_url"`
	StateID      string    `json:"state_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type LoginOptions struct {
	ConfigPath, ClientID, RedirectURI, Scope               string
	AuthorizeEndpoint, TokenEndpoint, RegistrationEndpoint string
	CallbackTimeout, TokenTimeout                          time.Duration
	HTTPClient                                             *http.Client
	Notify                                                 func(LoginNotice) error
	Launch                                                 func(string) error
}

func CredentialPath(configPath string) (string, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return "", err
	}
	return cfg.Path + ".oauth.json", nil
}

func LoadCredentials(configPath string) (*Credentials, error) {
	p, err := CredentialPath(configPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("OAuth not configured; run vistasocial-pp-cli auth login")
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("OAuth credential file must be a regular private file: %s", p)
	}
	opened, err := cliutil.ReadOpenedConfig(p)
	if err != nil {
		return nil, err
	}
	if opened.PermErr != nil {
		return nil, opened.PermErr
	}
	var c Credentials
	if err := json.Unmarshal(opened.Data, &c); err != nil {
		return nil, fmt.Errorf("invalid OAuth credential file; run auth login again")
	}
	if c.AccessToken == "" || c.ClientID == "" {
		return nil, fmt.Errorf("OAuth credential file is incomplete; run auth login again")
	}
	if c.TokenEndpoint != "" && c.TokenEndpoint != TokenURL {
		return nil, fmt.Errorf("OAuth token endpoint differs from the official provider; run auth login again")
	}
	return &c, nil
}

func saveCredentialsAt(path string, c *Credentials) error {
	if fi, err := os.Lstat(path); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing an unsafe OAuth credential file")
		}
		if err := cliutil.VerifyCredsPerms(path); err != nil {
			return fmt.Errorf("refusing an unsafe OAuth credential file: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ") // #nosec G117 -- Intentional private credential persistence; bytes only reach the atomic 0600 file below.
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".oauth-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(append(b, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return cliutil.VerifyCredsPerms(path)
}

// withCredentialLock serializes the complete credential transaction across
// CLI and MCP processes. The lock is stable even when the credential file is
// atomically replaced or removed.
func withCredentialLock(configPath string, fn func(path string) error) error {
	return withCredentialLockContext(context.Background(), configPath, fn)
}

func withCredentialLockContext(ctx context.Context, configPath string, fn func(path string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := CredentialPath(configPath)
	if err != nil {
		return err
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	guarded := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return fn(p)
	}
	if ctx.Done() == nil {
		return cliutil.WithFileLock(p, guarded)
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		acquired, err := cliutil.TryWithFileLock(p, guarded)
		if acquired || err != nil {
			return err
		}
		timer := time.NewTimer(5 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// A generation changes only on a login/save or logout, never during refresh.
// It lets a browser login wait without holding the lock while still refusing
// to overwrite a newer login or an intervening logout (including no-file logout).
func credentialGeneration(path string) (string, error) {
	p := path + ".generation"
	opened, err := cliutil.ReadOpenedConfig(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if opened.PermErr != nil {
		return "", opened.PermErr
	}
	generation := strings.TrimSpace(string(opened.Data))
	if b, err := hex.DecodeString(generation); err != nil || len(b) != 16 {
		return "", fmt.Errorf("OAuth credential generation is invalid")
	}
	return generation, nil
}

func advanceCredentialGeneration(path string) error {
	generation, err := newSessionID()
	if err != nil {
		return err
	}
	// The directory and lock are shared with the atomic credential save.
	f, err := os.CreateTemp(filepath.Dir(path), ".oauth-generation-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.WriteString(generation + "\n")
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path+".generation")
}

func SaveCredentials(configPath string, c *Credentials) error {
	return withCredentialLock(configPath, func(p string) error {
		// Advance first: a failed write must not let an older browser login commit.
		if err := advanceCredentialGeneration(p); err != nil {
			return err
		}
		return saveCredentialsAt(p, c)
	})
}

func ClearCredentials(configPath string) error {
	return withCredentialLock(configPath, func(p string) error {
		if err := advanceCredentialGeneration(p); err != nil {
			return err
		}
		err := os.Remove(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	})
}

// ScopeKey partitions local observations by credential context without exposing a key.
// An OAuth login receives a new random session identity; refresh preserves it.
func ScopeKey(configPath string) (string, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return "", err
	}
	if err := ValidateAuthConfig(cfg); err != nil {
		return "", err
	}
	if key := cfg.AuthHeader(); key != "" {
		sum := sha256.Sum256([]byte(key))
		return "rest-" + hex.EncodeToString(sum[:16]), nil
	}
	c, err := loadSessionCredentials(configPath)
	if err != nil {
		return "", err
	}
	return "oauth-" + c.SessionID, nil
}

// Atomic renames make normal session reads safe without waiting for a peer's
// token refresh. Only legacy files missing an identity need a write lock.
func loadSessionCredentials(configPath string) (*Credentials, error) {
	c, err := LoadCredentials(configPath)
	if err != nil {
		return nil, err
	}
	if c.SessionID == "" {
		err = withCredentialLock(configPath, func(p string) error {
			c, err = LoadCredentials(configPath)
			if err != nil {
				return err
			}
			if c.SessionID == "" {
				c.SessionID, err = newSessionID()
				if err != nil {
					return err
				}
				return saveCredentialsAt(p, c)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if decoded, err := hex.DecodeString(c.SessionID); err != nil || len(decoded) != 16 {
		return nil, fmt.Errorf("OAuth session identity is invalid; run auth login again")
	}
	return c, nil
}

func newSessionID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func tokenClient(base *http.Client) *http.Client {
	if base == nil {
		base = &http.Client{Timeout: 25 * time.Second}
	}
	c := *base
	// Refuse all redirects, including same-origin: never replay a code or refresh token.
	c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func authorizeURI(endpoint, clientID, redirect, scope, state, verifier string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(verifier))
	q := u.Query()
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirect)
	q.Set("response_type", "code")
	q.Set("state", state)
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(h[:]))
	if scope != "" {
		q.Set("scope", scope)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func register(ctx context.Context, client *http.Client, endpoint, redirect string) (string, error) {
	body, _ := json.Marshal(map[string]any{"client_name": "Vista Social Printing Press CLI", "redirect_uris": []string{redirect}, "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	limiter := cliutil.NewAdaptiveLimiter(1)
	if err := limiter.Wait(ctx); err != nil {
		return "", err
	}
	res, err := tokenClient(client).Do(req)
	if err != nil {
		return "", fmt.Errorf("registering OAuth public client: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		limiter.OnRateLimit()
		return "", &cliutil.RateLimitError{URL: endpoint, RetryAfter: cliutil.RetryAfter(res)}
	}
	limiter.OnSuccess()
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return "", fmt.Errorf("OAuth client registration returned HTTP %d", res.StatusCode)
	}
	var d struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil {
		return "", fmt.Errorf("decoding OAuth client registration: %w", err)
	}
	if d.ClientID == "" || d.ClientSecret != "" {
		return "", fmt.Errorf("OAuth provider did not issue a public client with no secret")
	}
	return d.ClientID, nil
}

func exchange(ctx context.Context, client *http.Client, endpoint string, form url.Values) (*Credentials, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	limiter := cliutil.NewAdaptiveLimiter(1)
	if err := limiter.Wait(ctx); err != nil {
		return nil, err
	}
	res, err := tokenClient(client).Do(req)
	if err != nil {
		return nil, fmt.Errorf("OAuth token request failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		limiter.OnRateLimit()
		return nil, &cliutil.RateLimitError{URL: endpoint, RetryAfter: cliutil.RetryAfter(res)}
	}
	limiter.OnSuccess()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("OAuth token endpoint returned HTTP %d; run auth login again if access was revoked", res.StatusCode)
	}
	var d struct {
		AccessToken  string  `json:"access_token"`
		RefreshToken string  `json:"refresh_token"`
		TokenType    string  `json:"token_type"`
		ExpiresIn    float64 `json:"expires_in"`
		Scope        string  `json:"scope"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("decoding OAuth token response: %w", err)
	}
	if d.AccessToken == "" {
		return nil, fmt.Errorf("OAuth token response has no access_token")
	}
	if d.TokenType != "" && !strings.EqualFold(d.TokenType, "Bearer") {
		return nil, fmt.Errorf("OAuth token response uses an unsupported token type")
	}
	c := &Credentials{AccessToken: d.AccessToken, RefreshToken: d.RefreshToken, TokenType: "Bearer", Scope: d.Scope, TokenEndpoint: endpoint}
	if d.ExpiresIn > 0 {
		c.Expiry = time.Now().Add(time.Duration(d.ExpiresIn * float64(time.Second)))
	}
	return c, nil
}

func Login(ctx context.Context, opts LoginOptions) (*Credentials, error) {
	if opts.RedirectURI == "" {
		opts.RedirectURI = DefaultRedirectURI
	}
	if opts.AuthorizeEndpoint == "" {
		opts.AuthorizeEndpoint = AuthorizeURL
	}
	if opts.TokenEndpoint == "" {
		opts.TokenEndpoint = TokenURL
	}
	if opts.RegistrationEndpoint == "" {
		opts.RegistrationEndpoint = RegistrationURL
	}
	if opts.CallbackTimeout <= 0 {
		opts.CallbackTimeout = 5 * time.Minute
	}
	if opts.TokenTimeout <= 0 {
		opts.TokenTimeout = 25 * time.Second
	}
	u, err := url.Parse(opts.RedirectURI)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
		return nil, fmt.Errorf("--redirect-uri must be a plain HTTP loopback callback URL")
	}
	if u.Port() == "" || u.Path == "" {
		return nil, fmt.Errorf("--redirect-uri must include a port and callback path")
	}
	var generation string
	lockCtx, lockCancel := context.WithTimeout(ctx, opts.TokenTimeout)
	err = withCredentialLockContext(lockCtx, opts.ConfigPath, func(p string) error {
		var err error
		generation, err = credentialGeneration(p)
		return err
	})
	lockCancel()
	if err != nil {
		return nil, err
	}
	listenerHost := host
	if host == "localhost" {
		listenerHost = "127.0.0.1"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(listenerHost, u.Port()))
	if err != nil {
		return nil, fmt.Errorf("listening for OAuth callback: %w", err)
	}
	defer listener.Close()
	if opts.ClientID == "" {
		regCtx, cancel := context.WithTimeout(ctx, opts.TokenTimeout)
		opts.ClientID, err = register(regCtx, opts.HTTPClient, opts.RegistrationEndpoint, opts.RedirectURI)
		cancel()
		if err != nil {
			return nil, err
		}
	}
	state, err := randomToken()
	if err != nil {
		return nil, err
	}
	verifier, err := randomToken()
	if err != nil {
		return nil, err
	}
	authorize, err := authorizeURI(opts.AuthorizeEndpoint, opts.ClientID, opts.RedirectURI, opts.Scope, state, verifier)
	if err != nil {
		return nil, err
	}
	type callback struct {
		code string
		err  error
	}
	ch := make(chan callback, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(u.Path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", 405)
			return
		}
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "Invalid OAuth state", 400)
			return
		}
		result := callback{code: q.Get("code")}
		if q.Get("error") != "" {
			result.err = fmt.Errorf("OAuth authorization was declined")
		}
		if result.code == "" && result.err == nil {
			http.Error(w, "Missing authorization code", 400)
			return
		}
		select {
		case ch <- result:
			fmt.Fprintln(w, "Authorization received. You can return to the terminal.")
		default:
			http.Error(w, "Callback already received", 409)
		}
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	if opts.Notify == nil && opts.Launch == nil {
		return nil, fmt.Errorf("OAuth login requires an authorization URL output or browser launcher")
	}
	if opts.Notify != nil {
		if err := opts.Notify(LoginNotice{AuthorizeURL: authorize, StateID: state, ExpiresAt: time.Now().Add(opts.CallbackTimeout)}); err != nil {
			return nil, err
		}
	}
	if opts.Launch != nil {
		if err := opts.Launch(authorize); err != nil {
			return nil, fmt.Errorf("browser launch failed; use the printed authorize_url: %w", err)
		}
	}
	waitCtx, waitCancel := context.WithTimeout(ctx, opts.CallbackTimeout)
	var result callback
	select {
	case result = <-ch:
		waitCancel()
	case <-waitCtx.Done():
		waitCancel()
		return nil, fmt.Errorf("waiting for OAuth callback: %w", waitCtx.Err())
	}
	if result.err != nil {
		return nil, result.err
	}
	// Deliberately use the original context, not the nearly-expired callback context.
	tokenCtx, tokenCancel := context.WithTimeout(ctx, opts.TokenTimeout)
	defer tokenCancel()
	creds, err := exchange(tokenCtx, opts.HTTPClient, opts.TokenEndpoint, url.Values{"grant_type": {"authorization_code"}, "code": {result.code}, "client_id": {opts.ClientID}, "redirect_uri": {opts.RedirectURI}, "code_verifier": {verifier}})
	if err != nil {
		return nil, err
	}
	creds.ClientID = opts.ClientID
	creds.RedirectURI = opts.RedirectURI
	creds.SessionID, err = newSessionID()
	if err != nil {
		return nil, err
	}
	if creds.Scope == "" {
		creds.Scope = opts.Scope
	}
	if err := withCredentialLockContext(tokenCtx, opts.ConfigPath, func(p string) error {
		current, err := credentialGeneration(p)
		if err != nil {
			return err
		}
		if current != generation {
			return fmt.Errorf("OAuth credentials changed while login was pending; run auth login again")
		}
		if err := advanceCredentialGeneration(p); err != nil {
			return err
		}
		return saveCredentialsAt(p, creds)
	}); err != nil {
		return nil, fmt.Errorf("saving OAuth credentials: %w", err)
	}
	return creds, nil
}

func refreshCredentials(ctx context.Context, configPath string, client *http.Client) (*Credentials, error) {
	return refreshCredentialsForSession(ctx, configPath, client, "")
}

func refreshCredentialsForSession(ctx context.Context, configPath string, client *http.Client, sessionID string) (*Credentials, error) {
	var result *Credentials
	err := withCredentialLockContext(ctx, configPath, func(p string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		c, err := LoadCredentials(configPath)
		if err != nil {
			return err
		}
		if sessionID != "" && c.SessionID != sessionID {
			return fmt.Errorf("OAuth login changed during this operation; retry with the current session")
		}
		if c.Expiry.IsZero() || time.Until(c.Expiry) > 30*time.Second {
			result = c
			return nil
		}
		if c.RefreshToken == "" {
			return fmt.Errorf("OAuth access expired without a refresh token; run auth login")
		}
		tokenCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		next, err := exchange(tokenCtx, client, TokenURL, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.RefreshToken}, "client_id": {c.ClientID}})
		if err != nil {
			return err
		}
		next.ClientID = c.ClientID
		next.RedirectURI = c.RedirectURI
		next.SessionID = c.SessionID
		if next.RefreshToken == "" {
			next.RefreshToken = c.RefreshToken
		}
		if next.Scope == "" {
			next.Scope = c.Scope
		}
		if err := saveCredentialsAt(p, next); err != nil {
			return err
		}
		result = next
		return nil
	})
	return result, err
}
