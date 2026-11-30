// Copyright 2026 Ricardo Batista and contributors. Licensed under Apache-2.0. See LICENSE.
// PATCH(meta-ai-endpoint-is-hand-wired-until-the-spec-lists-it): tests for the hand-written meta-ai command.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/cloro/internal/cliutil/testenv"
)

// metaAiFixture is a live cloro Meta AI answer (2026-11-30, US, include.markdown),
// trimmed to two sources, two citation pills and the first lines of text and markdown.
const metaAiFixture = `{
 "success": true,
 "result": {
  "text": "It depends on what kind of \"small agency\" you mean — there's no single winner, but there is a clear split:\nHubSpot is the most-used overall, especially for small marketing / creative agencies. GoHighLevel is the most-discussed / most-used among digital marketing agencies specifically.",
  "sources": [
   {
    "label": "Best CRM for Small Marketing Agencies (2026) | Gilzor",
    "url": "https://www.gilzor.com/insights/best-crm-for-agencies",
    "position": 1
   },
   {
    "label": "Best CRM for Agencies 2026 - Client Management Compared",
    "url": "https://leadspark.questo.media/articles/best-crm-for-agencies-2026",
    "position": 2
   }
  ],
  "citationPills": [
   {
    "label": "Best CRM for Agencies 2026 - Client Management Compared",
    "citationPillId": 1,
    "url": "https://leadspark.questo.media/articles/best-crm-for-agencies-2026",
    "domain": "leadspark.questo.media",
    "position": 2
   },
   {
    "label": "Best CRM for Small Marketing Agencies (2026) | Gilzor",
    "citationPillId": 1,
    "url": "https://www.gilzor.com/insights/best-crm-for-agencies",
    "domain": "gilzor.com",
    "position": 1
   }
  ],
  "markdown": "It depends on what kind of \"small agency\" you mean — there's no single winner, but there is a clear split:\n\n**HubSpot is the most-used overall**, especially for small marketing / creative agencies. GoHighLevel is the most-discussed / most-used among *digital marketing* agencies specifically."
 }
}`

// TestMetaAiSendsBodyToEndpoint checks the path and the request body,
// and that the response reaches the JSON output.
func TestMetaAiSendsBodyToEndpoint(t *testing.T) {
	testenv.Isolate(t)
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.Method + " " + r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, metaAiFixture)
	}))
	defer srv.Close()
	t.Setenv("CLORO_BASE_URL", srv.URL)
	t.Setenv("CLORO_API_KEY", "test-key")

	cmd := RootCmd()
	cmd.SetArgs([]string{"meta-ai", "--prompt", "which crm do small agencies use most",
		"--country", "US", "--state", "CA", "--include-markdown", "--json"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("meta-ai error = %v\nstderr: %s", err, errOut.String())
	}

	if gotPath != "POST /v1/monitor/meta-ai" {
		t.Fatalf("request = %q, want POST /v1/monitor/meta-ai", gotPath)
	}
	if gotBody["prompt"] != "which crm do small agencies use most" || gotBody["country"] != "US" || gotBody["state"] != "CA" {
		t.Errorf("body = %v", gotBody)
	}
	include, _ := gotBody["include"].(map[string]any)
	if include["markdown"] != true {
		t.Errorf("include = %v, want markdown=true", include)
	}
	if _, ok := include["html"]; ok {
		t.Errorf("include = %v, html must not be sent when the flag is not set", include)
	}
	for _, want := range []string{"citationPills", "leadspark.questo.media", "HubSpot"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output does not contain %q:\n%s", want, out.String())
		}
	}
}

func TestMetaAiRequiresPrompt(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("CLORO_API_KEY", "test-key")
	cmd := RootCmd()
	cmd.SetArgs([]string{"meta-ai", "--country", "US", "--json"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "prompt") {
		t.Fatalf("err = %v, want a missing --prompt error", err)
	}
}

// TestCitedReadsMetaAiSources checks that cited runs Meta AI only when
// --engines names it, and reads its sources.
func TestCitedReadsMetaAiSources(t *testing.T) {
	if strings.Contains(citedDefaultEngines, "meta-ai") {
		t.Fatalf("default engines = %q, Meta AI must be opt-in", citedDefaultEngines)
	}
	engines, err := parseCitedEngines("meta-ai")
	if err != nil {
		t.Fatal(err)
	}
	if len(engines) != 1 || engines[0].Path != "/v1/monitor/meta-ai" {
		t.Fatalf("engines = %+v", engines)
	}
	sources, err := engines[0].Sources(json.RawMessage(metaAiFixture))
	if err != nil {
		t.Fatal(err)
	}
	res := matchCited("meta-ai", sources, "leadspark.questo.media")
	if !res.Cited || res.Sources != 2 || len(res.Positions) != 1 || res.Positions[0] != 2 {
		t.Fatalf("res = %+v, want cited at position 2 of 2 sources", res)
	}
}
