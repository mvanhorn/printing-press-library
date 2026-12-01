package vista

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
)

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params map[string]any  `json:"params"`
}

func runtimeForServer(s *httptest.Server) *Runtime {
	return &Runtime{HTTP: tokenClient(s.Client()), Endpoint: s.URL, credentials: &Credentials{AccessToken: "TEST-ACCESS"}, staticToken: true, limiter: cliutil.NewAdaptiveLimiter(1000)}
}

func respondRPC(w http.ResponseWriter, r rpcRequest, result any, sse bool) {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(r.ID), "result": result})
	if sse {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
	} else {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}
}

func TestRuntimeDiscoversPaginatedToolsAndCallsJSONOrSSE(t *testing.T) {
	for _, sse := range []bool{false, true} {
		t.Run(fmt.Sprint(sse), func(t *testing.T) {
			var lists, calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("Authorization") != "Bearer TEST-ACCESS" {
					t.Error("missing bearer")
				}
				var r rpcRequest
				if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
					t.Error(err)
					return
				}
				switch r.Method {
				case "initialize":
					w.Header().Set("Mcp-Session-Id", "session-one")
					respondRPC(w, r, map[string]any{"protocolVersion": "2025-03-26"}, sse)
				case "notifications/initialized":
					w.WriteHeader(202)
				case "tools/list":
					lists.Add(1)
					if req.Header.Get("Mcp-Session-Id") != "session-one" {
						t.Error("session missing")
					}
					if r.Params["cursor"] == "page2" {
						respondRPC(w, r, map[string]any{"tools": []any{map[string]any{"name": "listNetworks", "inputSchema": map[string]any{"type": "object", "additionalProperties": false}}}}, sse)
					} else {
						respondRPC(w, r, map[string]any{"tools": []any{map[string]any{"name": "whoami", "inputSchema": map[string]any{"type": "object", "additionalProperties": false}, "annotations": map[string]any{"readOnlyHint": true}}}, "nextCursor": "page2"}, sse)
					}
				case "tools/call":
					calls.Add(1)
					if r.Params["name"] != "whoami" {
						t.Error("wrong tool")
					}
					respondRPC(w, r, map[string]any{"content": []any{map[string]any{"type": "text", "text": `{"name":"Test Account","email":"test@example.invalid"}`}}}, sse)
				default:
					t.Errorf("unknown method %s", r.Method)
				}
			}))
			defer srv.Close()
			runtime := runtimeForServer(srv)
			tools, e := runtime.Tools(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			if len(tools) != 2 || lists.Load() != 2 {
				t.Fatalf("incomplete tools: %d/lists%d", len(tools), lists.Load())
			}
			raw, e := runtime.Call(context.Background(), "whoami", map[string]any{})
			if e != nil {
				t.Fatal(e)
			}
			var d map[string]any
			_ = json.Unmarshal(raw, &d)
			if d["name"] != "Test Account" {
				t.Fatalf("not normalized content: %s", raw)
			}
			if calls.Load() != 1 || lists.Load() != 2 {
				t.Fatal("cached tools re-fetched or call duplicated")
			}
			if _, e := runtime.Call(context.Background(), "whoami", map[string]any{"unsupported": true}); e == nil {
				t.Fatal("unknown field sent")
			}
			if calls.Load() != 1 {
				t.Fatal("invalid input made a tools/call")
			}
			if _, e := runtime.Call(context.Background(), "unknown", map[string]any{}); e == nil {
				t.Fatal("missing tool accepted")
			}
			if calls.Load() != 1 {
				t.Fatal("missing tool made a tools/call")
			}
		})
	}
}

func TestRuntimePreservesProtocolAndToolErrors(t *testing.T) {
	for _, mode := range []string{"protocol", "isError", "http401", "http429"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var r rpcRequest
				_ = json.NewDecoder(req.Body).Decode(&r)
				if r.Method == "initialize" {
					respondRPC(w, r, map[string]any{"protocolVersion": "2025-03-26"}, false)
					return
				}
				if r.Method == "notifications/initialized" {
					w.WriteHeader(202)
					return
				}
				if r.Method == "tools/list" {
					respondRPC(w, r, map[string]any{"tools": []any{map[string]any{"name": "whoami", "inputSchema": map[string]any{"type": "object"}}}}, false)
					return
				}
				switch mode {
				case "protocol":
					fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32602,"message":"invalid params"}}`, r.ID)
				case "isError":
					respondRPC(w, r, map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "denied"}}}, false)
				case "http401":
					w.WriteHeader(401)
				case "http429":
					w.Header().Set("Retry-After", "2")
					w.WriteHeader(429)
				}
			}))
			defer srv.Close()
			_, err := runtimeForServer(srv).Call(context.Background(), "whoami", map[string]any{})
			if err == nil {
				t.Fatal("expected error was swallowed")
			}
			if mode == "http429" {
				var rate *cliutil.RateLimitError
				if !errors.As(err, &rate) {
					t.Fatalf("rate error type lost: %T", err)
				}
			} else {
				var rpc *RPCError
				if !errors.As(err, &rpc) {
					t.Fatalf("protocol error type lost: %T", err)
				}
			}
		})
	}
}

func TestRuntimeRejectsRepeatedToolsCursorAndWrongResponseID(t *testing.T) {
	for _, mode := range []string{"cursor", "id"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var r rpcRequest
				_ = json.NewDecoder(req.Body).Decode(&r)
				if mode == "id" {
					fmt.Fprint(w, `{"jsonrpc":"2.0","id":999,"result":{}}`)
					return
				}
				switch r.Method {
				case "initialize":
					respondRPC(w, r, map[string]any{"protocolVersion": "2025-03-26"}, false)
				case "notifications/initialized":
					w.WriteHeader(202)
				case "tools/list":
					respondRPC(w, r, map[string]any{"tools": []any{}, "nextCursor": "same"}, false)
				}
			}))
			defer srv.Close()
			_, err := runtimeForServer(srv).Tools(context.Background())
			if err == nil {
				t.Fatal("bad protocol accepted")
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTransportMapsAPI2BodyWithoutChangingData(t *testing.T) {
	var toolCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var r rpcRequest
		_ = json.NewDecoder(req.Body).Decode(&r)
		switch r.Method {
		case "initialize":
			respondRPC(w, r, map[string]any{"protocolVersion": "2025-03-26"}, false)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			respondRPC(w, r, map[string]any{"tools": []any{map[string]any{"name": "findProfiles", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "additionalProperties": false}}}}, false)
		case "tools/call":
			toolCalls.Add(1)
			if r.Params["name"] != "findProfiles" || r.Params["arguments"].(map[string]any)["q"] != "Instagram" {
				t.Error("APIbody/tool mapping changed")
			}
			respondRPC(w, r, map[string]any{"structuredContent": map[string]any{"profiles": []any{map[string]any{"id": 123, "name": "Observed Profile"}}, "meta": map[string]any{"matched_count": 1}}}, false)
		}
	}))
	defer srv.Close()
	tr := &Transport{Runtime: runtimeForServer(srv)}
	req, _ := http.NewRequest("POST", "https://api.vistasocial.com/v2/profiles/search", strings.NewReader(`{"q":"Instagram"}`))
	res, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var d map[string]any
	_ = json.Unmarshal(raw, &d)
	if d["ok"] != true || d["data"].(map[string]any)["meta"].(map[string]any)["matched_count"] != float64(1) {
		t.Fatalf("lost actual data: %s", raw)
	}
	if toolCalls.Load() != 1 {
		t.Fatal("tool call count!=1")
	}
	unknown, _ := http.NewRequest("POST", "https://api.vistasocial.com/v2/unknown", strings.NewReader(`{}`))
	if _, e := tr.RoundTrip(unknown); e == nil {
		t.Fatal("unknown operation accepted")
	}
	if toolCalls.Load() != 1 {
		t.Fatal("unknown operation made a request")
	}
}

func TestTransportLeavesAPIKeyAndMockOriginsOnBaseTransport(t *testing.T) {
	var baseCalls atomic.Int32
	tr := &Transport{Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		baseCalls.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}
	for _, tt := range []struct{ url, key string }{{"https://api.vistasocial.com/v2/me", "TEST-KEY"}, {"http://127.0.0.1:1234/v2/me", ""}, {"https://other.example/v2/me", ""}} {
		req, _ := http.NewRequest("POST", tt.url, strings.NewReader(`{}`))
		if tt.key != "" {
			req.Header.Set("x-api-key", tt.key)
		}
		res, e := tr.RoundTrip(req)
		if e != nil {
			t.Fatal(e)
		}
		_ = res.Body.Close()
	}
	if baseCalls.Load() != 3 {
		t.Fatalf("base calls=%d", baseCalls.Load())
	}
}

func TestRuntimeReturnsSSEMatchedResultBeforeStreamCloses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var r rpcRequest
		_ = json.NewDecoder(req.Body).Decode(&r)
		respondRPC(w, r, map[string]any{"ready": true}, true)
		w.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	raw, err := runtimeForServer(srv).rpc(ctx, "test", map[string]any{}, false)
	if err != nil {
		t.Fatalf("matching SSE event was lost while stream stayed open:%v", err)
	}
	if !strings.Contains(string(raw), `"ready":true`) {
		t.Fatalf("wrong SSE result:%s", raw)
	}
	if time.Since(start) > 300*time.Millisecond {
		t.Fatal("waited for stream close instead of matching response")
	}
}

func TestRuntimePinsLoginIdentityButAllowsTokenRotation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	c := &Credentials{AccessToken: "TEST-OLD", ClientID: "public", TokenEndpoint: TokenURL, SessionID: strings.Repeat("a", 32)}
	if err := SaveCredentials(p, c); err != nil {
		t.Fatal(err)
	}
	rt, err := NewRuntime(p)
	if err != nil {
		t.Fatal(err)
	}
	c.AccessToken = "TEST-ROTATED"
	if err := SaveCredentials(p, c); err != nil {
		t.Fatal(err)
	}
	if token, err := rt.token(context.Background()); err != nil || token != "TEST-ROTATED" {
		t.Fatal("runtime rejected rotation within its login session")
	}
	c.AccessToken, c.SessionID = "TEST-OTHER-ACCOUNT", strings.Repeat("b", 32)
	if err := SaveCredentials(p, c); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	rt.HTTP = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, fmt.Errorf("unexpected network request")
	})}
	if _, err := rt.token(context.Background()); err == nil || !strings.Contains(err.Error(), "login changed") {
		t.Fatalf("runtime accepted a replacement login: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("runtime contacted another login's provider")
	}
}
