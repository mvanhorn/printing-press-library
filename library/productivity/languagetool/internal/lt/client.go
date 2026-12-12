// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Package lt holds the hand-written LanguageTool logic: a form-encoded HTTP
// client, request chunking under the free-tier size limit, Markdown
// annotation, match filtering, suggestion application, CI report rendering,
// free-tier budgeting, git diff hunk parsing and the local history store.
package lt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil"
)

// DefaultBaseURL is the keyless free public LanguageTool API.
const DefaultBaseURL = "https://api.languagetool.org/v2"

// Client talks to a LanguageTool /v2 server with form-encoded POSTs.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Limiter *cliutil.AdaptiveLimiter
	// Bytes caps request bytes per minute (set for the public API).
	Bytes     *ByteWindow
	UserAgent string
	// Headers are static request headers from config (Content-Type and
	// User-Agent set by the client take precedence).
	Headers map[string]string
	// MaxRetries is the number of 429 retries before a RateLimitError.
	MaxRetries int
}

// NewClient builds a client paced at perMinute requests per minute.
// perMinute <= 0 disables pacing (useful for self-hosted servers).
func NewClient(baseURL string, timeout time.Duration, perMinute float64) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultBaseURL
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	var lim *cliutil.AdaptiveLimiter
	if perMinute > 0 {
		lim = cliutil.NewAdaptiveLimiter(perMinute / 60.0)
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTP:       &http.Client{Timeout: timeout},
		Limiter:    lim,
		UserAgent:  "languagetool-pp-cli",
		MaxRetries: 3,
	}
}

// CheckParams are the optional /check form fields this CLI supports.
type CheckParams struct {
	Language           string
	MotherTongue       string
	PreferredVariants  string
	EnabledRules       string
	DisabledRules      string
	EnabledCategories  string
	DisabledCategories string
	EnabledOnly        bool
	Level              string
}

// Form renders the params plus either text or data into form values.
func (p CheckParams) Form(text, data string) url.Values {
	v := url.Values{}
	lang := strings.TrimSpace(p.Language)
	if lang == "" {
		lang = "auto"
	}
	v.Set("language", lang)
	if data != "" {
		v.Set("data", data)
	} else {
		v.Set("text", text)
	}
	set := func(k, val string) {
		if strings.TrimSpace(val) != "" {
			v.Set(k, strings.TrimSpace(val))
		}
	}
	set("motherTongue", p.MotherTongue)
	set("preferredVariants", p.PreferredVariants)
	set("enabledRules", p.EnabledRules)
	set("disabledRules", p.DisabledRules)
	set("enabledCategories", p.EnabledCategories)
	set("disabledCategories", p.DisabledCategories)
	set("level", p.Level)
	if p.EnabledOnly {
		v.Set("enabledOnly", "true")
	}
	return v
}

// Check sends one /check request.
func (c *Client) Check(ctx context.Context, text, data string, p CheckParams) (*CheckResponse, error) {
	raw, err := c.do(ctx, http.MethodPost, "/check", p.Form(text, data))
	if err != nil {
		return nil, err
	}
	var out CheckResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decoding /check response: %w", err)
	}
	return &out, nil
}

// Languages lists the server's supported languages.
func (c *Client) Languages(ctx context.Context) ([]Language, error) {
	raw, err := c.do(ctx, http.MethodGet, "/languages", nil)
	if err != nil {
		return nil, err
	}
	var out []Language
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decoding /languages response: %w", err)
	}
	return out, nil
}

// APIError is a non-2xx, non-429 response.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("LanguageTool returned HTTP %d: %s", e.Status, strings.TrimSpace(e.Body))
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values) ([]byte, error) {
	endpoint := c.BaseURL + path
	var lastRetry time.Duration
	var lastBody string
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		if c.Limiter != nil {
			if err := c.Limiter.Wait(ctx); err != nil {
				return nil, err
			}
		}
		var body io.Reader
		if form != nil {
			encoded := form.Encode()
			if err := c.Bytes.Wait(ctx, len(encoded)); err != nil {
				return nil, err
			}
			body = strings.NewReader(encoded)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
		if err != nil {
			return nil, err
		}
		for k, v := range c.Headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.UserAgent)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			// Retry transient transport failures (e.g. a self-hosted server
			// restarting) within the same attempt budget.
			var ne net.Error
			if ctx.Err() == nil && attempt < c.MaxRetries && (errors.As(err, &ne) && ne.Timeout() || isConnRefused(err)) {
				if werr := sleepCtx(ctx, cliutil.Backoff(attempt)); werr != nil {
					return nil, werr
				}
				continue
			}
			return nil, fmt.Errorf("%s %s: %w", method, path, err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			if c.Limiter != nil {
				c.Limiter.OnRateLimit()
			}
			lastRetry = cliutil.RetryAfter(resp)
			lastBody = truncate(string(raw), 300)
			if attempt == c.MaxRetries {
				break
			}
			wait := lastRetry
			if wait <= 0 {
				wait = cliutil.Backoff(attempt)
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		if (resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout) && attempt < c.MaxRetries {
			if werr := sleepCtx(ctx, cliutil.Backoff(attempt)); werr != nil {
				return nil, werr
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, &APIError{Status: resp.StatusCode, Body: truncate(string(raw), 500)}
		}
		if c.Limiter != nil {
			c.Limiter.OnSuccess()
		}
		return raw, nil
	}
	return nil, &cliutil.RateLimitError{URL: endpoint, RetryAfter: lastRetry, Body: lastBody}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func isConnRefused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}
