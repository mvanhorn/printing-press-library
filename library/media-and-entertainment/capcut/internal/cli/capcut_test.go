package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCapCutOAuthPublicClient(t *testing.T) {
	const redirect = "http://127.0.0.1:32145/callback"
	const verifier = "a-verifier-long-enough-for-proof"
	const state = "our-private-state"
	const clientID = "public-test-id"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/register":
			var registration struct {
				RedirectURIs []string `json:"redirect_uris"`
				Method       string   `json:"token_endpoint_auth_method"`
			}
			if err := json.NewDecoder(r.Body).Decode(&registration); err != nil || len(registration.RedirectURIs) != 1 || registration.RedirectURIs[0] != redirect || registration.Method != "none" {
				t.Errorf("registration used wrong OAuth public-client parameters")
				http.Error(w, "", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"client_id":%q,"redirect_uris":[%q],"token_endpoint_auth_method":"none"}`, clientID, redirect)
		case "/token":
			err := r.ParseForm()
			if err != nil || r.Form.Get("code_verifier") != verifier || r.Form.Get("resource") != capcutMCP || r.Form.Get("redirect_uri") != redirect || r.Form.Get("code") != "auth-code" || r.Form.Get("client_id") != clientID || r.Form.Has("client_secret") {
				t.Errorf("token exchange used wrong OAuth public-client parameters")
				http.Error(w, "", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"token_type":"Bearer","access_token":"test-token","refresh_token":"test-refresh","expires_in":3600}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	id, err := capcutRegister(t.Context(), server.Client(), server.URL, redirect)
	if err != nil || id != clientID {
		t.Fatalf("register: %v", err)
	}
	authURL, err := url.Parse(capcutAuthorizeURL(server.URL, id, redirect, state, verifier))
	if err != nil {
		t.Fatal(err)
	}
	query := authURL.Query()
	if query.Get("state") != state || query.Get("scope") != capcutScope || query.Get("response_type") != "code" || query.Get("redirect_uri") != redirect || query.Get("code_challenge") != pkceCodeChallengeS256(verifier) || query.Get("code_challenge_method") != "S256" || len(query["resource"]) != 1 || query.Get("resource") != capcutMCP {
		t.Fatal("authorize request missing required OAuth values")
	}
	callbacks := make(chan capcutCallback, 1)
	handler := capcutCallbackHandler(state, callbacks)
	rejected := httptest.NewRecorder()
	handler.ServeHTTP(rejected, httptest.NewRequest(http.MethodGet, "/callback?state=wrong&code=unexpected", nil))
	if rejected.Code != 400 || len(callbacks) != 0 {
		t.Fatal("invalid state reached token exchange")
	}
	accepted := httptest.NewRecorder()
	handler.ServeHTTP(accepted, httptest.NewRequest(http.MethodGet, "/callback?state="+state+"&code=auth-code", nil))
	if accepted.Code != 200 || len(callbacks) != 1 {
		t.Fatal("matching OAuth callback was not accepted")
	}
	result := <-callbacks
	token, err := capcutExchange(t.Context(), server.Client(), server.URL, id, redirect, verifier, result.code)
	if err != nil || token.AccessToken != "test-token" || token.RefreshToken != "test-refresh" || token.ExpiresIn != 3600 {
		t.Fatalf("OAuth token exchange or metadata failed: %v", err)
	}
}

func TestCapCutQuoteValidation(t *testing.T) {
	input := map[string]any{
		"media_type":       "image",
		"parameters":       map[string]any{"model": "seedream4.3", "prompt": "Studio product photo on a white table", "ratio": "1:1", "resolution": "2K", "count": json.Number("1")},
		"reference_assets": []any{},
	}
	if err := capcutValidateInput("capcut_estimate_generation_credits", capcutToolArguments(input)); err != nil {
		t.Fatal(err)
	}
	delete(input, "parameters")
	if err := capcutValidateInput("capcut_estimate_generation_credits", input); err == nil || !strings.Contains(err.Error(), "parameters") {
		t.Fatalf("missing quote parameters should fail schema validation: %v", err)
	}
}

func TestCapCutLoginNoOpenMachineOutput(t *testing.T) {
	flags := &rootFlags{asJSON: true}
	cmd := capcutLoginCmd(flags)
	cmd.SetArgs([]string{"--no-open"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "human-readable") {
		t.Fatalf("expected fail-fast before browser action: %v", err)
	}
}

func TestCapCutSavedResultsAndMarkdown(t *testing.T) {
	tight := json.RawMessage(`{"meta":{"source":"live"},"results":{"templates":[]}}`)
	if value := string(capcutResultPayload(tight)); value != `{"templates":[]}` {
		t.Fatalf("agent envelope not unwrapped: %s", value)
	}
	link := "https://www.capcut.com/template-detail/99?lang=es&source=public"
	if got := capcutReferenceURL(link); got != link {
		t.Fatal("published detail query changed")
	}
	if got := capcutReferenceURL("https://www.capcut.com/file?access_token=placeholder"); got != "" {
		t.Fatal("credential-shaped query retained")
	}
	for _, link := range []string{
		"https://www.capcut.com/template-detail/99?alias=bad> broken",
		"https://www.capcut.com/template-detail/99#access_token=placeholder",
	} {
		if got := capcutReferenceURL(link); got != "" {
			t.Fatal("unsafe detail link retained")
		}
	}
	if got := capcutMarkdownText("[caption](https://example.com)"); !strings.HasPrefix(got, `\[caption\]\(`) {
		t.Fatalf("Markdown control characters not escaped: %s", got)
	}
}
