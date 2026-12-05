// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil/testenv"
)

func runCLIForTest(args ...string) (string, string, error) {
	cmd := RootCmd()
	cmd.SetArgs(append([]string{"--no-learn", "--rate-limit=0"}, args...))
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	err := cmd.Execute()
	return out.String(), errBuf.String(), err
}

func TestGemsGetCachedLocalAndAutoFallback(t *testing.T) {
	testenv.Isolate(t)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/api/v1/gems/rack.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"rack","version":"3.1.8","downloads":12345,"version_created_at":"2026-06-01T00:00:00Z"}`))
	}))
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	// 1. Live auto read populates the SQLite store under "rack" (not "rack.json").
	out, _, err := runCLIForTest("gems", "get", "rack", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("live gems get failed: %v", err)
	}
	var env struct {
		Results struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"results"`
		Meta struct {
			Source string `json:"source"`
			Reason string `json:"reason"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal live output: %v\n%s", err, out)
	}
	if env.Results.Name != "rack" || env.Meta.Source != "live" {
		t.Fatalf("unexpected live envelope: %+v", env)
	}

	// 2. Explicit --data-source local must read "rack" without touching the network.
	hitsBefore := hits.Load()
	out, _, err = runCLIForTest("gems", "get", "rack", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local gems get failed: %v", err)
	}
	if hits.Load() != hitsBefore {
		t.Fatalf("local gems get made %d network request(s)", hits.Load()-hitsBefore)
	}
	env = struct {
		Results struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"results"`
		Meta struct {
			Source string `json:"source"`
			Reason string `json:"reason"`
		} `json:"meta"`
	}{}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal local output: %v\n%s", err, out)
	}
	if env.Results.Name != "rack" || env.Results.Version != "3.1.8" || env.Meta.Source != "local" {
		t.Fatalf("unexpected local envelope: %+v", env)
	}

	// 3. Auto fallback when API is unreachable must return the cached gem.
	srv.Close()
	out, _, err = runCLIForTest("gems", "get", "rack", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("auto fallback gems get failed: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal fallback output: %v\n%s", err, out)
	}
	if env.Results.Name != "rack" || env.Meta.Source != "local" || env.Meta.Reason != networkFallbackReason {
		t.Fatalf("unexpected fallback envelope: %+v", env)
	}
}

func TestVersionsListCachedLocalAndCollectionLookup(t *testing.T) {
	testenv.Isolate(t)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/api/v1/versions/rack.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// Mirror RubyGems' real /api/v1/versions/{gem}.json shape: no "name" field.
		_, _ = w.Write([]byte(`[
			{"number":"3.1.8","created_at":"2026-06-01T00:00:00Z","downloads_count":500,"platform":"ruby"},
			{"number":"3.0.0","created_at":"2024-01-01T00:00:00Z","downloads_count":200,"platform":"ruby"}
		]`))
	}))
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	// 1. Live auto read caches versions tagged with gem name.
	out, _, err := runCLIForTest("versions", "list", "rack", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("live versions list failed: %v", err)
	}
	if !strings.Contains(out, `"3.1.8"`) {
		t.Fatalf("live versions list missing 3.1.8:\n%s", out)
	}

	// 2. Local read returns the cached collection for rack, newest first, without hitting network.
	hitsBefore := hits.Load()
	out, _, err = runCLIForTest("versions", "list", "rack", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local versions list failed: %v", err)
	}
	if hits.Load() != hitsBefore {
		t.Fatalf("local versions list hit network (%d requests)", hits.Load()-hitsBefore)
	}
	var env struct {
		Results []struct {
			Number string `json:"number"`
		} `json:"results"`
		Meta struct {
			Source string `json:"source"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal local versions: %v\n%s", err, out)
	}
	if env.Meta.Source != "local" || len(env.Results) != 2 || env.Results[0].Number != "3.1.8" || env.Results[1].Number != "3.0.0" {
		t.Fatalf("unexpected local versions envelope: %+v", env)
	}

	// 3. Local read for an uncached gem must fail instead of returning empty [].
	if _, _, err := runCLIForTest("versions", "list", "never-cached", "--data-source", "local", "--json"); err == nil {
		t.Fatal("expected error for uncached gem in versions list --data-source local")
	}

	// 4. versions timeframe --from cannot be applied locally and must fail closed.
	if _, _, err := runCLIForTest("versions", "timeframe", "--from", "2026-12-01T00:00:00Z", "--data-source", "local", "--json"); err == nil || !strings.Contains(err.Error(), "from") {
		t.Fatalf("expected versions timeframe --data-source local to fail closed on from, got: %v", err)
	}

	// 5. Auto fallback when API is unreachable returns cached versions for rack.
	srv.Close()
	out, _, err = runCLIForTest("versions", "list", "rack", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("auto fallback versions list failed: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal fallback versions: %v\n%s", err, out)
	}
	if env.Meta.Source != "local" || len(env.Results) != 2 {
		t.Fatalf("unexpected fallback versions envelope: %+v", env)
	}
}

func TestProfilesCachedLocalByHandleAndID(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/profiles/qrush.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"handle":"qrush"}`))
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	if _, _, err := runCLIForTest("profiles", "qrush", "--json", "--no-cache"); err != nil {
		t.Fatalf("live profiles get failed: %v", err)
	}
	for _, query := range []string{"qrush", "1"} {
		out, _, err := runCLIForTest("profiles", query, "--data-source", "local", "--json")
		if err != nil {
			t.Fatalf("local profiles %q failed: %v", query, err)
		}
		if !strings.Contains(out, `"handle": "qrush"`) && !strings.Contains(out, `"handle":"qrush"`) {
			t.Fatalf("local profiles %q missing handle:\n%s", query, out)
		}
	}
}

func TestActivityFeedsSeparateLocalPartitions(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/activity/just_updated.json":
			_, _ = w.Write([]byte(`[{"name":"updated-gem","version":"1.0.0"}]`))
		case "/api/v1/activity/latest.json":
			_, _ = w.Write([]byte(`[{"name":"newest-gem","version":"0.1.0"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	if _, _, err := runCLIForTest("activity", "just-updated", "--json", "--no-cache"); err != nil {
		t.Fatalf("live activity just-updated failed: %v", err)
	}
	if _, _, err := runCLIForTest("activity", "latest", "--json", "--no-cache"); err != nil {
		t.Fatalf("live activity latest failed: %v", err)
	}

	outUpdated, _, err := runCLIForTest("activity", "just-updated", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local activity just-updated failed: %v", err)
	}
	if !strings.Contains(outUpdated, `"updated-gem"`) || strings.Contains(outUpdated, `"newest-gem"`) {
		t.Fatalf("local activity just-updated mixed partitions:\n%s", outUpdated)
	}

	outLatest, _, err := runCLIForTest("activity", "latest", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local activity latest failed: %v", err)
	}
	if !strings.Contains(outLatest, `"newest-gem"`) || strings.Contains(outLatest, `"updated-gem"`) {
		t.Fatalf("local activity latest mixed partitions:\n%s", outLatest)
	}
}

func TestLiveOnlyCommandsRejectLocalDataSource(t *testing.T) {
	testenv.Isolate(t)

	cases := [][]string{
		{"downloads", "total", "--data-source", "local"},
		{"downloads", "version", "rack", "3.1.8", "--data-source", "local"},
		{"gems", "autocomplete", "nokog", "--data-source", "local"},
		{"attestations", "rack", "3.1.8", "--data-source", "local"},
	}
	for _, args := range cases {
		_, _, err := runCLIForTest(args...)
		if err == nil {
			t.Errorf("%v should reject --data-source local", args)
		} else if !strings.Contains(err.Error(), "no local data source") {
			t.Errorf("%v error = %v, want 'no local data source'", args, err)
		}
	}
}
