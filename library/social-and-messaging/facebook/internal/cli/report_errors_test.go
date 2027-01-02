// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/internal/cliutil"
)

// failingPage answers every read with one failure and never opens a browser.
type failingPage struct {
	status int // 0 is a reader refusal
	body   string
	calls  int
}

func (p *failingPage) RoundTrip(req *http.Request) (*http.Response, error) {
	p.calls++
	if p.status == 0 {
		return nil, client.TerminalError(errors.New(p.body))
	}
	return &http.Response{StatusCode: p.status, Request: req, Header: http.Header{"Content-Type": {"text/plain"}},
		Body: io.NopCloser(strings.NewReader(p.body)), ContentLength: int64(len(p.body))}, nil
}

func TestReportsClassifyClientErrors(t *testing.T) {
	// Press's dogfood mode disables retries, so a 429 does not wait.
	t.Setenv(cliutil.DogfoodEnvVar, "1")
	commands := map[string][]string{
		"upwork-pp-cli":   {"shortlist", "verification", "contracts", "competition", "repairs", "connects"},
		"facebook-pp-cli": {"digest", "questions", "restrictions", "requests", "audience", "recurring"},
	}[RootCmd().Name()]
	if len(commands) != 6 {
		t.Fatalf("no report list for %s", RootCmd().Name())
	}
	failures := []struct {
		name, body   string
		status, code int
	}{
		{"reader refusal", "page could not be verified", 0, 5},
		{"missing", "no such page", http.StatusNotFound, 3},
		{"forbidden", "not allowed", http.StatusForbidden, 5},
		{"challenge", "Verify you are human", http.StatusForbidden, 7},
		{"rate limited", "slow down", http.StatusTooManyRequests, 7},
	}
	saved := clientHooks
	t.Cleanup(func() { clientHooks = saved })
	for _, command := range commands {
		for _, failure := range failures {
			for _, asJSON := range []bool{true, false} {
				name, args := command+"/"+failure.name+"/text", []string{command}
				if asJSON {
					name, args = command+"/"+failure.name+"/json", []string{command, "--json"}
				}
				t.Run(name, func(t *testing.T) {
					page := &failingPage{status: failure.status, body: failure.body}
					clientHooks = append(append([]func(*client.Client) error{}, saved...), func(c *client.Client) error {
						c.HTTPClient.Transport = page
						return nil
					})
					out, err := runProbe(t, t.TempDir(), args...)
					if err == nil || ExitCode(err) != failure.code {
						t.Fatalf("exit %d, want %d: %v", ExitCode(err), failure.code, err)
					}
					if page.calls != 1 {
						t.Fatalf("%d reads, want 1", page.calls)
					}
					if !asJSON {
						if len(out) != 0 {
							t.Fatalf("text mode wrote to stdout: %s", out)
						}
						return
					}
					// Unmarshal also rejects a second document on stdout.
					var got struct {
						Error string `json:"error"`
						Code  int    `json:"code"`
					}
					if jsonErr := json.Unmarshal(out, &got); jsonErr != nil {
						t.Fatalf("%v: %q", jsonErr, out)
					}
					if got.Code != failure.code || got.Error != err.Error() {
						t.Fatalf("envelope %+v does not match %v", got, err)
					}
				})
			}
		}
	}
}
