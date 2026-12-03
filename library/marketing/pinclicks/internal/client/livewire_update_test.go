package client

import (
	"context"
	"encoding/json"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/livewire"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("httptest listener unavailable: %v", err)
	}
	s := httptest.NewUnstartedServer(h)
	s.Listener = l
	s.Start()
	return s
}

func TestLivewireHookAndSessionExpiry(t *testing.T) {
	page := `<meta name="csrf-token" content="token"><div wire:snapshot="{&quot;data&quot;:{},&quot;memo&quot;:{&quot;name&quot;:&quot;demo&quot;,&quot;path&quot;:&quot;demo&quot;}}"></div>`
	s := testServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			w.Write([]byte("login"))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(page))
	}))
	defer s.Close()
	c := New(&config.Config{BaseURL: s.URL}, time.Second, 0)
	v, e := c.Get(context.Background(), "/demo", nil)
	if e != nil || !strings.Contains(string(v), `"component":"demo"`) {
		t.Fatalf("%s %v", v, e)
	}
	redir := testServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			w.Write([]byte("<html><title>Login</title></html>"))
			return
		}
		http.Redirect(w, r, "/login", 302)
	}))
	defer redir.Close()
	c = New(&config.Config{BaseURL: redir.URL}, time.Second, 0)
	_, e = c.Get(context.Background(), "/pins", nil)
	var ae *APIError
	if !strings.Contains(e.Error(), "auth login") || !asAPIError(e, &ae) || ae.StatusCode != 401 {
		t.Fatalf("%v", e)
	}
}
func asAPIError(e error, out **APIError) bool {
	a, ok := e.(*APIError)
	if ok {
		*out = a
	}
	return ok
}
func TestLivewireCall(t *testing.T) {
	snapshot := `{"data":{"value":7},"memo":{"name":"demo","path":"demo"}}`
	page := `<meta name="csrf-token" content="secret"><div wire:snapshot="{&quot;data&quot;:{},&quot;memo&quot;:{&quot;name&quot;:&quot;demo&quot;,&quot;path&quot;:&quot;demo&quot;}}"></div>`
	s := testServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			w.Write([]byte(page))
			return
		}
		if r.URL.Path != "/livewire/update" {
			t.Errorf("path %s", r.URL.Path)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var v struct {
			Token      string `json:"_token"`
			Components []struct {
				Snapshot string         `json:"snapshot"`
				Updates  map[string]any `json:"updates"`
			} `json:"components"`
		}
		json.Unmarshal(body, &v)
		if v.Token != "secret" || v.Components[0].Snapshot == "" || v.Components[0].Updates["x"] != "y" || r.Header.Get("X-CSRF-TOKEN") != "secret" || r.Header.Get("X-Livewire") != "true" {
			t.Errorf("bad request %s", body)
		}
		json.NewEncoder(w).Encode(map[string]any{"components": []any{map[string]any{"snapshot": snapshot, "effects": map[string]any{"html": ""}}}})
	}))
	defer s.Close()
	c := New(&config.Config{BaseURL: s.URL}, time.Second, 0)
	got, e := c.LivewireCall(context.Background(), "/page", nil, map[string]any{"x": "y"}, []livewire.Call{{Method: "refresh", Params: []any{}}})
	if e != nil || !strings.Contains(string(got), `"value":7`) {
		t.Fatalf("%s %v", got, e)
	}
}
