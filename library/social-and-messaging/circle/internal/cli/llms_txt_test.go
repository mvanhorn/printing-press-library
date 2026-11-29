// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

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

// llmsTxtRoundTripTransport is a minimal http.RoundTripper for unit tests that
// serves a fixture body for any request to llmsTxtSourceURL.
type llmsTxtRoundTripTransport struct {
	body   string
	status int
	calls  int
}

func (t *llmsTxtRoundTripTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.calls++
	status := t.status
	if status == 0 {
		status = http.StatusOK
	}
	body := io.NopCloser(strings.NewReader(t.body))
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"text/plain"}},
		Body:       body,
		Request:    req,
	}, nil
}

func TestFetchLlmsTxt(t *testing.T) {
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
			tr := &llmsTxtRoundTripTransport{body: tc.body, status: tc.status}
			old := http.DefaultTransport
			http.DefaultTransport = tr
			defer func() { http.DefaultTransport = old }()

			got, err := fetchLlmsTxt(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.body {
				t.Errorf("body mismatch: got %q, want %q", got, tc.body)
			}
			if tr.calls != 1 {
				t.Errorf("expected 1 HTTP call, got %d", tr.calls)
			}
		})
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

func TestNovelLlmsTxtCommandOutput(t *testing.T) {
	testenv.Isolate(t)
	// Inject a fixture transport so the command doesn't dial the real network.
	tr := &llmsTxtRoundTripTransport{body: llmsTxtFixture, status: http.StatusOK}
	old := http.DefaultTransport
	http.DefaultTransport = tr
	defer func() { http.DefaultTransport = old }()

	t.Run("human output", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"llms-txt"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("llms-txt error = %v", err)
		}
		if !strings.Contains(out.String(), "Circle Developers") {
			t.Errorf("output missing title; got: %q", out.String())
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
