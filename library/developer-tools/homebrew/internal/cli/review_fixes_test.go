// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/config"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/store"
)

// countingServer serves fixed bodies by path and counts every request.
func countingServer(t *testing.T, bodies map[string]string) (*httptest.Server, *int64) {
	t.Helper()
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		body, ok := bodies[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// seedSyncedCatalog writes a small formula and cask catalog into a store
// and marks both resources synced, as 'sync' would.
func seedSyncedCatalog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := store.OpenWithContext(context.Background(), path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	formulae := []string{
		`{"name":"openssl@3","full_name":"openssl@3","versions":{"stable":"3.4.0"}}`,
		`{"name":"curl","full_name":"curl","dependencies":["openssl@3"],"versions":{"stable":"8.0"}}`,
		`{"name":"python@3.13","full_name":"python@3.13","versions":{"stable":"3.13.1"}}`,
		`{"name":"python@3.9","full_name":"python@3.9","disabled":true,"disable_date":"2026-10-15","versions":{"stable":"3.9.20"}}`,
	}
	for _, f := range formulae {
		var probe struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(f), &probe)
		if err := db.Upsert("formula", probe.Name, json.RawMessage(f)); err != nil {
			t.Fatalf("upsert formula: %v", err)
		}
	}
	if err := db.Upsert("cask", "firefox", json.RawMessage(`{"token":"firefox","name":["Firefox"],"version":"130.0"}`)); err != nil {
		t.Fatalf("upsert cask: %v", err)
	}
	if err := db.SaveSyncState("formula", "", len(formulae)); err != nil {
		t.Fatalf("save sync state: %v", err)
	}
	if err := db.SaveSyncState("cask", "", 1); err != nil {
		t.Fatalf("save sync state: %v", err)
	}
	_ = db.Close()
	return path
}

func runRoot(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

// Local-mode catalog reports must never contact the API: analytics and
// the security feed are skipped and their counts reported as unknown.
func TestLocalCatalogReportsSkipNetwork(t *testing.T) {
	testenv.Isolate(t)
	srv, hits := countingServer(t, map[string]string{})
	t.Setenv("HOMEBREW_BASE_URL", srv.URL)
	db := seedSyncedCatalog(t)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"impact", []string{"impact", "openssl@3"}, `"analytics_available": false`},
		{"versions", []string{"versions", "python"}, `"installs_30d": null`},
		{"deprecated", []string{"deprecated"}, `"installs_30d": null`},
		{"audit", []string{"audit", "curl"}, `"security_checked": false`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := atomic.LoadInt64(hits)
			args := append(append([]string{}, tc.args...), "--data-source", "local", "--db", db, "--json")
			out, stderr, err := runRoot(t, args...)
			if err != nil {
				t.Fatalf("%s: err = %v\nstdout: %s\nstderr: %s", tc.name, err, out, stderr)
			}
			if got := atomic.LoadInt64(hits) - before; got != 0 {
				t.Fatalf("%s --data-source local made %d API requests, want 0", tc.name, got)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("%s output missing %s:\n%s", tc.name, tc.want, out)
			}
		})
	}
}

// Auto mode still enriches with live analytics.
func TestAutoCatalogReportsFetchAnalytics(t *testing.T) {
	testenv.Isolate(t)
	srv, hits := countingServer(t, map[string]string{
		"/analytics/install/homebrew-core/30d.json": `{"formulae":{"curl":[{"formula":"curl","count":"1,200"}]}}`,
	})
	t.Setenv("HOMEBREW_BASE_URL", srv.URL)
	db := seedSyncedCatalog(t)
	out, stderr, err := runRoot(t, "impact", "openssl@3", "--data-source", "auto", "--db", db, "--json")
	if err != nil {
		t.Fatalf("err = %v\nstderr: %s", err, stderr)
	}
	if atomic.LoadInt64(hits) == 0 {
		t.Fatal("auto mode made no analytics request")
	}
	var rep impactReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if !rep.AnalyticsAvailable || countValue(rep.TotalInstalls30d) != 1200 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestBuildImpactUnknownCountsAreNull(t *testing.T) {
	rep := buildImpact(fixtureCatalog(), "openssl@3", false, nil)
	if rep.AnalyticsAvailable || rep.TotalInstalls30d != nil || rep.OwnInstalls30d != nil {
		t.Fatalf("unknown analytics reported as known: %+v", rep)
	}
	raw, _ := json.Marshal(rep)
	if !strings.Contains(string(raw), `"dependent_installs_30d":null`) {
		t.Fatalf("json = %s", raw)
	}
}

// compare must not report zero findings for a formula whose security
// status was never checked.
func TestCompareSecurityUnchecked(t *testing.T) {
	srv, _ := countingServer(t, map[string]string{
		"/formula/wget.json": `{"name":"wget","versions":{"stable":"1.25"}}`,
	})
	c := client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	row, err := compareOne(cmd, c, "wget", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if row.SecurityChecked || row.OpenFindings != nil || row.CriticalFinding != nil || row.HighFindings != nil {
		t.Fatalf("unchecked row looks checked: %+v", row)
	}
	raw, _ := json.Marshal(row)
	if !strings.Contains(string(raw), `"open_security_findings":null`) || !strings.Contains(string(raw), `"security_checked":false`) {
		t.Fatalf("json = %s", raw)
	}

	row, err = compareOne(cmd, c, "wget", false, map[string]brewSecurityFinding{})
	if err != nil {
		t.Fatal(err)
	}
	if !row.SecurityChecked || countValue(row.OpenFindings) != 0 || row.OpenFindings == nil {
		t.Fatalf("checked clean row = %+v", row)
	}
	row, err = compareOne(cmd, c, "wget", false, map[string]brewSecurityFinding{"wget": {Formula: "wget", Open: 2, High: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if countValue(row.OpenFindings) != 2 || countValue(row.HighFindings) != 1 {
		t.Fatalf("findings not joined: %+v", row)
	}
}

// cask list --agent must keep the token that 'cask get' accepts.
func TestCaskListAgentKeepsToken(t *testing.T) {
	testenv.Isolate(t)
	srv, _ := countingServer(t, map[string]string{
		"/cask.json": `[{"token":"visual-studio-code","name":["Microsoft Visual Studio Code"],"version":"1.95.0","desc":"Open-source code editor"}]`,
	})
	t.Setenv("HOMEBREW_BASE_URL", srv.URL)
	out, stderr, err := runRoot(t, "cask", "list", "--agent", "--data-source", "live")
	if err != nil {
		t.Fatalf("err = %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(out, `"token"`) || !strings.Contains(out, "visual-studio-code") {
		t.Fatalf("cask list --agent dropped token:\n%s", out)
	}
	if strings.Contains(out, "Open-source code editor") {
		t.Fatalf("compact output kept verbose desc:\n%s", out)
	}
}

// No command defines --limit unless it really has one, so the
// result-count hint must not suggest it.
func TestResultHintsDoNotSuggestMissingLimitFlag(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "add --limit") {
			t.Errorf("%s still suggests --limit in a result hint", f)
		}
	}
}
