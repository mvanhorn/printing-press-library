// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/cliutil/testenv"
)

const llmsTxtFixture = `# Circle Developers

> Agents can also search and read this documentation through its [MCP server](https://api.circle.so/~gitbook/mcp).

## Developers

- [Overview](https://api.circle.so/get-started/overview.md): An overview of the Circle Developer platform
- [Concepts](https://api.circle.so/get-started/concepts.md)

## Admin API

- [Admin API](https://api.circle.so/apis/admin-api.md): The Circle Admin API is designed for community admins to build automations, migration scripts, and administrative integrations.
- [Quick start](https://api.circle.so/apis/admin-api/quick-start.md): To get started with the Admin API, follow these steps.
`

// TestNovelLlmsTxtHelpWires smoke-tests that the llms-txt command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelLlmsTxtHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"llms-txt", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("llms-txt --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "llms-txt"} {
		if !strings.Contains(help, want) {
			t.Fatalf("llms-txt --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestParseLlmsTxt(t *testing.T) {
	result := parseLlmsTxt(llmsTxtFixture, "https://api.circle.so/llms.txt")
	if result.Title != "Circle Developers" {
		t.Errorf("title = %q, want %q", result.Title, "Circle Developers")
	}
	if result.SourceURL != "https://api.circle.so/llms.txt" {
		t.Errorf("source_url = %q, want %q", result.SourceURL, "https://api.circle.so/llms.txt")
	}
	if result.Content != llmsTxtFixture {
		t.Errorf("content not preserved verbatim")
	}
	if len(result.Entries) != 4 {
		t.Fatalf("entries count = %d, want 4; entries = %+v", len(result.Entries), result.Entries)
	}
	// First entry
	e0 := result.Entries[0]
	if e0.Text != "Overview" {
		t.Errorf("entries[0].text = %q, want %q", e0.Text, "Overview")
	}
	if e0.URL != "https://api.circle.so/get-started/overview.md" {
		t.Errorf("entries[0].url = %q", e0.URL)
	}
	if e0.Section != "Developers" {
		t.Errorf("entries[0].section = %q, want %q", e0.Section, "Developers")
	}
	if e0.Description != "An overview of the Circle Developer platform" {
		t.Errorf("entries[0].description = %q", e0.Description)
	}
	// Second entry (no description)
	e1 := result.Entries[1]
	if e1.Text != "Concepts" {
		t.Errorf("entries[1].text = %q", e1.Text)
	}
	if e1.Description != "" {
		t.Errorf("entries[1].description = %q, want empty", e1.Description)
	}
	if e1.Section != "Developers" {
		t.Errorf("entries[1].section = %q", e1.Section)
	}
	// Third entry (different section)
	e2 := result.Entries[2]
	if e2.Section != "Admin API" {
		t.Errorf("entries[2].section = %q, want %q", e2.Section, "Admin API")
	}
	if e2.Text != "Admin API" {
		t.Errorf("entries[2].text = %q", e2.Text)
	}
}

func TestParseLlmsTxtEntry(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		section  string
		wantText string
		wantURL  string
		wantDesc string
	}{
		{
			name:     "with description",
			input:    "[Overview](https://api.circle.so/get-started/overview.md): An overview",
			section:  "Developers",
			wantText: "Overview",
			wantURL:  "https://api.circle.so/get-started/overview.md",
			wantDesc: "An overview",
		},
		{
			name:     "without description",
			input:    "[Concepts](https://api.circle.so/get-started/concepts.md)",
			section:  "Developers",
			wantText: "Concepts",
			wantURL:  "https://api.circle.so/get-started/concepts.md",
			wantDesc: "",
		},
		{
			name:    "no link",
			input:   "no link here",
			wantURL: "",
		},
		{
			name:    "empty",
			input:   "",
			wantURL: "",
		},
		{
			name:    "malformed - no close bracket",
			input:   "[Bad link(https://example.com)",
			wantURL: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := parseLlmsTxtEntry(tc.input, tc.section)
			if e.URL != tc.wantURL {
				t.Errorf("url = %q, want %q", e.URL, tc.wantURL)
			}
			if tc.wantURL == "" {
				return
			}
			if e.Text != tc.wantText {
				t.Errorf("text = %q, want %q", e.Text, tc.wantText)
			}
			if e.Description != tc.wantDesc {
				t.Errorf("description = %q, want %q", e.Description, tc.wantDesc)
			}
		})
	}
}

func useLlmsTxtServer(t *testing.T, status int, body string) {
	t.Helper()
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("public llms.txt request carried credentials: Authorization=%q Cookie=%q", r.Header.Get("Authorization"), r.Header.Get("Cookie"))
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(func() {
		srv.Close()
		if calls != 1 {
			t.Errorf("expected 1 HTTP call, got %d", calls)
		}
	})
	prev := llmsTxtSourceURL
	llmsTxtSourceURL = srv.URL
	t.Cleanup(func() { llmsTxtSourceURL = prev })
}

func TestFetchLlmsTxt(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("CIRCLE_API_TOKEN", "should-not-be-sent")
	for _, tc := range []struct {
		name    string
		body    string
		status  int
		wantErr bool
	}{
		{
			name:   "ok",
			body:   llmsTxtFixture,
			status: http.StatusOK,
		},
		{
			name:    "non-200",
			body:    "not found",
			status:  http.StatusNotFound,
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useLlmsTxtServer(t, tc.status, tc.body)
			got, err := fetchLlmsTxt(context.Background(), &rootFlags{timeout: 5 * time.Second})
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.body {
				t.Errorf("body mismatch: got %q, want %q", got, tc.body)
			}
			if tc.wantErr {
				var api *client.APIError
				if !errors.As(err, &api) || api.StatusCode != tc.status {
					t.Fatalf("error = %v, want APIError status %d", err, tc.status)
				}
			}
		})
	}
}

func TestLlmsTxtStatusExitCodes(t *testing.T) {
	testenv.Isolate(t)
	for _, tc := range []struct {
		status int
		code   int
	}{
		{http.StatusUnauthorized, 4},
		{http.StatusForbidden, 4},
		{http.StatusNotFound, 3},
		{http.StatusTooManyRequests, 7},
		{http.StatusInternalServerError, 5},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			useLlmsTxtServer(t, tc.status, "nope")
			cmd := RootCmd()
			cmd.SetArgs([]string{"llms-txt", "--json", "--no-learn"})
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			err := cmd.Execute()
			if ExitCode(err) != tc.code {
				t.Fatalf("ExitCode = %d, want %d; err = %v", ExitCode(err), tc.code, err)
			}
			var api *client.APIError
			if !errors.As(err, &api) || api.StatusCode != tc.status {
				t.Fatalf("error = %v, want APIError status %d", err, tc.status)
			}
		})
	}
}

func TestLlmsTxtHonorsTimeout(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	prev := llmsTxtSourceURL
	llmsTxtSourceURL = srv.URL
	t.Cleanup(func() { llmsTxtSourceURL = prev })

	_, err := fetchLlmsTxt(context.Background(), &rootFlags{timeout: 200 * time.Millisecond})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if ExitCode(err) == 0 {
		t.Fatalf("timeout exited 0: %v", err)
	}
}

func TestLlmsTxtHonorsTLSFlags(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("CIRCLE_API_TOKEN", "should-not-be-sent")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("public llms.txt request carried credentials")
		}
		_, _ = io.WriteString(w, llmsTxtFixture)
	}))
	t.Cleanup(srv.Close)
	cert := srv.Certificate()
	if cert == nil {
		t.Fatal("tls test server has no certificate")
	}
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := llmsTxtSourceURL
	llmsTxtSourceURL = srv.URL
	t.Cleanup(func() { llmsTxtSourceURL = prev })

	flags := &rootFlags{timeout: 5 * time.Second, caCert: caPath, tlsServerName: "example.com"}
	got, err := fetchLlmsTxt(context.Background(), flags)
	if err != nil {
		t.Fatalf("trusted fetch: %v", err)
	}
	if got != llmsTxtFixture {
		t.Fatalf("body = %q", got)
	}

	flags.tlsServerName = "wrong.example"
	if _, err := fetchLlmsTxt(context.Background(), flags); err == nil {
		t.Fatal("expected TLS server name mismatch")
	}

	missing := &rootFlags{timeout: time.Second, caCert: filepath.Join(t.TempDir(), "missing.pem")}
	_, err = fetchLlmsTxt(context.Background(), missing)
	if ExitCode(err) != 10 {
		t.Fatalf("missing CA ExitCode = %d, want 10; err = %v", ExitCode(err), err)
	}

	hc, err := llmsTxtHTTPClient(&rootFlags{timeout: time.Second, tlsServerName: "docs.example"})
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := hc.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.ServerName != "docs.example" {
		t.Fatalf("tls server name not applied: %#v", hc.Transport)
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("plain client skipped certificate verification")
	}
}

func TestLlmsTxtJSONRoundTrip(t *testing.T) {
	result := parseLlmsTxt(llmsTxtFixture, "https://api.circle.so/llms.txt")
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var roundtrip llmsTxtResult
	if err := json.Unmarshal(b, &roundtrip); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if roundtrip.Title != result.Title {
		t.Errorf("title: got %q, want %q", roundtrip.Title, result.Title)
	}
	if len(roundtrip.Entries) != len(result.Entries) {
		t.Errorf("entries count: got %d, want %d", len(roundtrip.Entries), len(result.Entries))
	}
}

// llmsTxtTerminal forces the human-output branch. A bytes.Buffer is not a
// terminal, so wantsHumanTable would otherwise select JSON.
type llmsTxtTerminal struct{ bytes.Buffer }

func (*llmsTxtTerminal) TerminalOverride() bool { return true }

func TestNovelLlmsTxtCommandOutput(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, llmsTxtFixture)
	}))
	t.Cleanup(srv.Close)
	prev := llmsTxtSourceURL
	llmsTxtSourceURL = srv.URL
	t.Cleanup(func() { llmsTxtSourceURL = prev })

	t.Run("human output", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"llms-txt"})
		out := &llmsTxtTerminal{}
		cmd.SetOut(out)
		cmd.SetErr(out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("llms-txt error = %v", err)
		}
		if out.String() != llmsTxtFixture {
			t.Fatalf("human output =\n%q\nwant fixture\n%q", out.String(), llmsTxtFixture)
		}
	})

	t.Run("pipe defaults to json", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"llms-txt"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("llms-txt error = %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("json.Unmarshal error = %v; output = %q", err, out.String())
		}
		if got["title"] != "Circle Developers" {
			t.Errorf("json title = %q", got["title"])
		}
		if got["content"] != llmsTxtFixture {
			t.Errorf("json content is not the fixture")
		}
	})

	t.Run("json output", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"llms-txt", "--json"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("llms-txt --json error = %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("json.Unmarshal error = %v; output = %q", err, out.String())
		}
		if got["title"] != "Circle Developers" {
			t.Errorf("json title = %q", got["title"])
		}
		entries, ok := got["entries"].([]any)
		if !ok || len(entries) == 0 {
			t.Errorf("json entries empty or missing; got = %+v", got["entries"])
		}
	})
}

func TestNovelLlmsTxtDryRun(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"llms-txt", "--dry-run", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("llms-txt --dry-run error = %v", err)
	}
	output := out.String()
	if !strings.Contains(output, "dry_run") {
		t.Errorf("dry-run output missing 'dry_run'; got: %q", output)
	}
}

func TestParseLlmsTxtEmptyContent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"empty", ""},
		{"whitespace only", "   \n\n\t\n"},
		{"no entries", "# Title\n\n## Section\n\nSome prose without links.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := parseLlmsTxt(tc.content, "https://api.circle.so/llms.txt")
			if result.SourceURL == "" {
				t.Errorf("source_url empty")
			}
			if result.Entries == nil {
				t.Errorf("entries nil, want empty slice")
			}
			if fmt.Sprintf("%v", result.Entries) == "[]" && len(result.Entries) != 0 {
				t.Errorf("entries not empty")
			}
		})
	}
}
