// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/client"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

// ltCheckFormHandler serves the check_create tool through the same
// form-encoded LanguageTool client as the CLI's check command. POST /v2/check
// only accepts application/x-www-form-urlencoded, so the generated JSON-body
// handler returned HTTP 400 for every call.
func ltCheckFormHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		args := req.GetArguments()
		str := func(k string) string {
			if v, ok := args[k].(string); ok {
				return v
			}
			return ""
		}
		text, data := str("text"), str("data")
		if strings.TrimSpace(text) == "" && strings.TrimSpace(data) == "" {
			return mcpToolError("text or data is required"), nil
		}
		enabledOnly, _ := args["enabledOnly"].(bool)
		params := lt.CheckParams{
			Language:           str("language"),
			MotherTongue:       str("motherTongue"),
			PreferredVariants:  str("preferredVariants"),
			EnabledRules:       str("enabledRules"),
			DisabledRules:      str("disabledRules"),
			EnabledCategories:  str("enabledCategories"),
			DisabledCategories: str("disabledCategories"),
			EnabledOnly:        enabledOnly,
			Level:              str("level"),
		}
		c, err := newLTFormClient()
		if err != nil {
			return mcpToolError(err.Error()), nil
		}
		resp, err := c.Check(ctx, text, data, params)
		if err != nil {
			return mcpToolError(err.Error()), nil
		}
		out, err := json.Marshal(resp)
		if err != nil {
			return mcpToolError(err.Error()), nil
		}
		// /check is a POST but reads nothing it changes, so take the
		// read-only path of the generated bounded-response helper: an
		// oversized result keeps language and a structured, truncated
		// matches array (with _pp_truncated counts) inside the MCP budget
		// instead of collapsing to a text preview.
		return mcpToolResultTextWithPlatform("POST", out, true, nil), nil
	}
}

// newLTFormClient builds the form-encoding client from config, reusing the
// generated client's transport (CA bundle, TLS server name, dial guard) and
// static headers. The public API is paced to its free-tier request and
// byte-per-minute limits; self-hosted servers are not paced.
func newLTFormClient() (*lt.Client, error) {
	cfg, err := newMCPConfig()
	if err != nil {
		return nil, err
	}
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = lt.DefaultBaseURL
		cfg.BaseURL = base
	}
	gen := client.New(cfg, 60*time.Second, 0)
	if tlsErr := gen.TLSConfigError(); tlsErr != nil {
		return nil, fmt.Errorf("tls configuration: %w", tlsErr)
	}
	c := lt.NewClient(base, 60*time.Second, 0)
	if gen.HTTPClient != nil {
		c.HTTP = gen.HTTPClient
	}
	c.Headers = cfg.Headers
	c.Limiter, c.Bytes = sharedLTPacing(base)
	return c, nil
}

// ltPacers holds one request limiter and one byte window per base URL for
// the life of the MCP server process. Each check_create call builds a fresh
// client, so per-client limiters would reset on every call and successive or
// parallel calls would never share the free tier's 20 requests and 75 KB per
// minute.
var ltPacers = struct {
	sync.Mutex
	m map[string]ltPacer
}{m: map[string]ltPacer{}}

type ltPacer struct {
	limiter *cliutil.AdaptiveLimiter
	bytes   *lt.ByteWindow
}

// sharedLTPacing returns the process-wide pacing state for base. Self-hosted
// servers are not paced.
func sharedLTPacing(base string) (*cliutil.AdaptiveLimiter, *lt.ByteWindow) {
	key := strings.TrimRight(strings.ToLower(strings.TrimSpace(base)), "/")
	if !strings.Contains(key, "api.languagetool.org") {
		return nil, nil
	}
	ltPacers.Lock()
	defer ltPacers.Unlock()
	p, ok := ltPacers.m[key]
	if !ok {
		p = ltPacer{
			limiter: cliutil.NewAdaptiveLimiter(lt.FreeTierRequestsPerMinute / 60.0),
			bytes:   lt.NewByteWindow(lt.FreeTierBytesPerMinute, time.Minute),
		}
		ltPacers.m[key] = p
	}
	return p.limiter, p.bytes
}
