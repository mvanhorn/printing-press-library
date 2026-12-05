// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written MCP helpers for RubyGems.org quirks.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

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
)

// sharedMCPLimiter returns the one limiter every MCP API call paces against,
// so a burst of tool calls stays within RubyGems.org's request budget.
func sharedMCPLimiter() *cliutil.AdaptiveLimiter {
	sharedLimiterOnce.Do(func() { sharedLimiter = client.NewRateLimiter(defaultMCPRateLimit) })
	return sharedLimiter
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
