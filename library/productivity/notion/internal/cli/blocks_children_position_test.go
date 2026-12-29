// Copyright 2026 Nikica Jokic and contributors. Licensed under Apache-2.0. See LICENSE.

// PATCH(children-append-position-object): regression guard for #861.
// `blocks children append --position` must reach Notion as a position object,
// with or without --stdin, and a value Notion cannot accept must fail before
// any request is sent.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testBlockID = "abc12345-0000-0000-0000-000000000000"

func TestParseAppendPosition(t *testing.T) {
	cases := []struct {
		in      string
		want    map[string]any
		wantErr bool
	}{
		{testBlockID, map[string]any{"type": "after_block", "after_block": map[string]any{"id": testBlockID}}, false},
		{"abc1234500000000000000000000000a", map[string]any{"type": "after_block", "after_block": map[string]any{"id": "abc1234500000000000000000000000a"}}, false},
		{"start", map[string]any{"type": "start"}, false},
		{"END", map[string]any{"type": "end"}, false},
		{`{"type":"after_block","after_block":{"id":"x"}}`, map[string]any{"type": "after_block", "after_block": map[string]any{"id": "x"}}, false},
		{"", nil, true},
		{"   ", nil, true},
		{"top", nil, true},
		{"abc12345", nil, true},
		{"zzz12345-0000-0000-0000-000000000000", nil, true},
		{`{"type":`, nil, true},
	}
	for _, tc := range cases {
		got, err := parseAppendPosition(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseAppendPosition(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseAppendPosition(%q) error: %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseAppendPosition(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestBlocksChildrenAppendSendsPositionObject(t *testing.T) {
	children := `[{"object":"block","type":"paragraph","paragraph":{"rich_text":[{"type":"text","text":{"content":"test"}}]}}]`
	afterBlock := map[string]any{"type": "after_block", "after_block": map[string]any{"id": testBlockID}}

	cases := []struct {
		name         string
		args         []string
		stdin        string
		wantPosition any // nil means the body must not carry "position"
		wantError    bool
	}{
		{"flag body with block id", []string{"--children", children, "--position", testBlockID}, "", afterBlock, false},
		{"stdin body with block id", []string{"--stdin", "--position", testBlockID}, `{"children":` + children + `}`, afterBlock, false},
		{"flag overrides stdin position", []string{"--stdin", "--position", "start"}, `{"children":` + children + `,"position":{"type":"end"}}`, map[string]any{"type": "start"}, false},
		{"stdin position kept without flag", []string{"--stdin"}, `{"children":` + children + `,"position":{"type":"end"}}`, map[string]any{"type": "end"}, false},
		{"no position", []string{"--children", children}, "", nil, false},
		{"invalid position", []string{"--children", children, "--position", "top"}, "", nil, true},
		{"empty position", []string{"--children", children, "--position="}, "", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("NOTION_CONFIG", filepath.Join(home, "config.toml"))
			t.Setenv("NOTION_TOKEN", "test-token")

			bodies := make(chan map[string]any, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPatch || r.URL.Path != "/v1/blocks/"+testBlockID+"/children" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decoding request body: %v", err)
				}
				bodies <- body
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"object":"list","results":[]}`)
			}))
			defer server.Close()
			t.Setenv("NOTION_BASE_URL", server.URL)

			if tc.stdin != "" {
				stdinFile := filepath.Join(home, "stdin.json")
				if err := os.WriteFile(stdinFile, []byte(tc.stdin), 0o600); err != nil {
					t.Fatal(err)
				}
				f, err := os.Open(stdinFile)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				oldStdin := os.Stdin
				os.Stdin = f
				defer func() { os.Stdin = oldStdin }()
			}

			root := RootCmd()
			var out, errOut bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&errOut)
			root.SetArgs(append([]string{"--json", "blocks", "children", "append", testBlockID}, tc.args...))
			err := root.Execute()

			if tc.wantError {
				if err == nil || ExitCode(err) != 2 {
					t.Fatalf("expected usage error (exit 2), got %v", err)
				}
				if len(bodies) != 0 {
					t.Fatalf("expected no request, got body %v", <-bodies)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute() error = %v; stderr=%q", err, errOut.String())
			}
			if len(bodies) != 1 {
				t.Fatalf("expected one request, got %d", len(bodies))
			}
			body := <-bodies
			if _, ok := body["children"]; !ok {
				t.Fatalf("request body lost children: %v", body)
			}
			got, has := body["position"]
			if tc.wantPosition == nil {
				if has {
					t.Fatalf("request body has unexpected position %v", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.wantPosition) {
				t.Fatalf("position = %v, want %v", got, tc.wantPosition)
			}
		})
	}
}
