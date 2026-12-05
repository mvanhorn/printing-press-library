// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/config"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/mcp/cobratree"
)

func TestWithUnknownGemNotFound(t *testing.T) {
	body := func(text string) func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		return func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
			return mcplib.NewToolResultText(text), nil
		}
	}
	res, _ := withUnknownGemNotFound(body(`{"version": "unknown"}`))(context.Background(), mcplib.CallToolRequest{})
	if res == nil || !res.IsError {
		t.Fatalf("unknown gem should be a tool error: %+v", res)
	}
	res, _ = withUnknownGemNotFound(body(`{"version":"3.2.0"}`))(context.Background(), mcplib.CallToolRequest{})
	if res == nil || res.IsError {
		t.Fatalf("real version should pass through: %+v", res)
	}
	if sharedMCPLimiter() != sharedMCPLimiter() {
		t.Fatal("MCP calls must share one limiter")
	}
}

func TestMCPWholeNumber(t *testing.T) {
	if n, err := mcpWholeNumber(map[string]any{}, "offset", 0); err != nil || n != 0 {
		t.Fatalf("default = %d, %v", n, err)
	}
	if n, err := mcpWholeNumber(map[string]any{"offset": float64(12)}, "offset", 0); err != nil || n != 12 {
		t.Fatalf("12 = %d, %v", n, err)
	}
	for _, bad := range []any{float64(-1), 1.5, "3"} {
		if _, err := mcpWholeNumber(map[string]any{"offset": bad}, "offset", 0); err == nil {
			t.Fatalf("%v should be rejected", bad)
		}
	}
}

func TestCompactOversizedGem(t *testing.T) {
	small := json.RawMessage(`{"name":"rack","version":"3.2.0"}`)
	if string(compactOversizedGem(small)) != string(small) {
		t.Fatal("small entry should pass through")
	}
	big, _ := json.Marshal(map[string]any{"name": "huge", "version": "1.0", "info": strings.Repeat("x", maxSearchEntryBytes*2)})
	out := compactOversizedGem(big)
	if len(out) > maxSearchEntryBytes || !strings.Contains(string(out), `"huge"`) || !strings.Contains(string(out), "_pp_compacted") {
		t.Fatalf("oversized entry not compacted: %.200s", out)
	}
}

func TestSharedMCPPacerCoordinatesTypedAndChildClients(t *testing.T) {
	lim := client.NewRateLimiter(10) // 100ms between requests across ALL callers
	pacer, err := startMCPPacerServer(lim)
	if err != nil {
		t.Fatalf("startMCPPacerServer: %v", err)
	}
	defer func() { _ = pacer.Close() }()

	// Reject unauthenticated wait requests.
	req, _ := http.NewRequest(http.MethodPost, pacer.URL()+"/wait", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("unauth wait request failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing bearer token, got %d", resp.StatusCode)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	// Build two child-style clients bound to the parent MCP pacer via env vars,
	// plus one in-process MCP client sharing lim directly.
	t.Setenv(client.MCPPacerURLEnvVar, pacer.URL())
	t.Setenv(client.MCPPacerTokenEnvVar, pacer.Token())
	child1 := client.New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 100)
	child1.NoCache = true
	child2 := client.New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 100)
	child2.NoCache = true
	inProc := client.New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 100)
	inProc.ShareLimiter(lim)
	inProc.NoCache = true

	// 3 concurrent clients * 2 requests each = 6 requests total.
	// At 10 req/s (100ms interval), 6 requests require >= 5 intervals (~500ms).
	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for _, c := range []*client.Client{child1, child2, inProc} {
		wg.Add(1)
		go func(cl *client.Client) {
			defer wg.Done()
			for i := 0; i < 2; i++ {
				if _, gerr := cl.Get(context.Background(), "/api/v1/gems/rack.json", nil); gerr != nil {
					errs <- gerr
				}
			}
		}(c)
	}
	wg.Wait()
	close(errs)
	for gerr := range errs {
		t.Fatalf("coordinated request failed: %v", gerr)
	}
	elapsed := time.Since(start)
	if elapsed < 420*time.Millisecond {
		t.Fatalf("6 concurrent requests finished in %v, expected >= 420ms under shared 10 req/s limiter", elapsed)
	}

	// Context cancellation during Wait must abort promptly.
	slowLim := client.NewRateLimiter(1) // 1s interval
	slowPacer, err := startMCPPacerServer(slowLim)
	if err != nil {
		t.Fatalf("startMCPPacerServer(slow): %v", err)
	}
	defer func() { _ = slowPacer.Close() }()
	t.Setenv(client.MCPPacerURLEnvVar, slowPacer.URL())
	t.Setenv(client.MCPPacerTokenEnvVar, slowPacer.Token())
	slowChild := client.New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 10)
	slowChild.NoCache = true
	if _, err := slowChild.Get(context.Background(), "/first", nil); err != nil {
		t.Fatalf("first slow request failed: %v", err)
	}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	cancelStart := time.Now()
	if _, err := slowChild.Get(cancelCtx, "/second", nil); err == nil {
		t.Fatal("expected canceled wait to return error")
	}
	if d := time.Since(cancelStart); d > 500*time.Millisecond {
		t.Fatalf("canceled wait took %v, expected prompt abort", d)
	}

	// A 429 observed by a child CLI must halve the parent limiter's rate too.
	rateLimitedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
	}))
	defer rateLimitedServer.Close()
	rlLim := client.NewRateLimiter(4)
	rlPacer, err := startMCPPacerServer(rlLim)
	if err != nil {
		t.Fatalf("startMCPPacerServer(rl): %v", err)
	}
	defer func() { _ = rlPacer.Close() }()
	t.Setenv(client.MCPPacerURLEnvVar, rlPacer.URL())
	t.Setenv(client.MCPPacerTokenEnvVar, rlPacer.Token())
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")
	rlChild := client.New(&config.Config{BaseURL: rateLimitedServer.URL}, 5*time.Second, 10)
	rlChild.NoCache = true
	_, _ = rlChild.Get(context.Background(), "/rl", nil)
	if got := rlLim.Rate(); got >= 4 {
		t.Fatalf("parent limiter rate = %v, want halved below 4 after child 429", got)
	}
}

func TestCobratreeChildReceivesSharedPacerEnv(t *testing.T) {
	envBin, err := exec.LookPath("env")
	if err != nil {
		t.Skip("env binary not available")
	}
	cobratree.SetChildPacerEnvProvider(mcpChildPacerEnv)
	t.Cleanup(func() { cobratree.SetChildPacerEnvProvider(nil) })

	res, err := cobratree.RunCLICommand(context.Background(), envBin, nil)
	if err != nil {
		t.Fatalf("RunCLICommand(env) failed: %v", err)
	}
	if !strings.Contains(res.Stdout, client.MCPPacerURLEnvVar+"=http://127.0.0.1:") {
		t.Fatalf("child env missing %s:\n%s", client.MCPPacerURLEnvVar, res.Stdout)
	}
	if !strings.Contains(res.Stdout, client.MCPPacerTokenEnvVar+"=") {
		t.Fatalf("child env missing %s", client.MCPPacerTokenEnvVar)
	}
}
