// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written MCP helpers for RubyGems.org quirks.

package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cli"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/mcp/bound"
)

var (
	sharedLimiterOnce sync.Once
	sharedLimiter     *cliutil.AdaptiveLimiter

	sharedPacerMu     sync.Mutex
	sharedPacerServer *mcpPacerServer
)

// sharedMCPLimiter returns the one limiter every MCP API call and mirrored CLI
// child process paces against, so concurrent tool calls stay within
// RubyGems.org's request budget.
func sharedMCPLimiter() *cliutil.AdaptiveLimiter {
	sharedLimiterOnce.Do(func() { sharedLimiter = client.NewRateLimiter(defaultMCPRateLimit) })
	return sharedLimiter
}

// mcpPacerServer exposes an AdaptiveLimiter over an ephemeral loopback HTTP
// listener so child CLI processes spawned by cobratree share the exact same
// rate-limit bucket as in-process typed MCP tools.
type mcpPacerServer struct {
	listener net.Listener
	server   *http.Server
	url      string
	token    string
	limiter  *cliutil.AdaptiveLimiter
}

func startMCPPacerServer(limiter *cliutil.AdaptiveLimiter) (*mcpPacerServer, error) {
	if limiter == nil {
		return nil, fmt.Errorf("shared MCP rate limiter is nil")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generating MCP pacer token: %w", err)
	}
	token := hex.EncodeToString(raw[:])
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening for MCP pacer: %w", err)
	}
	p := &mcpPacerServer{
		listener: ln,
		url:      "http://" + ln.Addr().String(),
		token:    token,
		limiter:  limiter,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/wait", p.handleWait)
	mux.HandleFunc("/success", p.handleSuccess)
	mux.HandleFunc("/rate-limit", p.handleRateLimit)
	mux.HandleFunc("/headers", p.handleHeaders)
	p.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = p.server.Serve(ln) }()
	return p, nil
}

func (p *mcpPacerServer) URL() string   { return p.url }
func (p *mcpPacerServer) Token() string { return p.token }

func (p *mcpPacerServer) Close() error {
	if p == nil || p.server == nil {
		return nil
	}
	return p.server.Close()
}

func (p *mcpPacerServer) authorize(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, prefix) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	got := auth[len(prefix):]
	if subtle.ConstantTimeCompare([]byte(got), []byte(p.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func (p *mcpPacerServer) writeRateHeader(w http.ResponseWriter) {
	if rate := p.limiter.Rate(); rate > 0 {
		w.Header().Set("X-Rate-Limit", strconv.FormatFloat(rate, 'f', -1, 64))
	}
}

func (p *mcpPacerServer) handleWait(w http.ResponseWriter, r *http.Request) {
	if !p.authorize(w, r) {
		return
	}
	if err := p.limiter.Wait(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	p.writeRateHeader(w)
	w.WriteHeader(http.StatusNoContent)
}

func (p *mcpPacerServer) handleSuccess(w http.ResponseWriter, r *http.Request) {
	if !p.authorize(w, r) {
		return
	}
	p.limiter.OnSuccess()
	p.writeRateHeader(w)
	w.WriteHeader(http.StatusNoContent)
}

func (p *mcpPacerServer) handleRateLimit(w http.ResponseWriter, r *http.Request) {
	if !p.authorize(w, r) {
		return
	}
	p.limiter.OnRateLimit()
	p.writeRateHeader(w)
	w.WriteHeader(http.StatusNoContent)
}

func (p *mcpPacerServer) handleHeaders(w http.ResponseWriter, r *http.Request) {
	if !p.authorize(w, r) {
		return
	}
	q := r.URL.Query()
	remaining, err1 := strconv.Atoi(q.Get("remaining"))
	resetUnix, err2 := strconv.ParseInt(q.Get("reset_unix"), 10, 64)
	if err1 == nil && err2 == nil && resetUnix > 0 {
		p.limiter.ObserveHeaders(remaining, time.Unix(resetUnix, 0))
	}
	p.writeRateHeader(w)
	w.WriteHeader(http.StatusNoContent)
}

// mcpChildPacerEnv lazily starts the shared loopback pacer for the MCP server's
// limiter and returns the environment variables that bind child CLI processes
// to it.
func mcpChildPacerEnv() ([]string, error) {
	sharedPacerMu.Lock()
	defer sharedPacerMu.Unlock()
	if sharedPacerServer == nil {
		srv, err := startMCPPacerServer(sharedMCPLimiter())
		if err != nil {
			return nil, err
		}
		sharedPacerServer = srv
	}
	return []string{
		client.MCPPacerURLEnvVar + "=" + sharedPacerServer.URL(),
		client.MCPPacerTokenEnvVar + "=" + sharedPacerServer.Token(),
	}, nil
}

// unknownVersionBody matches RubyGems' HTTP 200 answer for a gem that does not
// exist: {"version":"unknown"}. No published gem has the version "unknown".
var unknownVersionBody = regexp.MustCompile(`"version"\s*:\s*"unknown"`)

// withUnknownGemNotFound turns that sentinel body into a not-found tool error,
// matching the CLI's 'versions latest' exit 3.
func withUnknownGemNotFound(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		res, err := next(ctx, req)
		if err != nil || res == nil || res.IsError {
			return res, err
		}
		for _, content := range res.Content {
			if text, ok := content.(mcplib.TextContent); ok && unknownVersionBody.MatchString(text.Text) {
				gem, _ := req.GetArguments()["gem"].(string)
				return mcpToolError("not found: gem " + `"` + gem + `"` + " does not exist on RubyGems.org (HTTP 404 equivalent; the API reported version \"unknown\")"), nil
			}
		}
		return res, nil
	}
}

// gemsSearchHandler serves gems_search with a numeric page plus an offset into
// that page. search.json returns a bare array with no continuation token, and
// a page with long entries can exceed the MCP byte budget; offset lets an
// agent read the entries a truncated response left out.
func gemsSearchHandler(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
	args := req.GetArguments()
	if err := rejectUndeclaredMCPArgs(args, map[string]bool{"query": true, "page": true, "offset": true}, nil); err != nil {
		return mcpToolError(err.Error()), nil
	}
	query, _ := args["query"].(string)
	if strings.TrimSpace(query) == "" {
		return mcpToolError("query is required"), nil
	}
	page, err := mcpWholeNumber(args, "page", 1)
	if err != nil {
		return mcpToolError(err.Error()), nil
	}
	offset, err := mcpWholeNumber(args, "offset", 0)
	if err != nil {
		return mcpToolError(err.Error()), nil
	}
	if page < 1 {
		return mcpToolError("page must be at least 1"), nil
	}
	c, platformSession, err := newMCPClient(ctx)
	if err != nil {
		return mcpToolError(err.Error()), nil
	}
	if platformSession != nil {
		defer platformSession.ZeroCredentials()
	}
	if err := cli.AdoptMCPOutputSemantics(platformSession, args); err != nil {
		return mcpToolError(err.Error()), nil
	}
	data, err := c.Get(ctx, "/api/v1/search.json", map[string]string{"query": query, "page": strconv.Itoa(page)})
	if err != nil {
		return mcpToolError(err.Error()), nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return mcpToolError("decoding search results: " + err.Error()), nil
	}
	if offset > len(items) {
		offset = len(items)
	}
	rest := items[offset:]
	for i, item := range rest {
		rest[i] = compactOversizedGem(item)
	}
	sliced, err := json.Marshal(rest)
	if err != nil {
		return mcpToolError(err.Error()), nil
	}
	return mcpToolResultTextWithPlatform("GET", sliced, true, platformSession), nil
}

// maxSearchEntryBytes keeps every single entry well inside the MCP output
// budget, so a truncated page always returns at least one entry and offset
// always advances.
const maxSearchEntryBytes = bound.MaxBytes / 4

// compactOversizedGem replaces an entry too large to fit on its own with its
// identifying fields and a marker; gems_get returns the full record.
func compactOversizedGem(item json.RawMessage) json.RawMessage {
	if len(item) <= maxSearchEntryBytes {
		return item
	}
	var full map[string]json.RawMessage
	if json.Unmarshal(item, &full) != nil {
		return item
	}
	compact := map[string]any{
		"_pp_compacted": "entry exceeded the MCP size budget; call gems_get with this name for the full record",
	}
	for _, key := range []string{"name", "version", "downloads", "version_downloads", "licenses", "project_uri", "homepage_uri", "source_code_uri"} {
		if v, ok := full[key]; ok && len(v) <= 2048 {
			compact[key] = v
		}
	}
	out, err := json.Marshal(compact)
	if err != nil {
		return item
	}
	return out
}

// mcpWholeNumber reads an optional non-negative integer argument.
func mcpWholeNumber(args map[string]any, name string, fallback int) (int, error) {
	v, ok := args[name]
	if !ok || v == nil {
		return fallback, nil
	}
	f, ok := v.(float64)
	if !ok || f < 0 || f != float64(int(f)) {
		return 0, fmt.Errorf("%s must be a non-negative whole number", name)
	}
	return int(f), nil
}
