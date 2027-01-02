// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Cross-process pacing bridge so CLI children spawned by rubygems-pp-mcp share
// the parent MCP server's single rate limiter alongside typed MCP tools.

package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MCPPacerURLEnvVar points a child CLI spawned by rubygems-pp-mcp at the
	// parent server's loopback pacing endpoint (http://127.0.0.1:<port>).
	MCPPacerURLEnvVar = "RUBYGEMS_MCP_PACER_URL"
	// MCPPacerTokenEnvVar carries the per-server bearer token for the loopback
	// pacing endpoint.
	MCPPacerTokenEnvVar = "RUBYGEMS_MCP_PACER_TOKEN"
)

type remotePacer struct {
	baseURL    string
	token      string
	httpClient *http.Client
	configErr  error

	mu       sync.Mutex
	lastRate float64
}

func newRemotePacerFromEnv() *remotePacer {
	rawURL := strings.TrimSpace(os.Getenv(MCPPacerURLEnvVar))
	token := strings.TrimSpace(os.Getenv(MCPPacerTokenEnvVar))
	if rawURL == "" {
		return nil
	}
	return newRemotePacer(rawURL, token)
}

func newRemotePacer(rawURL, token string) *remotePacer {
	baseURL, err := validateLoopbackPacerURL(rawURL)
	if err != nil {
		return &remotePacer{configErr: err}
	}
	if strings.TrimSpace(token) == "" {
		return &remotePacer{configErr: fmt.Errorf("%s is set without %s", MCPPacerURLEnvVar, MCPPacerTokenEnvVar)}
	}
	tr := &http.Transport{
		Proxy:               nil,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     30 * time.Second,
	}
	return &remotePacer{
		baseURL:    baseURL,
		token:      token,
		httpClient: &http.Client{Transport: tr},
	}
}

func validateLoopbackPacerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("invalid %s: %w", MCPPacerURLEnvVar, err)
	}
	if u.Scheme != "http" {
		return "", fmt.Errorf("invalid %s: scheme must be http", MCPPacerURLEnvVar)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid %s: unexpected userinfo, query, or fragment", MCPPacerURLEnvVar)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("invalid %s: unexpected path %q", MCPPacerURLEnvVar, u.Path)
	}
	if u.Port() == "" {
		return "", fmt.Errorf("invalid %s: port is required", MCPPacerURLEnvVar)
	}
	addr, err := netip.ParseAddr(u.Hostname())
	if err != nil || !addr.IsLoopback() {
		return "", fmt.Errorf("invalid %s: host must be a loopback IP", MCPPacerURLEnvVar)
	}
	return "http://" + u.Host, nil
}

func (p *remotePacer) Wait(ctx context.Context) error {
	if p == nil {
		return nil
	}
	if p.configErr != nil {
		return fmt.Errorf("shared MCP rate limiter configuration error: %w", p.configErr)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/wait", nil)
	if err != nil {
		return fmt.Errorf("shared MCP rate limiter request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	resp, err := p.httpClient.Do(req) // #nosec G107 -- URL validated as loopback-only in validateLoopbackPacerURL.
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("shared MCP rate limiter unavailable: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	p.recordRateHeader(resp.Header)
	if resp.StatusCode != http.StatusNoContent {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("shared MCP rate limiter rejected wait with HTTP %d", resp.StatusCode)
	}
	return nil
}

func (p *remotePacer) OnSuccess() {
	p.signal("/success")
}

func (p *remotePacer) OnRateLimit() {
	p.signal("/rate-limit")
}

func (p *remotePacer) ObserveHeaders(remaining int, resetAt time.Time) {
	if p == nil || p.configErr != nil || resetAt.IsZero() {
		return
	}
	q := url.Values{}
	q.Set("remaining", strconv.Itoa(remaining))
	q.Set("reset_unix", strconv.FormatInt(resetAt.Unix(), 10))
	p.signal("/headers?" + q.Encode())
}

func (p *remotePacer) signal(path string) {
	if p == nil || p.configErr != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+path, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	resp, err := p.httpClient.Do(req) // #nosec G107 -- URL validated as loopback-only in validateLoopbackPacerURL.
	if err != nil {
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	p.recordRateHeader(resp.Header)
}

func (p *remotePacer) recordRateHeader(h http.Header) {
	if h == nil {
		return
	}
	raw := strings.TrimSpace(h.Get("X-Rate-Limit"))
	if raw == "" {
		return
	}
	if rate, err := strconv.ParseFloat(raw, 64); err == nil && rate > 0 {
		p.mu.Lock()
		p.lastRate = rate
		p.mu.Unlock()
	}
}

func (p *remotePacer) Rate() float64 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastRate
}

func (c *Client) waitRateLimiter(ctx context.Context) error {
	if c == nil {
		return nil
	}
	if c.remotePacer != nil {
		return c.remotePacer.Wait(ctx)
	}
	return c.limiter.Wait(ctx)
}

func (c *Client) observeRateLimitHeaders(remaining int, resetAt time.Time) {
	if c == nil {
		return
	}
	if c.remotePacer != nil {
		c.remotePacer.ObserveHeaders(remaining, resetAt)
		return
	}
	c.limiter.ObserveHeaders(remaining, resetAt)
}

func (c *Client) onRateLimitSuccess() {
	if c == nil {
		return
	}
	if c.remotePacer != nil {
		c.remotePacer.OnSuccess()
		return
	}
	c.limiter.OnSuccess()
}

func (c *Client) onRateLimited() {
	if c == nil {
		return
	}
	if c.remotePacer != nil {
		c.remotePacer.OnRateLimit()
		return
	}
	c.limiter.OnRateLimit()
}

func (c *Client) effectiveRateLimit() float64 {
	if c == nil {
		return 0
	}
	if c.remotePacer != nil {
		if rate := c.remotePacer.Rate(); rate > 0 {
			return rate
		}
	}
	return c.limiter.Rate()
}

// Keep errors import used if needed by future extensions.
var _ = errors.New
