// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil/testenv"
)

// TestAnalyzeServerErrorIsAPIError: a 5xx from /v1/analyze (the live
// "Failed to process content" answer) exits 5 with a JSON error envelope.
func TestAnalyzeServerErrorIsAPIError(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"Failed to process content"}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("CAPTUREKIT_BASE_URL", srv.URL)
	t.Setenv("CAPTUREKIT_API_KEY", "test-key-not-real")
	stdout, stderr, err := runCK(t, "analyze", "--url", "https://capturekit.dev", "--json")
	if code := exitCode(err); code != 5 {
		t.Fatalf("exit code = %d, want 5 (API error); err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}
	var env map[string]any
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &env); jerr != nil {
		t.Fatalf("--json error output is not JSON: %v\n%s", jerr, stdout)
	}
	if env["code"] != float64(5) || !strings.Contains(env["error"].(string), "HTTP 500") {
		t.Fatalf("unexpected error envelope: %v", env)
	}
}
