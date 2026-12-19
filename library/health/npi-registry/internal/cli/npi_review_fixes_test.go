// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/cliutil/testenv"
)

const fixtureNPI = "1003000126"

// fakeRegistry serves the individual fixture for every request and counts hits.
func fakeRegistry(t *testing.T) (*httptest.Server, *int64) {
	t.Helper()
	body, err := os.ReadFile("../npi/testdata/individual.json")
	if err != nil {
		t.Fatal(err)
	}
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("NPI_REGISTRY_BASE_URL", srv.URL)
	return srv, &hits
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// seedSnapshot stores the fixture record in the snapshot cache, as roster
// check does after a live lookup.
func seedSnapshot(t *testing.T) {
	t.Helper()
	body, err := os.ReadFile("../npi/testdata/individual.json")
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Results) != 1 {
		t.Fatalf("fixture: %v", err)
	}
	ctx := context.Background()
	db, err := openSnapshotStore(ctx, "", true)
	if err != nil || db == nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	if err := saveSnapshot(ctx, db, fixtureNPI, env.Results[0]); err != nil {
		t.Fatal(err)
	}
}

func TestProvidersGetLocalAfterLiveRead(t *testing.T) {
	testenv.Isolate(t)
	srv, hits := fakeRegistry(t)
	if _, err := runRoot(t, "providers", "get", fixtureNPI, "--json"); err != nil {
		t.Fatalf("live get: %v", err)
	}
	if atomic.LoadInt64(hits) == 0 {
		t.Fatal("auto get did not call the registry")
	}
	srv.Close()

	before := atomic.LoadInt64(hits)
	out, err := runRoot(t, "providers", "get", fixtureNPI, "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local get: %v\n%s", err, out)
	}
	if !strings.Contains(out, fixtureNPI) || !strings.Contains(out, `"local"`) {
		t.Fatalf("local get output missing record or local source:\n%s", out)
	}
	if atomic.LoadInt64(hits) != before {
		t.Fatal("--data-source local called the registry")
	}

	// Auto mode with the registry unreachable falls back to the saved record.
	out, err = runRoot(t, "providers", "get", fixtureNPI, "--json")
	if err != nil {
		t.Fatalf("auto fallback: %v\n%s", err, out)
	}
	if !strings.Contains(out, fixtureNPI) {
		t.Fatalf("auto fallback missing record:\n%s", out)
	}
}

func TestProvidersGetLocalFromSnapshot(t *testing.T) {
	testenv.Isolate(t)
	seedSnapshot(t)
	out, err := runRoot(t, "providers", "get", fixtureNPI, "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local get from snapshot: %v\n%s", err, out)
	}
	if !strings.Contains(out, fixtureNPI) {
		t.Fatalf("snapshot record missing:\n%s", out)
	}
	if _, err := runRoot(t, "providers", "get", "1234567893", "--data-source", "local", "--json"); err == nil {
		t.Fatal("unknown NPI should fail locally")
	}
}

func TestRosterCheckLiveBypassesSnapshot(t *testing.T) {
	testenv.Isolate(t)
	_, hits := fakeRegistry(t)
	seedSnapshot(t)

	// Auto reuses a fresh snapshot.
	out, err := runRoot(t, "roster", "check", "--npis", fixtureNPI, "--json")
	if err != nil {
		t.Fatalf("auto roster: %v\n%s", err, out)
	}
	if atomic.LoadInt64(hits) != 0 || !strings.Contains(out, `"cache"`) {
		t.Fatalf("auto roster should use the fresh snapshot (hits=%d):\n%s", atomic.LoadInt64(hits), out)
	}

	// Live never reuses it.
	out, err = runRoot(t, "roster", "check", "--npis", fixtureNPI, "--data-source", "live", "--json")
	if err != nil {
		t.Fatalf("live roster: %v\n%s", err, out)
	}
	if atomic.LoadInt64(hits) != 1 || strings.Contains(out, `"cache"`) {
		t.Fatalf("live roster should look up live (hits=%d):\n%s", atomic.LoadInt64(hits), out)
	}

	// Live past --max skips instead of serving the snapshot.
	out, err = runRoot(t, "roster", "check", "--npis", fixtureNPI, "--data-source", "live", "--max", "0", "--json")
	if err != nil {
		t.Fatalf("live roster max 0: %v\n%s", err, out)
	}
	if !strings.Contains(out, "skipped-max") || strings.Contains(out, `"cache"`) {
		t.Fatalf("live roster past --max should skip:\n%s", out)
	}
}

func TestRosterCheckNoLocalDataBypassesSnapshot(t *testing.T) {
	testenv.Isolate(t)
	_, hits := fakeRegistry(t)
	seedSnapshot(t)
	t.Setenv(noLocalDataEnvVar, "1")
	out, err := runRoot(t, "roster", "check", "--npis", fixtureNPI, "--json")
	if err != nil {
		t.Fatalf("roster: %v\n%s", err, out)
	}
	if atomic.LoadInt64(hits) != 1 {
		t.Fatalf("NO_LOCAL_DATA roster should look up live (hits=%d):\n%s", atomic.LoadInt64(hits), out)
	}
}

func TestProvidersLicensesLiveBypassesSnapshot(t *testing.T) {
	testenv.Isolate(t)
	_, hits := fakeRegistry(t)
	seedSnapshot(t)
	if out, err := runRoot(t, "providers", "licenses", fixtureNPI, "--json"); err != nil || atomic.LoadInt64(hits) != 0 {
		t.Fatalf("auto licenses should use the snapshot (hits=%d, err=%v):\n%s", atomic.LoadInt64(hits), err, out)
	}
	if out, err := runRoot(t, "providers", "licenses", fixtureNPI, "--data-source", "live", "--json"); err != nil || atomic.LoadInt64(hits) != 1 {
		t.Fatalf("live licenses should look up live (hits=%d, err=%v):\n%s", atomic.LoadInt64(hits), err, out)
	}
	if _, err := runRoot(t, "providers", "licenses", "--cached", "--data-source", "live", "--json"); err == nil {
		t.Fatal("--cached with --data-source live should be rejected")
	}
}
