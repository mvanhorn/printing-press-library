// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Regression tests for the Greptile P1 findings. Each fails against the
// code before its fix.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

const fix3Media = "e1111111-1111-4111-8111-111111111111"

// fix3ListingFlow is a TLS fake of flow.google.com whose Zzl0ze reply lists
// one media item of fixProjectA.
func fix3ListingFlow(t *testing.T) *httptest.Server {
	t.Helper()
	payload, _ := json.Marshal([]any{nil, []any{
		[]any{fix3Media, nil, nil, []any{"Harbor clip", []any{1766000000, 0}, false, nil, fix3Media}, fixProjectA},
	}, nil})
	row, _ := json.Marshal([]any{[]any{"wrb.fr", "Zzl0ze", string(payload), nil}})
	reply := ")]}'\n\n" + strconv.Itoa(len(row)) + "\n" + string(row) + "\n"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			io.WriteString(w, `<html><script>window.WIZ_global_data = {"SNlM0e":"tok","FdrFJe":"sid-1","cfb2h":"boq_label"};</script></html>`)
		case r.Method == http.MethodPost && r.URL.Path == flowrpc.BatchPath:
			io.WriteString(w, reply)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fix3ListThroughHook runs one Zzl0ze listing through flowrpc.Transport with
// the CLI's recorder as OnResult, as the client hook wires it.
func fix3ListThroughHook(t *testing.T, srv *httptest.Server) {
	t.Helper()
	tr := flowrpc.NewTransport(srv.Client().Transport)
	tr.Host = strings.TrimPrefix(srv.URL, "https://")
	tr.OnResult = recordFlowResult
	hc := &http.Client{Transport: tr}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+flowrpc.BatchPath+"?rpcids=Zzl0ze", strings.NewReader(`{"project_id":"`+fixProjectA+`"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), fix3Media) {
		t.Fatalf("listing = %d %s", resp.StatusCode, body)
	}
}

func fix3DBFiles(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasSuffix(p, ".db") || strings.Contains(filepath.Base(p), ".db-")) {
			found = append(found, p)
		}
		return nil
	})
	return found
}

// P1-1: with FLOW_NO_LOCAL_DATA=1 a successful listing through the
// transport hook opens no store: no database file, no rows, no warning.
func TestNoLocalDataStopsRecorderBeforeOpen(t *testing.T) {
	home := testenv.Isolate(t)
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	var warn bytes.Buffer
	flowRecorder.warnOut = &warn
	srv := fix3ListingFlow(t)

	t.Setenv(noLocalDataEnvVar, "1")
	fix3ListThroughHook(t, srv)
	saveCatalogSnapshot([]flowrpc.Model{{Name: "m"}})
	if err := recordHandoffEvents(&QueueFile{ProjectID: fixProjectA, Items: []QueueItem{{ID: "x"}}}, []int{0}, "2026-12-21T10:00:00Z"); err != nil {
		t.Fatalf("handoff events under the opt-out: %v", err)
	}
	if files := fix3DBFiles(t, home); len(files) != 0 {
		t.Fatalf("FLOW_NO_LOCAL_DATA=1 still created %v", files)
	}
	if warn.Len() != 0 {
		t.Fatalf("opt-out printed a warning: %q", warn.String())
	}

	// Control: without the opt-out the same listing is recorded.
	t.Setenv(noLocalDataEnvVar, "")
	fix3ListThroughHook(t, srv)
	resetFlowRecorderForTest()
	s, err := store.OpenReadOnly(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatalf("control run stored nothing: %v", err)
	}
	defer s.Close()
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM media WHERE id = ?`, fix3Media).Scan(&n); err != nil || n != 1 {
		t.Fatalf("control media rows = %d, %v", n, err)
	}
}

// P1-2: two failed 24-credit generations between snapshots 50 and 26.
// Neither is known to be charged, so neither may be subtracted from the
// other's drop: both are "maybe", never "no".
func TestReconcileFailedOthersInGapAreMaybe(t *testing.T) {
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ref := "2026-12-22T18:00:00Z"
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	cat := newPriceCatalog(testCatalog())
	media := []flowrpc.Media{
		{ID: "f1111111-1111-4111-8111-111111111111", ProjectID: fixProjectA, Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "status_7", CreatedAt: at(time.Hour)},
		{ID: "f2222222-2222-4222-8222-222222222222", ProjectID: fixProjectA, Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "status_7", CreatedAt: at(70 * time.Minute)},
	}
	if c, ok := mediaCost(cat, media[0].Model, "video", "max"); !ok || c != 24 {
		t.Fatalf("fixture price = %d %v, want 24", c, ok)
	}
	snaps := []CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 26, ref)}
	opts := reconcileOptions{Now: base.Add(24 * time.Hour), Stale: 30 * time.Minute, MaxGap: 6 * time.Hour, Tier: "max",
		Projects: []string{fixProjectA}, Listed: map[string]time.Time{fixProjectA: base.Add(3 * time.Hour)}}
	rows := reconcileGenerations(media, snaps, cat, opts)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for i, r := range rows {
		other := media[1-i].ID
		if r.Charged != "maybe" || !strings.Contains(r.Reason, "uncertain charge") || !strings.Contains(r.Reason, other) {
			t.Fatalf("%s = %s (%s), want maybe naming %s", r.ID, r.Charged, r.Reason, other)
		}
	}
}

// P1-3: a store write that fails during sync is not a silent warning: the
// project counts as errored, only media actually saved count as synced, and
// sync exits non-zero with the store error.
func TestSyncStoreFailureIsCountedAndFails(t *testing.T) {
	testenv.Isolate(t)
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	item := func(id, pid string) flowrpc.Media {
		return flowrpc.Media{ID: id, ProjectID: pid, Kind: "image", CreatedAt: "2026-12-21T10:00:00Z"}
	}
	listings := map[string][]flowrpc.Media{
		fixProjectA: {item("a1111111-1111-4111-8111-111111111111", fixProjectA), item("a2222222-2222-4222-8222-222222222222", fixProjectA)},
		fixProjectB: {item("b1111111-1111-4111-8111-111111111111", fixProjectB), item("b2222222-2222-4222-8222-222222222222", fixProjectB), item("b3333333-3333-4333-8333-333333333333", fixProjectB)},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			_ = json.NewEncoder(w).Encode(flowrpc.ProjectPage{Projects: []flowrpc.Project{{ID: fixProjectA, Title: "A"}, {ID: fixProjectB, Title: "B"}}})
		case "Zzl0ze":
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			pid, _ := in["project_id"].(string)
			if pid == "" {
				pid = r.URL.Query().Get("project_id")
			}
			_ = json.NewEncoder(w).Encode(listings[pid])
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	orig := saveProjectListing
	t.Cleanup(func() { saveProjectListing = orig })
	calls, firstPID := 0, ""
	saveProjectListing = func(pid string, items []flowrpc.Media, now time.Time) (int, error) {
		calls++
		if calls == 1 {
			firstPID = pid
			return orig(pid, items, now)
		}
		return 1, errors.New("database or disk is full")
	}
	stdout, _, err := runFlowCLIA(t, "sync", "--json", "--no-learn")
	if err == nil {
		t.Fatalf("sync with a failed store write exited 0:\n%s", stdout)
	}
	if ExitCode(err) == 0 || !strings.Contains(err.Error(), "database or disk is full") {
		t.Fatalf("exit %d: %v", ExitCode(err), err)
	}
	var out struct {
		Results struct {
			Media mediaSyncReport `json:"media"`
		} `json:"results"`
		Media *mediaSyncReport `json:"media"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", jerr, stdout)
	}
	r := out.Results.Media
	if out.Media != nil {
		r = *out.Media
	}
	first := len(listings[firstPID])
	if calls != 2 || r.Errored != 1 || r.Listed != 1 || r.Media != first+1 {
		t.Fatalf("report = %+v (calls %d), want 1 listed, 1 errored, %d saved media", r, calls, first+1)
	}
	if len(r.FetchFailures) != 1 || !strings.Contains(r.FetchFailures[0].Error, "local store") {
		t.Fatalf("failures = %+v", r.FetchFailures)
	}
}
