package cli

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/config"

	"github.com/spf13/cobra"
)

const (
	capcutMCP   = client.CapCutMCPURL
	capcutOAuth = capcutMCP + "/oauth"
	capcutScope = "capcut:mcp"
)

func capcutLoginCmd(flags *rootFlags) *cobra.Command {
	var noOpen bool
	cmd := &cobra.Command{
		Use: "login", Short: "Connect your CapCut account with OAuth and PKCE",
		Example:     "  capcut-pp-cli auth login\n  capcut-pp-cli auth login --no-open",
		Annotations: map[string]string{"mcp:hidden": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(errors.New("auth login does not accept positional arguments"))
			}
			if dryRunOK(flags) || requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "auth login")
			}
			if noOpen && (flags.asJSON || flags.agent) {
				return usageErr(errors.New("--no-open requires human-readable output for the authorization URL"))
			}
			return capcutLogin(cmd, flags, noOpen)
		},
	}
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Print the authorization URL for manual browser opening")
	return cmd
}

func capcutLogin(cmd *cobra.Command, flags *rootFlags, noOpen bool) error {
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return configErr(err)
	}
	hc, err := flags.oauthHTTPClient(cfg)
	if err != nil {
		return err
	}
	hc.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("start CapCut callback: %w", err)
	}
	defer listener.Close()
	callback := "http://" + listener.Addr().String() + "/callback"

	clientID, err := capcutRegister(cmd.Context(), hc, capcutOAuth, callback)
	if err != nil {
		return authErr(err)
	}
	state, err := generatePKCEVerifier()
	if err != nil {
		return err
	}
	verifier, err := generatePKCEVerifier()
	if err != nil {
		return err
	}
	authorizeURL := capcutAuthorizeURL(capcutOAuth, clientID, callback, state, verifier)
	callbacks := make(chan capcutCallback, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", capcutCallbackHandler(state, callbacks))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	defer server.Close()
	go server.Serve(listener)

	if noOpen {
		fmt.Fprintln(cmd.ErrOrStderr(), "Open this CapCut authorization URL in your browser:")
		fmt.Fprintln(cmd.ErrOrStderr(), authorizeURL)
	} else {
		if !flags.asJSON && !flags.agent {
			fmt.Fprintln(cmd.ErrOrStderr(), "Opening CapCut authorization. If needed, paste this URL into your browser:")
			fmt.Fprintln(cmd.ErrOrStderr(), authorizeURL)
		}
		if err := capcutOpenBrowser(cmd.Context(), authorizeURL); err != nil {
			if flags.asJSON || flags.agent {
				return errors.New("could not open CapCut authorization browser; retry auth login --no-open in a terminal")
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "The browser could not be opened automatically. Open the URL above while this command waits.")
		}
	}
	browserWait, cancel := context.WithTimeout(cmd.Context(), 8*time.Minute)
	defer cancel()
	var code string
	select {
	case result := <-callbacks:
		if result.err != nil {
			return authErr(result.err)
		}
		code = result.code
	case <-browserWait.Done():
		return authErr(fmt.Errorf("waiting for CapCut authorization: %w", browserWait.Err()))
	}
	token, err := capcutExchange(cmd.Context(), hc, capcutOAuth, clientID, callback, verifier, code)
	if err != nil {
		return authErr(err)
	}
	expiry := time.Time{}
	if token.ExpiresIn > 0 {
		expiry = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	}
	cfg.MarkCredentialsExplicit(true, true)
	if err := cfg.SaveTokens(clientID, "", token.AccessToken, token.RefreshToken, expiry); err != nil {
		return fmt.Errorf("save CapCut OAuth credentials: %w", err)
	}
	result := map[string]any{"authenticated": true, "scope": capcutScope}
	if !expiry.IsZero() {
		result["expires_at"] = expiry
	}
	return flags.printJSON(cmd, result)
}

func capcutOpenBrowser(ctx context.Context, address string) error {
	target, err := url.Parse(address)
	if err != nil || target.Scheme != "https" || target.Host != "www.capcut.com" || target.User != nil || target.Path != "/api/external_mcp/oauth/authorize" {
		return errors.New("invalid CapCut authorization URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{address}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", address}
	default:
		name, args = "xdg-open", []string{address}
	}
	// #nosec G204 -- The OS selects the executable and the CapCut URL is passed as a single argument to the opener.
	return exec.CommandContext(ctx, name, args...).Run()
}

func capcutAuthorizeURL(issuer, clientID, callback, state, verifier string) string {
	params := url.Values{
		"client_id": {clientID}, "redirect_uri": {callback}, "response_type": {"code"},
		"state": {state}, "resource": {capcutMCP}, "scope": {capcutScope},
		"code_challenge": {pkceCodeChallengeS256(verifier)}, "code_challenge_method": {"S256"},
	}
	return issuer + "/authorize?" + params.Encode()
}

type capcutCallback struct {
	code string
	err  error
}

func capcutCallbackHandler(state string, callbacks chan<- capcutCallback) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("state")), []byte(state)) != 1 {
			http.Error(w, "Invalid OAuth state.", http.StatusBadRequest)
			return
		}
		code := r.URL.Query().Get("code")
		var result capcutCallback
		if code == "" || r.URL.Query().Has("error") {
			result.err = errors.New("CapCut declined or did not complete authorization")
			http.Error(w, "CapCut authorization did not complete.", http.StatusBadRequest)
		} else {
			result.code = code
			fmt.Fprintln(w, "CapCut returned authorization to Printing Press. You can close this tab.")
		}
		select {
		case callbacks <- result:
		default:
		}
	}
}

func capcutRegister(ctx context.Context, hc *http.Client, issuer, callback string) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"redirect_uris": []string{callback}, "client_name": "CapCut Printing Press CLI",
		"grant_types":    []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none", "scope": capcutScope,
	})
	if err != nil {
		return "", err
	}
	var registration struct {
		ClientID     string   `json:"client_id"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := capcutOAuthRequest(ctx, hc, issuer+"/register", "application/json", payload, &registration); err != nil {
		return "", fmt.Errorf("register CapCut OAuth client: %w", err)
	}
	if registration.ClientID == "" || registration.AuthMethod != "none" || len(registration.RedirectURIs) != 1 || registration.RedirectURIs[0] != callback {
		return "", errors.New("CapCut returned incompatible public-client registration")
	}
	return registration.ClientID, nil
}

func capcutExchange(ctx context.Context, hc *http.Client, issuer, clientID, callback, verifier, code string) (*authorizationCodeToken, error) {
	params := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {callback}, "code_verifier": {verifier}, "resource": {capcutMCP},
	}
	var token authorizationCodeToken
	if err := capcutOAuthRequest(ctx, hc, issuer+"/token", "application/x-www-form-urlencoded", []byte(params.Encode()), &token); err != nil {
		return nil, fmt.Errorf("exchange CapCut OAuth code: %w", err)
	}
	if token.AccessToken == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		return nil, errors.New("CapCut did not return a bearer access token")
	}
	return &token, nil
}

func capcutOAuthRequest(ctx context.Context, hc *http.Client, endpoint, contentType string, payload []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	response, err := cliutil.OAuthTokenHTTPClient(hc).Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var failure struct {
			Code string `json:"error"`
		}
		_ = decoder.Decode(&failure)
		switch failure.Code {
		case "invalid_request", "invalid_grant", "invalid_client", "unauthorized_client", "invalid_target", "server_error":
			return fmt.Errorf("HTTP %d (%s)", response.StatusCode, failure.Code)
		default:
			return fmt.Errorf("HTTP %d", response.StatusCode)
		}
	}
	return decoder.Decode(out)
}
