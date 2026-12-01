package vista

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

// Transport uses the official MCP capability equivalent of an API2 request.
// Credentials are acquired only for the exact HTTPS API origin. Other origins,
// including verifier servers, retain the caller's original transport.
type Transport struct {
	Base       http.RoundTripper
	ConfigPath string
	Runtime    *Runtime
	mu         sync.Mutex
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if req.URL.Scheme != "https" || req.URL.Host != "api.vistasocial.com" || req.Header.Get("x-api-key") != "" {
		return base.RoundTrip(req)
	}
	// The framework's transport-only doctor probe has no credentials and is
	// distinct from an authenticated capability request.
	if req.URL.Path == "/" && (req.Method == http.MethodGet || req.Method == http.MethodHead) {
		return base.RoundTrip(req)
	}
	if req.Method != http.MethodPost || req.URL.RawQuery != "" {
		return nil, fmt.Errorf("OAuth MCP transport only accepts documented POST API2 operations with JSON bodies")
	}
	op, ok := Lookup(req.URL.Path)
	if !ok {
		return nil, fmt.Errorf("unknown Vista Social API2 path %q; no MCP request sent", req.URL.Path)
	}
	var input map[string]any
	if req.Body != nil {
		b, err := io.ReadAll(io.LimitReader(req.Body, (4<<20)+1))
		if err != nil {
			return nil, err
		}
		if len(b) > 4<<20 {
			return nil, fmt.Errorf("request body exceeds 4 MiB")
		}
		if len(bytes.TrimSpace(b)) > 0 {
			dec := json.NewDecoder(bytes.NewReader(b))
			dec.UseNumber()
			if !json.Valid(b) {
				return nil, fmt.Errorf("invalid API JSON body")
			}
			if err := dec.Decode(&input); err != nil {
				return nil, fmt.Errorf("invalid API JSON body: %w", err)
			}
		}
	}
	if input == nil {
		input = map[string]any{}
	}
	if err := ValidateInput(op, input); err != nil {
		return nil, err
	}
	t.mu.Lock()
	if t.Runtime == nil {
		r, err := NewRuntime(t.ConfigPath)
		if err != nil {
			t.mu.Unlock()
			return nil, err
		}
		t.Runtime = r
	}
	r := t.Runtime
	t.mu.Unlock()
	data, err := r.Call(req.Context(), op.Tool, input)
	status := 200
	var body []byte
	if err != nil {
		var rpcErr *RPCError
		if !errors.As(err, &rpcErr) {
			return nil, err
		}
		status = rpcErr.Status
		if status == 0 {
			status = 502
		}
		code := "upstream_error"
		if status == 401 {
			code = "unauthorized"
		}
		if status == 403 {
			code = "forbidden"
		}
		body, _ = json.Marshal(map[string]any{"ok": false, "error": map[string]any{"code": code, "message": rpcErr.Error()}})
	} else {
		// MCP returns capability data, REST returns the same data in its ok/data envelope.
		body, err = json.Marshal(map[string]any{"ok": true, "data": json.RawMessage(data)})
		if err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
}
