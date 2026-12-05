// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/client"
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
		return mcplib.NewToolResultText(string(out)), nil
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
	rate := 0.0
	public := strings.Contains(strings.ToLower(base), "api.languagetool.org")
	if public {
		rate = lt.FreeTierRequestsPerMinute
	}
	c := lt.NewClient(base, 60*time.Second, rate)
	if gen.HTTPClient != nil {
		c.HTTP = gen.HTTPClient
	}
	c.Headers = cfg.Headers
	if public {
		c.Bytes = lt.NewByteWindow(lt.FreeTierBytesPerMinute, time.Minute)
	}
	return c, nil
}
