// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPChildCannotReadListFile(t *testing.T) {
	setupFake(t, 5)
	list := filepath.Join(t.TempDir(), "urls.txt")
	if err := os.WriteFile(list, []byte("https://youtube.com/watch?v=okvideo1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HUNTAPI_MCP_CHILD", "1")
	for _, cmd := range []string{"preflight", "batch"} {
		_, _, err := runHunt(t, "", cmd, list, "--json")
		if err == nil || !strings.Contains(err.Error(), "not available through MCP") {
			t.Fatalf("%s must refuse a local file under MCP, got %v", cmd, err)
		}
	}
	out, se, err := runHunt(t, "", "preflight", "https://youtube.com/watch?v=okvideo1", "--json")
	if err != nil || !strings.Contains(out, `"kept"`) {
		t.Fatalf("URL arguments must still work under MCP: %v\n%s\n%s", err, out, se)
	}
}

func TestBatchAcceptsURLArgs(t *testing.T) {
	f := setupFake(t, 5)
	out, se, err := runHunt(t, "", "batch", "https://youtube.com/watch?v=aaaaaaa1", "https://youtu.be/aaaaaaa1", "--json")
	if err != nil {
		t.Fatalf("batch with URLs: %v\n%s", err, se)
	}
	var b batchOutput
	if err := json.Unmarshal([]byte(out), &b); err != nil || b.Summary.Total != 1 || f.submits != 1 {
		t.Fatalf("duplicates should collapse to one download: %v %+v submits=%d", err, b.Summary, f.submits)
	}
}

func preflightDecision(t *testing.T, args ...string) preflightItem {
	t.Helper()
	out, se, err := runHunt(t, "", append([]string{"preflight"}, append(args, "--json")...)...)
	if err != nil {
		t.Fatalf("preflight %v: %v\n%s", args, err, se)
	}
	var pf preflightOutput
	if err := json.Unmarshal([]byte(out), &pf); err != nil {
		t.Fatalf("preflight output: %v\n%s", err, out)
	}
	all := append(append([]preflightItem{}, pf.Kept...), pf.Dropped...)
	if len(all) != 1 {
		t.Fatalf("want one decision, got %s", out)
	}
	return all[0]
}

func TestPreflightMatchesDownloadOptions(t *testing.T) {
	setupFake(t, 5)
	url := "https://www.youtube.com/watch?v=Z5YP8kznWZs"
	if _, se, err := runHunt(t, "", "download", url, "--audio", "--max-duration", "30", "--json"); err != nil {
		t.Fatalf("clip download: %v %s", err, se)
	}
	if d := preflightDecision(t, url, "--audio"); d.Decision != "kept" {
		t.Fatalf("a 30s clip must not count as the full download: %+v", d)
	}
	if _, se, err := runHunt(t, "", "download", url, "--audio", "--json"); err != nil {
		t.Fatalf("full download: %v %s", err, se)
	}
	if d := preflightDecision(t, url, "--audio"); d.Decision != "dropped" || d.Reason != "already_downloaded" {
		t.Fatalf("full audio download should be dropped: %+v", d)
	}
	if d := preflightDecision(t, url, "--audio", "--format", "m4a"); d.Decision != "kept" {
		t.Fatalf("another format must be kept: %+v", d)
	}
}

func TestReconcileSaveReachesOlderJobs(t *testing.T) {
	setupFake(t, 5)
	for _, u := range []string{"https://youtube.com/watch?v=older001", "https://youtube.com/watch?v=older002", "https://youtube.com/watch?v=older003"} {
		if _, se, err := runHunt(t, "", "download", u, "--json"); err != nil {
			t.Fatalf("download %s: %v %s", u, err, se)
		}
	}
	dir := t.TempDir()
	for i := 1; i <= 3; i++ {
		out, se, err := runHunt(t, "", "reconcile", "--save", dir, "--limit", "1", "--json")
		if err != nil {
			t.Fatalf("reconcile run %d: %v\n%s", i, err, se)
		}
		var rc reconcileOutput
		if err := json.Unmarshal([]byte(out), &rc); err != nil || rc.Summary.Saved != 1 {
			t.Fatalf("run %d should save one more file: %v\n%s", i, err, out)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Fatalf("want 3 saved files, got %d", len(entries))
	}
}

func TestReconcileFailsWhenPollFails(t *testing.T) {
	f := setupFake(t, 5)
	if _, se, err := runHunt(t, "", "download", "https://youtube.com/watch?v=pollfail", "--no-wait", "--json"); err != nil {
		t.Fatalf("no-wait download: %v %s", err, se)
	}
	f.mu.Lock()
	f.pollFail = true
	f.mu.Unlock()
	out, _, err := runHunt(t, "", "reconcile", "--json")
	if err == nil || ExitCode(err) != 5 {
		t.Fatalf("reconcile must exit 5 when a poll fails, got %v", err)
	}
	var rc reconcileOutput
	if jerr := json.Unmarshal([]byte(out), &rc); jerr != nil || len(rc.FetchFailures) != 1 {
		t.Fatalf("the report must still be printed: %v\n%s", jerr, out)
	}
}

func TestDataSourceIsHonored(t *testing.T) {
	f := setupFake(t, 5)
	url := "https://youtube.com/watch?v=okvideo1"
	out, se, err := runHunt(t, "", "preflight", url, "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("preflight local: %v %s", err, se)
	}
	var pf preflightOutput
	if err := json.Unmarshal([]byte(out), &pf); err != nil || len(pf.Kept)+len(pf.Dropped) != 0 || len(pf.FetchFailures) != 1 {
		t.Fatalf("an uncached URL stays unchecked in local mode: %v\n%s", err, out)
	}
	if f.metaCalls != 0 || f.usageCalls != 0 {
		t.Fatalf("--data-source local must not call HuntAPI: meta=%d usage=%d", f.metaCalls, f.usageCalls)
	}
	preflightDecision(t, url) // caches the metadata
	before := f.metaCalls
	preflightDecision(t, url, "--data-source", "live")
	if f.metaCalls != before+1 {
		t.Fatalf("--data-source live must ask again: %d -> %d", before, f.metaCalls)
	}
	usage := f.usageCalls
	if _, se, err := runHunt(t, "", "spend", "--data-source", "local", "--json"); err != nil {
		t.Fatalf("spend local: %v %s", err, se)
	}
	if f.usageCalls != usage {
		t.Fatal("spend --data-source local must not call /v1/usage")
	}
	if _, _, err := runHunt(t, "", "spend", "--data-source", "live", "--no-live"); err == nil {
		t.Fatal("--no-live with --data-source live must be a usage error")
	}
}
