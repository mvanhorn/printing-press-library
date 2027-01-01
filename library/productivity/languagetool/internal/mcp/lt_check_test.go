// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/mcp/bound"
)

func TestCheckCreateSendsFormEncodedBody(t *testing.T) {
	testenv.Isolate(t)
	var gotType, gotText, gotLang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotType = r.Header.Get("Content-Type")
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		gotText, gotLang = r.PostForm.Get("text"), r.PostForm.Get("language")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[{"message":"m","offset":0,"length":4,"rule":{"id":"R1"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("LANGUAGETOOL_BASE_URL", srv.URL+"/v2")

	res, err := ltCheckFormHandler()(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name:      "check_create",
		Arguments: map[string]any{"text": "This are bad.", "language": "en-US"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	if !strings.HasPrefix(gotType, "application/x-www-form-urlencoded") {
		t.Fatalf("content type = %q, want form encoding", gotType)
	}
	if gotText != "This are bad." || gotLang != "en-US" {
		t.Fatalf("form fields text=%q language=%q", gotText, gotLang)
	}
	text := res.Content[0].(mcplib.TextContent).Text
	if !strings.Contains(text, `"R1"`) {
		t.Fatalf("result missing match: %s", text)
	}
}

func TestCheckCreateRequiresTextOrData(t *testing.T) {
	testenv.Isolate(t)
	res, err := ltCheckFormHandler()(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "check_create", Arguments: map[string]any{"language": "en-US"},
	}})
	if err != nil || !res.IsError {
		t.Fatalf("want tool error, got %v %+v", err, res)
	}
}

// Every check_create call builds a client; they must all share one request
// limiter and one byte window per public base URL so the free-tier allowance
// is not reset by each call.
func TestCheckCreateSharesPacingAcrossCalls(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("LANGUAGETOOL_BASE_URL", "https://api.languagetool.org/v2")
	var clients []*lt.Client
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := newLTFormClient()
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			clients = append(clients, c)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(clients) != 4 {
		t.Fatalf("got %d clients", len(clients))
	}
	for _, c := range clients[1:] {
		if c.Limiter == nil || c.Bytes == nil || c.Limiter != clients[0].Limiter || c.Bytes != clients[0].Bytes {
			t.Fatal("check_create clients do not share pacing state")
		}
	}
	// The shared window carries bytes from one call into the next.
	now := time.Now()
	var slept time.Duration
	clients[0].Bytes.SetClock(func() time.Time { return now }, func(_ context.Context, d time.Duration) error {
		slept += d
		now = now.Add(d)
		return nil
	})
	if err := clients[0].Bytes.Wait(context.Background(), 70000); err != nil {
		t.Fatal(err)
	}
	if err := clients[1].Bytes.Wait(context.Background(), 10000); err != nil {
		t.Fatal(err)
	}
	if slept < 59*time.Second {
		t.Fatalf("second call waited %v, want about a minute", slept)
	}
	// Self-hosted servers are not paced.
	if l, b := sharedLTPacing("http://localhost:8081/v2"); l != nil || b != nil {
		t.Fatal("self-hosted server was paced")
	}
}

// A check with thousands of matches stays within the MCP result budget.
func TestCheckCreateResultIsBounded(t *testing.T) {
	testenv.Isolate(t)
	long := strings.Repeat("word ", 40)
	var b strings.Builder
	b.WriteString(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[`)
	for i := 0; i < 3000; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"message":"m%d","offset":0,"length":4,"sentence":%q,"context":{"text":%q,"offset":0,"length":4},"rule":{"id":"R%d"}}`, i, long, long, i)
	}
	b.WriteString(`]}`)
	body := b.String()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("LANGUAGETOOL_BASE_URL", srv.URL+"/v2")
	res, err := ltCheckFormHandler()(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "check_create", Arguments: map[string]any{"text": "x", "language": "en-US"},
	}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	text := res.Content[0].(mcplib.TextContent).Text
	if len(body) <= bound.MaxBytes {
		t.Fatalf("fixture too small: %d", len(body))
	}
	if len(text) > bound.MaxBytes {
		t.Fatalf("result is %d bytes, over the %d byte MCP budget", len(text), bound.MaxBytes)
	}
	// The bounded result keeps structured matches, not a text excerpt.
	var got struct {
		Language struct {
			Code string `json:"code"`
		} `json:"language"`
		Matches []struct {
			Message string `json:"message"`
			Rule    struct {
				ID string `json:"id"`
			} `json:"rule"`
		} `json:"matches"`
		Truncated bool `json:"_pp_truncated"`
		Total     int  `json:"_pp_total_count"`
		Returned  int  `json:"_pp_returned_count"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("bounded result is not the structured check response: %v\n%.300s", err, text)
	}
	if got.Language.Code != "en-US" || !got.Truncated || got.Total != 3000 {
		t.Fatalf("envelope = language %q truncated %v total %d", got.Language.Code, got.Truncated, got.Total)
	}
	if len(got.Matches) < 10 || got.Returned != len(got.Matches) {
		t.Fatalf("kept %d matches (returned_count %d), want many structured matches", len(got.Matches), got.Returned)
	}
	for i, m := range got.Matches {
		if m.Message != fmt.Sprintf("m%d", i) || m.Rule.ID != fmt.Sprintf("R%d", i) {
			t.Fatalf("match %d = %+v", i, m)
		}
	}
}
