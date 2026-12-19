// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
)

func TestGraphRejectsEmptyErrorAndFailsPartialGraph(t *testing.T) {
	t.Run("empty graph with error fails before emitting dot", func(t *testing.T) {
		testenv.Isolate(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"nodes":[],"edges":[],"error":"unsupported system version"}`))
		}))
		defer srv.Close()
		t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

		cmd := RootCmd()
		cmd.SetArgs([]string{"graph", "npm", "app", "1.0.0", "--no-cache"})
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "unsupported system version") {
			t.Fatalf("expected resolution error, got %v", err)
		}
		if out.Len() != 0 {
			t.Fatalf("expected empty stdout on empty error graph, got:\n%s", out.String())
		}
	})

	t.Run("nonempty graph with node error carries graph_errors and returns error", func(t *testing.T) {
		testenv.Isolate(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF","errors":["missing dep foo"]}
			],"edges":[]}`))
		}))
		defer srv.Close()
		t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

		cmd := RootCmd()
		cmd.SetArgs([]string{"graph", "npm", "app", "1.0.0", "--json", "--no-cache"})
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("graph succeeded on incomplete graph; stdout:\n%s", out.String())
		}
		var payload struct {
			Nodes       int            `json:"nodes"`
			Graph       string         `json:"graph"`
			GraphErrors []fetchFailure `json:"graph_errors"`
		}
		if jerr := json.Unmarshal(out.Bytes(), &payload); jerr != nil {
			t.Fatalf("decoding graph JSON: %v\nraw:\n%s", jerr, out.String())
		}
		if payload.Nodes != 1 || len(payload.GraphErrors) != 1 || !strings.Contains(payload.GraphErrors[0].Error, "missing dep foo") {
			t.Fatalf("unexpected graph payload: %+v", payload)
		}
		if !strings.Contains(errBuf.String(), "missing dep foo") {
			t.Fatalf("stderr missing graph warning:\n%s", errBuf.String())
		}
	})

	t.Run("clean graph renders dot and json", func(t *testing.T) {
		testenv.Isolate(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF"},
				{"versionKey":{"system":"NPM","name":"dep","version":"2.0.0"},"relation":"DIRECT"}
			],"edges":[{"fromNode":0,"toNode":1,"requirement":"^2.0.0"}]}`))
		}))
		defer srv.Close()
		t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

		cmd := RootCmd()
		cmd.SetArgs([]string{"graph", "npm", "app", "1.0.0", "--format", "mermaid", "--no-cache"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("graph mermaid error = %v", err)
		}
		if !strings.Contains(out.String(), "flowchart LR") || !strings.Contains(out.String(), "n0 --> n1") {
			t.Fatalf("unexpected mermaid output:\n%s", out.String())
		}
	})
}
