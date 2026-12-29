// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

// fakeFlow answers the CLI's named-JSON batchexecute posts. With
// FLOW_BASE_URL pointing at it the flowrpc transport passes requests
// through untouched, so handlers return the normalized JSON directly.
type fakeFlow struct {
	mu    sync.Mutex
	calls map[string]int
	srv   *httptest.Server
}

func newFakeFlow(t *testing.T, handle func(rpcid string, in map[string]any) (int, any)) *fakeFlow {
	t.Helper()
	f := &fakeFlow{calls: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rpcid := r.URL.Query().Get("rpcids")
		in := map[string]any{}
		for k, v := range r.URL.Query() {
			if len(v) > 0 {
				in[k] = v[0]
			}
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &in)
		f.mu.Lock()
		f.calls[rpcid]++
		f.mu.Unlock()
		status, v := handle(rpcid, in)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("FLOW_BASE_URL", f.srv.URL)
	return f
}

func (f *fakeFlow) count(rpcid string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[rpcid]
}

// runCLI executes the root command and returns stdout, stderr and the error.
func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(append(args, "--no-learn"))
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

// decodeResults unwraps an --agent envelope (or plain --json) into v.
func decodeResults(t *testing.T, stdout string, v any) {
	t.Helper()
	var env struct {
		Results json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err == nil && len(env.Results) > 0 {
		if err := json.Unmarshal(env.Results, v); err != nil {
			t.Fatalf("decoding results: %v\n%s", err, stdout)
		}
		return
	}
	if err := json.Unmarshal([]byte(stdout), v); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, stdout)
	}
}

// seedStore opens the isolated local store for fixtures.
func seedStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func seedMedia(t *testing.T, s *store.Store, ms ...flowrpc.Media) {
	t.Helper()
	for _, m := range ms {
		if err := saveMedia(s, m, time.Now().UTC()); err != nil {
			t.Fatalf("seed media: %v", err)
		}
	}
}

func writeQueue(t *testing.T, q QueueFile) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shots.json")
	b, _ := json.MarshalIndent(q, "", "  ")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseWindowStart(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		in   string
		want time.Time
		err  bool
	}{
		{"", time.Time{}, false},
		{"7d", now.Add(-7 * 24 * time.Hour), false},
		{"24h", now.Add(-24 * time.Hour), false},
		{"2w", now.Add(-14 * 24 * time.Hour), false},
		{"2026-12-01", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), false},
		{"2026-12-01T08:30:00Z", time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC), false},
		{"yesterday", time.Time{}, true},
		{"-3d", time.Time{}, true},
	}
	for _, c := range cases {
		got, err := parseWindowStart(c.in, now)
		if (err != nil) != c.err || !got.Equal(c.want) {
			t.Errorf("parseWindowStart(%q) = %v, %v; want %v err=%v", c.in, got, err, c.want, c.err)
		}
	}
}

func TestNormalizePromptAndStatusClass(t *testing.T) {
	if normalizePrompt("  A Lighthouse\n at   DUSK ") != "a lighthouse at dusk" {
		t.Fatal("normalizePrompt did not fold case and whitespace")
	}
	cases := map[string]string{"done": "done", "running": "in_flight", "submitted": "in_flight", "missing": "failed", "status_7": "failed", "": "unknown"}
	for in, want := range cases {
		if got := statusClass(in); got != want {
			t.Errorf("statusClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNovelQueuePath(t *testing.T) {
	cases := []struct {
		args       []string
		file, want string
		err        bool
	}{
		{nil, "", DefaultQueueFile, false},
		{[]string{"a.json"}, "", "a.json", false},
		{nil, "b.json", "b.json", false},
		{[]string{"a.json"}, "a.json", "a.json", false},
		{[]string{"a.json"}, "b.json", "", true},
		{[]string{"a.json", "b.json"}, "", "", true},
	}
	for _, c := range cases {
		got, err := novelQueuePath(c.args, c.file)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("novelQueuePath(%v,%q) = %q,%v want %q err=%v", c.args, c.file, got, err, c.want, c.err)
		}
	}
}

func TestLoadHandoffEventsWindow(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	now := time.Now().UTC()
	put := func(at time.Time, count int) {
		ts := at.Format(time.RFC3339Nano)
		b, _ := json.Marshal(map[string]any{"item_id": "shot-1", "project_id": "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f", "kind": "video", "model": "veo_3_1_lite", "count": count, "at": ts})
		if err := s.Upsert(handoffEventType, ts+"|shot-1", b); err != nil {
			t.Fatal(err)
		}
	}
	put(now.Add(-48*time.Hour), 3)
	put(now.Add(-time.Minute), 2)
	put(now.Add(-30*time.Second), 0)
	evs, err := loadHandoffEvents(s, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].Count != 2 || evs[1].Count != 1 || !evs[0].Time.Before(evs[1].Time) {
		t.Fatalf("events = %+v, want 2 in window, oldest first, count 0 read as 1", evs)
	}
}
