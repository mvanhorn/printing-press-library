// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: OAuth browser login and multi-account (--account) profiles.
// Registered via the novelCommandHooks path so `generate --force` preserves it.

package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/config"
)

// accountName backs the global --account flag. When set, config reads/writes
// route to a per-account file so several Reddit accounts each keep their own
// refresh token.
var accountName string

const (
	redditAuthorizeURL = "https://www.reddit.com/api/v1/authorize"
	redditTokenURL     = "https://www.reddit.com/api/v1/access_token" // #nosec G101 -- endpoint URL, not a credential
	// Default scopes: everything the user + moderator command surface needs.
	// PATCH(amend-2026-08-28): added "mysubreddits" — mod-sync/triage/rapsheet
	// call GET /subreddits/mine/moderator for moderated-sub auto-discovery,
	// which 403s without it. Tokens minted before this change need a re-auth.
	defaultAuthScopes = "identity read submit edit vote save history privatemessages subscribe mysubreddits modposts modflair modcontributors modmail modlog modconfig modwiki wikiread wikiedit"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.PersistentFlags().StringVar(&accountName, "account", "",
			"Named account profile; reads/writes a separate refresh token under accounts/<name>/config.toml")

		// Chain --account routing ahead of the generated PersistentPreRunE so
		// config.Load sees the account's config path before any command runs.
		prev := root.PersistentPreRunE
		root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
			if accountName != "" && strings.TrimSpace(flags.configPath) == "" {
				p, err := accountConfigPath(accountName)
				if err != nil {
					return err
				}
				flags.configPath = p
			}
			if prev != nil {
				return prev(cmd, args)
			}
			return nil
		}

		if authCmd := findSubcommand(root, "auth"); authCmd != nil {
			authCmd.AddCommand(newAuthLoginCmd(flags))
			// set-token is defined by the generator but not registered; the
			// client's own error text points users at it, so wire it up.
			if findSubcommand(authCmd, "set-token") == nil {
				authCmd.AddCommand(newAuthSetTokenCmd(flags))
			}
		}
	})
}

// accountConfigPath resolves ~/.config/reddit-pp-cli/accounts/<name>/config.toml.
// Each account gets its own directory because credentials live in a data/
// directory beside the config file; a shared directory would share tokens.
func accountConfigPath(name string) (string, error) {
	safe := filepath.Base(strings.TrimSpace(name))
	if safe == "" || safe == "." || safe == ".." || strings.ContainsAny(safe, "/\\") {
		return "", fmt.Errorf("invalid account name %q", name)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "reddit-pp-cli", "accounts", safe, "config.toml"), nil
}

func newAuthLoginCmd(flags *rootFlags) *cobra.Command {
	var clientID, clientSecret, scopes string
	var port int
	var noBrowser bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate a Reddit account through the browser and store its refresh token",
		Long: "Runs Reddit's OAuth installed-app flow: opens a consent page in your browser, " +
			"captures the authorization code on a local callback, exchanges it for a permanent " +
			"refresh token, and stores it. Use --account <name> to keep several accounts side by side.\n\n" +
			"Register an app first at https://www.reddit.com/prefs/apps (type: installed app) and set " +
			"its redirect URI to http://localhost:8765/callback (or pass --port).",
		Example:     "  reddit-pp-cli auth login --account modbot --client-id abc123",
		Annotations: map[string]string{"pp:endpoint": "auth.login"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				fmt.Fprintln(cmd.OutOrStdout(), "would start the browser OAuth flow and store a refresh token")
				return nil
			}
			// Side-effect guard: never open a browser or bind a port under the
			// verifier's sandboxed subprocess.
			if cliutil.IsVerifyEnv() {
				fmt.Fprintln(cmd.OutOrStdout(), "would start the browser OAuth flow and store a refresh token")
				return nil
			}

			cfg, err := config.Load(flags.configPath)
			if err != nil || cfg == nil {
				cfg = &config.Config{}
			}
			if clientID == "" {
				clientID = firstNonEmpty(os.Getenv("REDDIT_CLIENT_ID"), cfg.ClientID)
			}
			if clientSecret == "" {
				clientSecret = firstNonEmpty(os.Getenv("REDDIT_CLIENT_SECRET"), cfg.ClientSecret)
			}
			if clientID == "" {
				return usageErr(fmt.Errorf("a client id is required: pass --client-id, or set REDDIT_CLIENT_ID (register an app at https://www.reddit.com/prefs/apps)"))
			}

			redirect := fmt.Sprintf("http://localhost:%d/callback", port)
			state, err := randomState()
			if err != nil {
				return err
			}
			authURL := buildAuthorizeURL(clientID, redirect, scopes, state)

			// Start the local callback server before opening the browser.
			codeCh := make(chan string, 1)
			errCh := make(chan error, 1)
			srv, err := startCallbackServer(port, state, codeCh, errCh)
			if err != nil {
				return fmt.Errorf("starting callback server on port %d: %w", port, err)
			}
			defer srv.Close()

			fmt.Fprintf(cmd.ErrOrStderr(), "Open this URL to authorize:\n\n  %s\n\n", authURL)
			if !noBrowser {
				_ = openBrowser(authURL)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Waiting for the redirect to %s ...\n", redirect)

			var code string
			select {
			case code = <-codeCh:
			case err := <-errCh:
				return err
			case <-time.After(5 * time.Minute):
				return fmt.Errorf("timed out waiting for the OAuth callback")
			case <-cmd.Context().Done():
				return cmd.Context().Err()
			}

			access, refresh, expiry, err := exchangeCode(cmd.Context(), clientID, clientSecret, code, redirect)
			if err != nil {
				return err
			}
			if refresh == "" {
				return fmt.Errorf("Reddit did not return a refresh token; ensure the authorize request used duration=permanent (it does by default here) and the app is an installed/web app")
			}
			if err := cfg.SaveTokens(clientID, clientSecret, access, refresh, expiry); err != nil {
				return fmt.Errorf("saving tokens: %w", err)
			}
			who := "default account"
			if accountName != "" {
				who = "account " + accountName
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Authenticated %s. Refresh token stored at %s\n", who, cfg.Path)
			return nil
		},
	}
	cmd.Flags().StringVar(&clientID, "client-id", "", "Reddit app client id (or set REDDIT_CLIENT_ID)")
	cmd.Flags().StringVar(&clientSecret, "client-secret", "", "Reddit app client secret (blank for installed apps; or set REDDIT_CLIENT_SECRET)")
	cmd.Flags().StringVar(&scopes, "scopes", defaultAuthScopes, "Space-separated OAuth scopes to request")
	cmd.Flags().IntVar(&port, "port", 8765, "Local port for the OAuth callback (must match your app's redirect URI)")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Print the authorize URL instead of opening a browser")
	return cmd
}

func buildAuthorizeURL(clientID, redirect, scopes, state string) string {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("response_type", "code")
	q.Set("state", state)
	q.Set("redirect_uri", redirect)
	q.Set("duration", "permanent")
	q.Set("scope", scopes)
	return redditAuthorizeURL + "?" + q.Encode()
}

func startCallbackServer(port int, state string, codeCh chan<- string, errCh chan<- error) (*http.Server, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			http.Error(w, "authorization failed: "+e, http.StatusBadRequest)
			errCh <- fmt.Errorf("authorization denied: %s", e)
			return
		}
		if q.Get("state") != state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			errCh <- fmt.Errorf("OAuth state mismatch (possible CSRF); aborting")
			return
		}
		code := q.Get("code")
		if code == "" {
			http.Error(w, "no code", http.StatusBadRequest)
			errCh <- fmt.Errorf("callback carried no authorization code")
			return
		}
		fmt.Fprintln(w, "Authentication complete. You can close this tab and return to the terminal.")
		codeCh <- code
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	return srv, nil
}

func exchangeCode(ctx context.Context, clientID, clientSecret, code, redirect string) (access, refresh string, expiry time.Time, err error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirect)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, redditTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", time.Time{}, err
	}
	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "reddit-pp-cli/0.1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("token exchange request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", "", time.Time{}, fmt.Errorf("token exchange failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", "", time.Time{}, fmt.Errorf("decoding token response: %w", err)
	}
	if tok.Error != "" {
		return "", "", time.Time{}, fmt.Errorf("token exchange error: %s", tok.Error)
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return tok.AccessToken, tok.RefreshToken, exp, nil
}

func randomState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func openBrowser(u string) error {
	// u is always the OAuth authorize URL from buildAuthorizeURL, assembled
	// via url.Values.Encode() (not raw user input) and passed as a single
	// argv element with no shell involved, so there is no injection surface.
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Start() // #nosec G204 -- fixed OS opener + URL-encoded argv, no shell
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start() // #nosec G204 -- fixed OS opener + URL-encoded argv, no shell
	default:
		return exec.Command("xdg-open", u).Start() // #nosec G204 -- fixed OS opener + URL-encoded argv, no shell
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
