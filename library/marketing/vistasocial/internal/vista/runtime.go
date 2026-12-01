package vista

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
)

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

type RPCError struct {
	Code    int
	Message string
	Status  int
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("Vista Social MCP: %s (code %d)", e.Message, e.Code)
}

type Runtime struct {
	HTTP              *http.Client
	Endpoint          string
	configPath        string
	credentials       *Credentials
	staticToken       bool // test-only injection; NewRuntime refreshes saved credentials
	limiter           *cliutil.AdaptiveLimiter
	id                atomic.Int64
	initOnce          sync.Once
	initErr           error
	mu                sync.Mutex
	session, protocol string
	tools             []Tool
}

func NewRuntime(configPath string) (*Runtime, error) {
	c, err := loadSessionCredentials(configPath)
	if err != nil {
		return nil, err
	}
	return &Runtime{HTTP: tokenClient(&http.Client{Timeout: 30 * time.Second}), Endpoint: MCPURL, configPath: configPath, credentials: c, limiter: cliutil.NewAdaptiveLimiter(2.5)}, nil
}

func (r *Runtime) token(ctx context.Context) (string, error) {
	if r.staticToken && r.credentials != nil {
		return r.credentials.AccessToken, nil
	} // injectable test runtime
	r.mu.Lock()
	sessionID := ""
	if r.credentials != nil {
		sessionID = r.credentials.SessionID
	}
	r.mu.Unlock()
	c, err := refreshCredentialsForSession(ctx, r.configPath, r.HTTP, sessionID)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	r.credentials = c
	r.mu.Unlock()
	return c.AccessToken, nil
}

func (r *Runtime) rpc(ctx context.Context, method string, params any, notification bool) (json.RawMessage, error) {
	token, err := r.token(ctx)
	if err != nil {
		return nil, err
	}
	p := map[string]any{"jsonrpc": "2.0", "method": method}
	var id int64
	if !notification {
		id = r.id.Add(1)
		p["id"] = id
	}
	if params != nil {
		p["params"] = params
	}
	body, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if r.limiter == nil {
		r.limiter = cliutil.NewAdaptiveLimiter(2.5)
	}
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	r.mu.Lock()
	session, protocol := r.session, r.protocol
	r.mu.Unlock()
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	if protocol != "" {
		req.Header.Set("MCP-Protocol-Version", protocol)
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("MCP %s request failed: %w", method, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		r.limiter.OnRateLimit()
		return nil, &cliutil.RateLimitError{URL: r.Endpoint, RetryAfter: cliutil.RetryAfter(res)}
	}
	r.limiter.OnSuccess()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg := http.StatusText(res.StatusCode)
		if res.StatusCode == 401 {
			msg = "OAuth access rejected; run auth login"
		}
		if res.StatusCode == 403 {
			msg = "access denied by workspace plan or role"
		}
		return nil, &RPCError{Code: res.StatusCode, Status: res.StatusCode, Message: msg}
	}
	if s := res.Header.Get("Mcp-Session-Id"); s != "" {
		r.mu.Lock()
		r.session = s
		r.mu.Unlock()
	}
	if notification {
		return nil, nil
	}
	decode := func(b []byte) (json.RawMessage, bool, error) {
		var envelope struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(b, &envelope); err != nil {
			return nil, false, err
		}
		if len(envelope.ID) == 0 {
			return nil, false, nil
		}
		var got int64
		if err := json.Unmarshal(envelope.ID, &got); err != nil || got != id {
			return nil, false, nil
		}
		if envelope.Error != nil {
			return nil, true, &RPCError{Code: envelope.Error.Code, Message: strings.ReplaceAll(envelope.Error.Message, token, "[REDACTED]"), Status: 502}
		}
		if len(envelope.Result) == 0 {
			return nil, true, fmt.Errorf("MCP response has no result")
		}
		return envelope.Result, true, nil
	}
	if strings.Contains(res.Header.Get("Content-Type"), "text/event-stream") {
		// Consume events until this request's result, not until the server closes
		// a potentially long-lived SSE stream.
		scan := bufio.NewScanner(io.LimitReader(res.Body, (8<<20)+1))
		scan.Buffer(make([]byte, 4096), 8<<20)
		var data []string
		for scan.Scan() {
			line := scan.Text()
			if line == "" {
				if len(data) > 0 {
					out, matched, e := decode([]byte(strings.Join(data, "\n")))
					if e != nil {
						return nil, e
					}
					if matched {
						return out, nil
					}
					data = nil
				}
				continue
			}
			if strings.HasPrefix(line, "data:") {
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		if err := scan.Err(); err != nil {
			return nil, err
		}
		if len(data) > 0 {
			out, matched, e := decode([]byte(strings.Join(data, "\n")))
			if e != nil {
				return nil, e
			}
			if matched {
				return out, nil
			}
		}
		return nil, fmt.Errorf("MCP event stream did not contain the requested response")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 8<<20 {
		return nil, fmt.Errorf("MCP response exceeds 8 MiB; narrow the requested scope")
	}
	out, matched, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("decoding MCP response: %w", err)
	}
	if !matched {
		return nil, fmt.Errorf("MCP response id does not match request")
	}
	return out, nil
}

func (r *Runtime) initialize(ctx context.Context) error {
	r.initOnce.Do(func() {
		raw, err := r.rpc(ctx, "initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "vistasocial-pp-cli", "version": "0.0.0-dev"}}, false)
		if err != nil {
			r.initErr = err
			return
		}
		var d struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			r.initErr = err
			return
		}
		if d.ProtocolVersion == "" {
			r.initErr = fmt.Errorf("MCP initialize omitted protocolVersion")
			return
		}
		r.mu.Lock()
		r.protocol = d.ProtocolVersion
		r.mu.Unlock()
		_, r.initErr = r.rpc(ctx, "notifications/initialized", map[string]any{}, true)
	})
	return r.initErr
}

func (r *Runtime) Tools(ctx context.Context) ([]Tool, error) {
	if err := r.initialize(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.tools != nil {
		out := append([]Tool(nil), r.tools...)
		r.mu.Unlock()
		return out, nil
	}
	r.mu.Unlock()
	all := make([]Tool, 0)
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 100; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := r.rpc(ctx, "tools/list", params, false)
		if err != nil {
			return nil, err
		}
		var d struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return nil, err
		}
		for _, tool := range d.Tools {
			if tool.Name == "" || seen[tool.Name] {
				return nil, fmt.Errorf("MCP returned an empty or duplicate tool name")
			}
			seen[tool.Name] = true
			all = append(all, tool)
		}
		if d.NextCursor == "" {
			r.mu.Lock()
			r.tools = append([]Tool(nil), all...)
			r.mu.Unlock()
			return all, nil
		}
		if d.NextCursor == cursor {
			return nil, fmt.Errorf("MCP tools pagination repeated its cursor")
		}
		cursor = d.NextCursor
	}
	return nil, fmt.Errorf("MCP tools discovery exceeded 100 pages")
}

func (r *Runtime) Call(ctx context.Context, toolName string, args map[string]any) (json.RawMessage, error) {
	if op, known := Lookup(toolName); known {
		if err := ValidateThumbnailInput(op, args); err != nil {
			return nil, err
		}
	}
	tools, err := r.Tools(ctx)
	if err != nil {
		return nil, err
	}
	var tool *Tool
	for i := range tools {
		if tools[i].Name == toolName {
			tool = &tools[i]
			break
		}
	}
	if tool == nil {
		return nil, fmt.Errorf("MCP capability %q is unavailable in this account; inspect remote tools", toolName)
	}
	if args == nil {
		args = map[string]any{}
	}
	if err := ValidateToolInput(tool.InputSchema, args); err != nil {
		return nil, err
	}
	raw, err := r.rpc(ctx, "tools/call", map[string]any{"name": toolName, "arguments": args}, false)
	if err != nil {
		return nil, err
	}
	var d struct {
		IsError    bool            `json:"isError"`
		Structured json.RawMessage `json:"structuredContent"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	if d.IsError {
		message := "tool execution returned isError; check the target, required permissions and input"
		for _, block := range d.Content {
			if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
				message = "tool execution failed: " + strings.TrimSpace(block.Text)
				break
			}
		}
		r.mu.Lock()
		c := r.credentials
		if c != nil {
			if c.AccessToken != "" {
				message = strings.ReplaceAll(message, c.AccessToken, "[REDACTED]")
			}
			if c.RefreshToken != "" {
				message = strings.ReplaceAll(message, c.RefreshToken, "[REDACTED]")
			}
		}
		r.mu.Unlock()
		if len(message) > 768 {
			message = message[:768] + "…"
		}
		return nil, &RPCError{Code: -32000, Status: 422, Message: message}
	}
	if len(d.Structured) > 0 && string(d.Structured) != "null" {
		return d.Structured, nil
	}
	if len(d.Content) == 1 && d.Content[0].Type == "text" && json.Valid([]byte(d.Content[0].Text)) {
		return json.RawMessage(d.Content[0].Text), nil
	}
	// Preserve multiple content blocks and non-JSON tool output without inventing fields.
	return raw, nil
}
