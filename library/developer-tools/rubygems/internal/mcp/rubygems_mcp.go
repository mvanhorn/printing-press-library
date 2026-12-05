// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written MCP helpers for RubyGems.org quirks.

package mcp

import (
	"context"
	"regexp"
	"sync"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil"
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
