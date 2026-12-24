// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/n8n/internal/cliutil/testenv"
)

// Reads must stay live by default: one request, no refresh, no local mirror.
func TestDefaultReadIsLiveAndWritesNoMirror(t *testing.T) {
	testenv.Isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"w1","name":"Shop","active":true}],"nextCursor":null}`))
	}))
	defer srv.Close()
	t.Setenv("N8N_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("N8N_API_KEY", "test-key")

	cmd := RootCmd()
	cmd.SetArgs([]string{"workflows", "list", "--limit", "1", "--json"})
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("workflows list: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(out.String(), `"w1"`) {
		t.Fatalf("missing live row: %s", out.String())
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("API requests = %d, want 1 (no background refresh)", got)
	}
	if _, err := os.Stat(defaultDBPath("n8n-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("default read created a local mirror (stat err = %v)", err)
	}
}

// Mirror-backed commands must refuse the default instead of answering from
// a missing or stale mirror.
func TestMirrorCommandsAreOptIn(t *testing.T) {
	for _, args := range [][]string{
		{"workflows", "uses", "--node-type", "slack"},
		{"workflows", "stale"},
		{"credentials", "usage"},
		{"executions", "failures"},
		{"search", "status"},
		{"analytics", "--type", "workflows"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			testenv.Isolate(t)
			cmd := RootCmd()
			cmd.SetArgs(append(args, "--json"))
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), "--data-source") {
				t.Fatalf("err = %v, want an opt-in error naming --data-source", err)
			}
		})
	}
}
