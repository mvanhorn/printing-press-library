package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/cliutil"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

type capcutConnection struct {
	client   *mcpclient.Client
	server   mcp.Implementation
	protocol string
}

func capcutConnect(ctx context.Context, flags *rootFlags, protected bool) (*capcutConnection, error) {
	base, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	headers := make(map[string]string)
	if protected {
		if base.Config.TokenURL != "" && base.Config.TokenURL != capcutOAuth+"/token" {
			return nil, configErr(errors.New("CapCut MCP requires its official OAuth token endpoint"))
		}
		header, err := base.CapCutAuthorization(ctx)
		if err != nil {
			return nil, authErr(err)
		}
		if header == "" {
			return nil, authErr(errors.New("connect your CapCut account with capcut-pp-cli auth login"))
		}
		headers["Authorization"] = header
	}

	hc := *base.HTTPClient
	rt := hc.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	rate := base.RateLimit()
	hc.Transport = capcutLimitedTransport{next: rt, limiter: cliutil.NewAdaptiveLimiter(rate)}
	hc.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	mc, err := mcpclient.NewStreamableHttpClient(capcutMCP, transport.WithHTTPBasicClient(&hc), transport.WithHTTPHeaders(headers))
	if err != nil {
		return nil, err
	}
	if err := mc.Start(ctx); err != nil {
		return nil, err
	}
	result, err := mc.Initialize(ctx, mcp.InitializeRequest{Params: mcp.InitializeParams{
		ProtocolVersion: "2025-06-18", ClientInfo: mcp.Implementation{Name: "capcut-pp-cli", Version: "0.1.0"},
	}})
	if err != nil {
		_ = mc.Close()
		return nil, capcutMCPError("initialize CapCut MCP", err)
	}
	return &capcutConnection{client: mc, server: result.ServerInfo, protocol: result.ProtocolVersion}, nil
}

type capcutLimitedTransport struct {
	next    http.RoundTripper
	limiter *cliutil.AdaptiveLimiter
}

func (t capcutLimitedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := t.limiter.Wait(r.Context()); err != nil {
		return nil, err
	}
	response, err := t.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	switch {
	case response.StatusCode == http.StatusTooManyRequests:
		t.limiter.OnRateLimit()
		delay := cliutil.RetryAfter(response)
		_ = response.Body.Close()
		return nil, &cliutil.RateLimitError{URL: capcutMCP, RetryAfter: delay}
	case response.StatusCode >= 200 && response.StatusCode < 300:
		t.limiter.OnSuccess()
	}
	return response, nil
}

func (c *capcutConnection) call(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, error) {
	result, err := c.client.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: name, Arguments: arguments}})
	if err != nil {
		return nil, capcutMCPError(name, err)
	}
	if result.Meta != nil && result.Meta.AdditionalFields["mcp/www_authenticate"] != nil {
		return nil, authErr(fmt.Errorf("%s requires CapCut OAuth authorization; run capcut-pp-cli auth login", name))
	}
	if result.IsError {
		for _, content := range result.Content {
			if entry, ok := mcp.AsTextContent(content); ok {
				return nil, fmt.Errorf("%s: %s", name, cliutil.SanitizeErrorBody(entry.Text))
			}
		}
		return nil, fmt.Errorf("%s returned an MCP tool error", name)
	}
	if len(result.RawStructuredContent) != 0 && string(result.RawStructuredContent) != "null" {
		return result.RawStructuredContent, nil
	}
	for _, content := range result.Content {
		if entry, ok := mcp.AsTextContent(content); ok && json.Valid([]byte(entry.Text)) {
			return json.RawMessage(entry.Text), nil
		}
	}
	return nil, fmt.Errorf("%s did not return structured data", name)
}

func capcutMCPError(operation string, err error) error {
	if mcpclient.IsAuthorizationRequiredError(err) || mcpclient.IsOAuthAuthorizationRequiredError(err) {
		return authErr(fmt.Errorf("%s requires CapCut OAuth authorization; run capcut-pp-cli auth login", operation))
	}
	var throttled *cliutil.RateLimitError
	if errors.As(err, &throttled) {
		return rateLimitErr(throttled)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func capcutOSName() string {
	switch runtime.GOOS {
	case "darwin":
		return "mac"
	case "windows", "linux":
		return runtime.GOOS
	default:
		return "unknown"
	}
}

func capcutToolArguments(args map[string]any) map[string]any {
	args["OSName"] = capcutOSName()
	// A standalone CLI does not run inside a ChatGPT or Codex product host.
	args["platform"] = "unknown"
	return args
}

func capcutTemplateID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if char != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", char) {
			return false
		}
	}
	return true
}
