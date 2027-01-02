// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/config"
)

func TestValidateLoopbackPacerURL(t *testing.T) {
	good := []string{
		"http://127.0.0.1:12345",
		"http://127.0.0.1:12345/",
		"http://[::1]:12345",
	}
	for _, raw := range good {
		if _, err := validateLoopbackPacerURL(raw); err != nil {
			t.Errorf("validateLoopbackPacerURL(%q) unexpected error: %v", raw, err)
		}
	}

	bad := []string{
		"https://127.0.0.1:12345",
		"http://example.com:12345",
		"http://localhost:12345",
		"http://169.254.169.254:80",
		"http://127.0.0.1",
		"http://user:pass@127.0.0.1:12345",
		"http://127.0.0.1:12345/wait",
		"http://127.0.0.1:12345?x=1",
	}
	for _, raw := range bad {
		if _, err := validateLoopbackPacerURL(raw); err == nil {
			t.Errorf("validateLoopbackPacerURL(%q) should have failed", raw)
		}
	}
}

func TestRemotePacerFailsClosedOnInvalidConfig(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	t.Setenv(MCPPacerURLEnvVar, "http://example.com:9999")
	t.Setenv(MCPPacerTokenEnvVar, "tok")
	c := New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 10)
	c.NoCache = true
	if _, err := c.Get(context.Background(), "/ping", nil); err == nil {
		t.Fatal("expected invalid pacer URL to fail closed")
	} else if !strings.Contains(err.Error(), "shared MCP rate limiter") {
		t.Fatalf("unexpected error: %v", err)
	}

	t.Setenv(MCPPacerURLEnvVar, "http://127.0.0.1:12345")
	t.Setenv(MCPPacerTokenEnvVar, "")
	c2 := New(&config.Config{BaseURL: upstream.URL}, 5*time.Second, 10)
	c2.NoCache = true
	if _, err := c2.Get(context.Background(), "/ping", nil); err == nil {
		t.Fatal("expected missing pacer token to fail closed")
	}
}
