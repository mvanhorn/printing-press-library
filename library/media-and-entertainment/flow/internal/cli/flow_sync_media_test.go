// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

const (
	dlProjectB = "22222222-3333-4444-8555-666666666666"
	dlProjectC = "33333333-4444-4555-8666-777777777777"
)

// newSyncFakeFlow answers UpteDb with two projects and Zzl0ze per project;
// project B's listing fails with a 404 (not retried by the client).
func newSyncFakeFlow(t *testing.T) *atomic.Int32 {
	var listings atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != flowrpc.BatchPath {
			w.WriteHeader(404)
			return
		}
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			_ = json.NewEncoder(w).Encode(flowrpc.ProjectPage{Projects: []flowrpc.Project{
				{ID: dlProjectB, Title: "Harbor", CreatedAt: "2026-12-01T10:00:00Z"},
				{ID: dlProjectC, Title: "Mugs", CreatedAt: "2026-12-02T10:00:00Z"},
			}})
		case "Zzl0ze":
			listings.Add(1)
			pid := r.URL.Query().Get("project_id")
			if pid == dlProjectB {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"error":{"code":5,"status":"NOT_FOUND","message":"no such project"}}`)
				return
			}
			_ = json.NewEncoder(w).Encode([]flowrpc.Media{
				{ID: dlWfVideo, WorkflowID: dlWfVideo, Kind: "video", Status: "done", StatusCode: 3, Model: "veo_3_1_fast"},
				{ID: dlWfImage, WorkflowID: dlWfImage, Kind: "image"},
			})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("FLOW_BASE_URL", srv.URL)
	return &listings
}

func TestSyncAlsoListsProjectMedia(t *testing.T) {
	testenv.Isolate(t)
	listings := newSyncFakeFlow(t)
	out, errOut, err := runFlowCLIA(t, "sync", "--json", "--no-learn")
	if err != nil {
		t.Fatalf("sync: %v\nstdout:%s\nstderr:%s", err, out, errOut)
	}
	if listings.Load() != 2 {
		t.Fatalf("Zzl0ze calls = %d, want one per stored project (2)", listings.Load())
	}
	var summary struct {
		TotalRecords int             `json:"total_records"`
		Media        mediaSyncReport `json:"media"`
	}
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatalf("stdout is not one JSON summary: %v\n%s", err, out)
	}
	if summary.TotalRecords != 2 || summary.Media.Projects != 2 || summary.Media.Listed != 1 || summary.Media.Media != 2 || summary.Media.Errored != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(summary.Media.FetchFailures) != 1 || summary.Media.FetchFailures[0].ProjectID != dlProjectB {
		t.Fatalf("fetch_failures = %+v, want project B", summary.Media.FetchFailures)
	}
	for _, want := range []string{`"resource":"media","parent":"` + dlProjectC + `","fetched":2`, `"event":"sync_error","resource":"media","parent":"` + dlProjectB, `"event":"sync_complete","resource":"media"`} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("stderr events missing %s:\n%s", want, errOut)
		}
	}
	s, err := store.OpenReadOnly(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	var project string
	if err := s.DB().QueryRow(`SELECT COUNT(*), MAX(project_id) FROM media`).Scan(&n, &project); err != nil {
		t.Fatal(err)
	}
	if n != 2 || project != dlProjectC {
		t.Fatalf("media rows = %d (project %q), want 2 rows of project C", n, project)
	}
}

func TestSyncMediaOptOutAndCap(t *testing.T) {
	testenv.Isolate(t)
	listings := newSyncFakeFlow(t)
	if _, _, err := runFlowCLIA(t, "sync", "--json", "--no-learn", "--media=false"); err != nil {
		t.Fatalf("sync --media=false: %v", err)
	}
	if listings.Load() != 0 {
		t.Fatalf("--media=false still listed media %d times", listings.Load())
	}
	_, errOut, err := runFlowCLIA(t, "sync", "--json", "--no-learn", "--max-projects", "1")
	if err != nil {
		t.Fatalf("sync --max-projects 1: %v", err)
	}
	if listings.Load() != 1 || !strings.Contains(errOut, "max_projects_cap_hit") {
		t.Fatalf("cap: listings=%d stderr=%s", listings.Load(), errOut)
	}
	// Newest project first: C (2026-12-02) is the one listed.
	if !strings.Contains(errOut, `"parent":"`+dlProjectC+`","fetched":2`) {
		t.Fatalf("expected newest project listed first:\n%s", errOut)
	}
}

func TestSyncDryRunListsNothing(t *testing.T) {
	testenv.Isolate(t)
	listings := newSyncFakeFlow(t)
	out, _, err := runFlowCLIA(t, "sync", "--dry-run", "--json")
	if err != nil {
		t.Fatalf("sync --dry-run: %v", err)
	}
	if listings.Load() != 0 || !strings.Contains(out, `"dry_run":true`) {
		t.Fatalf("dry-run listed media or printed %s", out)
	}
}

func TestMergeMediaReport(t *testing.T) {
	r := mediaSyncReport{Projects: 1, Listed: 1, FetchFailures: []mediaSyncFailure{}}
	got := mergeMediaReport([]byte(`{"total_records":3}`), r, &rootFlags{})
	if !strings.Contains(string(got), `"media"`) || !strings.Contains(string(got), `"total_records": 3`) {
		t.Fatalf("plain merge: %s", got)
	}
	got = mergeMediaReport([]byte(`{"meta":{"source":"live"},"results":{"total_records":3}}`), r, &rootFlags{agent: true})
	var env struct {
		Results map[string]json.RawMessage `json:"results"`
	}
	if json.Unmarshal(got, &env) != nil || env.Results["media"] == nil {
		t.Fatalf("envelope merge: %s", got)
	}
	if got := mergeMediaReport([]byte(`{"a":1}`), r, &rootFlags{selectFields: "a"}); string(got) != `{"a":1}` {
		t.Fatalf("--select output must be untouched: %s", got)
	}
}
