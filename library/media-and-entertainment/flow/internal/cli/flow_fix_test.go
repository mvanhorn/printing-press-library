// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Regression tests for the phase 4.95 review findings (S* security, C*
// correctness). Each fails against the code before its fix.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/platform"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

const (
	fixProjectA = "5a5a5a5a-1111-4111-8111-111111111111"
	fixProjectB = "5b5b5b5b-2222-4222-8222-222222222222"
	fixWF       = "5c5c5c5c-3333-4333-8333-333333333333"
)

// S1: with the default allowlist, only https flow-content.google media URLs
// are fetched, and no cookie is ever sent even if a jar is configured.
func TestDownloadFetchAllowlistAndNoCookies(t *testing.T) {
	var cookies int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			cookies++
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(dlFakePNG)
	}))
	defer srv.Close()
	d := &mediaDownloader{out: t.TempDir(), http: newMediaDownloadClient()}
	for _, src := range []string{srv.URL + "/image/x", "https://evil.example/video/x", "http://flow-content.google/video/x", "https://flow-content.google.evil.com/video/x"} {
		_, _, _, err := d.fetch(context.Background(), src, d.out, fixWF, "image", 1<<20)
		if err == nil || !strings.Contains(err.Error(), "refusing download URL") {
			t.Fatalf("%s: err = %v, want refused", src, err)
		}
	}
	// Allowed host, but the downloader's client carries a jar: still no cookies.
	allowTestMediaHost(t, srv.URL)
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(srv.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: "SID", Value: "secret"}})
	hc := newMediaDownloadClient()
	hc.Jar = jar
	d.http = hc
	if _, _, _, err := d.fetch(context.Background(), srv.URL+"/image/x", d.out, fixWF, "image", 1<<20); err != nil {
		t.Fatal(err)
	}
	if cookies != 0 {
		t.Fatalf("download sent cookies %d time(s)", cookies)
	}
}

// S2: the file-writing commands are ordinary writes for MCP, and a JSON
// file that is not a queue is refused instead of being rewritten.
func TestFileWritersAreNotLocalWriteAndQueueLoadIsStrict(t *testing.T) {
	testenv.Isolate(t)
	root := RootCmd()
	for _, path := range [][]string{{"queue", "add"}, {"queue", "handoff"}, {"media", "download"}} {
		c, _, err := root.Find(path)
		if err != nil || c == nil {
			t.Fatalf("%v not found", path)
		}
		if _, ok := c.Annotations["mcp:local-write"]; ok {
			t.Fatalf("%v still carries mcp:local-write", path)
		}
		if c.Annotations["mcp:read-only"] == "true" {
			t.Fatalf("%v is marked read-only", path)
		}
	}
	other := filepath.Join(t.TempDir(), "package.json")
	if err := os.WriteFile(other, []byte(`{"name":"app","dependencies":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadQueueFile(other); err == nil || !strings.Contains(err.Error(), "not a flow queue file") {
		t.Fatalf("non-queue JSON loaded: %v", err)
	}
	_, _, err := runCLI(t, "queue", "add", other, "--kind", "image", "--model", "m", "--prompt", "p")
	if err == nil {
		t.Fatal("queue add rewrote a non-queue file")
	}
	if b, _ := os.ReadFile(other); string(b) != `{"name":"app","dependencies":{}}` {
		t.Fatalf("non-queue file changed: %s", b)
	}
}

// S3: a server-supplied project id is a path segment only when it is a UUID.
func TestMediaProjectDirRejectsTraversal(t *testing.T) {
	out := t.TempDir()
	for _, p := range []string{"../../etc", "/abs", "a/b", ""} {
		if got := mediaProjectDir(out, p); got != filepath.Join(out, "unknown-project") {
			t.Fatalf("mediaProjectDir(%q) = %s", p, got)
		}
	}
	if got := mediaProjectDir(out, fixProjectA); got != filepath.Join(out, fixProjectA) {
		t.Fatalf("uuid project dir = %s", got)
	}
	if insideDir(out, filepath.Join(out, "..", "x")) || !insideDir(out, filepath.Join(out, fixProjectA, "f.mp4")) {
		t.Fatal("insideDir wrong")
	}
}

// S4: --open is refused when the MCP server spawned the process.
func TestHandoffOpenRefusedUnderMCPChild(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv(cliutil.MCPChildEnvVar, "1")
	path := writeHandoffTestQueue(t, fixProjectA)
	out, _, err := runFlowCLIA(t, "queue", "handoff", path, "--open", "--json")
	if err != nil {
		t.Fatalf("refusal must exit 0: %v", err)
	}
	if !strings.Contains(out, `"refused":true`) {
		t.Fatalf("no refusal under the MCP child: %s", out)
	}
	if q, _ := loadQueueFile(path); q.Items[0].Status != QueuePending {
		t.Fatal("refused handoff marked items")
	}
}

// S5: a queue file's project id must be a UUID; the project URL never
// carries anything else.
func TestQueueProjectIDValidated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"project_id":"../../evil?x=1","items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadQueueFile(path); err == nil || !strings.Contains(err.Error(), "not a Flow project id") {
		t.Fatalf("bad project id loaded: %v", err)
	}
	if u := flowProjectURL("../x"); u != flowrpc.Origin+"/" {
		t.Fatalf("flowProjectURL = %s", u)
	}
	if u := flowProjectURL(fixProjectA); u != flowrpc.Origin+"/project/"+fixProjectA {
		t.Fatalf("flowProjectURL = %s", u)
	}
}

// S6: control characters in queue or server text never reach the terminal.
func TestHumanOutputStripsControlChars(t *testing.T) {
	if got := sanitizeTerm("a\x1b[31mred\x9b2J\x07\tok\n"); got != "a[31mred2J\tok\n" {
		t.Fatalf("sanitizeTerm = %q", got)
	}
	testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "q.json")
	q := &QueueFile{ProjectID: fixProjectA, Items: []QueueItem{{ID: "x", Kind: "video", Model: "m", Count: 1, Prompt: "evil \x1b]0;pwned\x07 prompt", Status: QueuePending}}}
	if err := saveQueueFile(path, q); err != nil {
		t.Fatal(err)
	}
	out, _, err := runCLI(t, "queue", "handoff", path, "--dry-run", "--human-friendly")
	t.Cleanup(func() { humanFriendly = false })
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out, "\x1b\x07") || !strings.Contains(out, "evil ]0;pwned prompt") {
		t.Fatalf("control characters printed: %q", out)
	}
}

// S7: signed URLs are not stored (even over a row an older build stored),
// and download errors name only the host.
func TestSignedURLsNotStoredOrPrinted(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	old, _ := json.Marshal(map[string]any{"id": fixWF, "kind": "video", "video_url": "https://flow-content.google/video/x?sig=OLD"})
	if err := s.UpsertMedia(old); err != nil {
		t.Fatal(err)
	}
	if err := saveMedia(s, flowrpc.Media{ID: fixWF, Kind: "video", Status: "done", VideoURL: "https://flow-content.google/video/x?sig=NEW", PosterURL: "https://lh3.googleusercontent.com/p?sig=P"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT data FROM media`, `SELECT data FROM resources WHERE resource_type = 'media'`} {
		rows, err := s.DB().Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var data string
			_ = rows.Scan(&data)
			if strings.Contains(data, "sig=") {
				rows.Close()
				t.Fatalf("%s kept a signed URL: %s", q, data)
			}
		}
		rows.Close()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer srv.Close()
	allowTestMediaHost(t, srv.URL)
	d := &mediaDownloader{out: t.TempDir(), http: newMediaDownloadClient()}
	_, _, _, err := d.fetch(context.Background(), srv.URL+"/video/x?sig=SECRET", d.out, fixWF, "video", 1<<20)
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("HTTP error = %v", err)
	}
	srv.Close() // now a transport error, whose *url.Error carries the URL
	_, _, _, err = d.fetch(context.Background(), srv.URL+"/video/x?sig=SECRET", d.out, fixWF, "video", 1<<20)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("transport error leaks the signed URL: %v", err)
	}
}

// S8: a body past the cap fails the item; the per-item deadline applies;
// the download client has a response-header timeout.
func TestDownloadCapDeadlineAndHeaderTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(500 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(dlFakePNG) // 308 bytes, no Content-Length check below the cap
	}))
	defer srv.Close()
	allowTestMediaHost(t, srv.URL)
	d := &mediaDownloader{out: t.TempDir(), http: newMediaDownloadClient()}
	_, _, _, err := d.fetch(context.Background(), srv.URL+"/big", d.out, fixWF, "image", 100)
	if err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("over-cap body = %v, want a cap failure", err)
	}
	if entries, _ := os.ReadDir(d.out); len(entries) != 0 {
		t.Fatalf("over-cap item left files: %v", entries)
	}
	d.timeout = 50 * time.Millisecond
	d.status = func(ctx context.Context, id string) (flowrpc.Media, error) {
		return flowrpc.Media{ID: id, Kind: "image", ProjectID: fixProjectA, ImageURL: srv.URL + "/slow"}, nil
	}
	item, err := d.download(context.Background(), mediaTarget{WorkflowID: fixWF, Kind: "image"})
	if err == nil || item.Result != "failed" || !strings.Contains(item.Reason, "deadline") {
		t.Fatalf("slow item = %+v %v, want the per-item deadline", item, err)
	}
	tr, ok := newMediaDownloadClient().Transport.(*http.Transport)
	if !ok || tr.ResponseHeaderTimeout <= 0 || newMediaDownloadClient().Jar != nil {
		t.Fatal("download client must be a plain transport with a header timeout and no jar")
	}
}

// S9 is documentation; C1: the gap scan sees every stored generation (not
// only the --project/--since set), and "yes" needs every project re-listed
// after the after-snapshot.
func TestReconcileGapScanAndListingFreshness(t *testing.T) {
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ref := "2026-12-22T18:00:00Z"
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	cat := newPriceCatalog(testCatalog())
	audited := []flowrpc.Media{{ID: "m1", ProjectID: fixProjectA, Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}}
	other := flowrpc.Media{ID: "m2", ProjectID: fixProjectB, Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "done", CreatedAt: at(90 * time.Minute)}
	snaps := []CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 26, ref)}
	opts := reconcileOptions{Now: base.Add(24 * time.Hour), Stale: 30 * time.Minute, MaxGap: 6 * time.Hour, Tier: "max",
		All: append(append([]flowrpc.Media{}, audited...), other)}
	rows := reconcileGenerations(audited, snaps, cat, opts)
	if len(rows) != 1 || rows[0].Charged != "no" || rows[0].Evidence.OtherGenerations != 1 {
		t.Fatalf("spend in another project must explain the drop: %+v", rows)
	}
	// Round 3: A's generation failed while B's succeeded in the same gap,
	// but B's generation was never stored and only A was re-listed. The
	// drop equals A's price, yet B's unseen spend could explain it: every
	// stored project must be re-listed before "yes".
	opts.All = audited
	opts.Projects = []string{fixProjectA, fixProjectB}
	opts.Listed = map[string]time.Time{fixProjectA: base.Add(3 * time.Hour)}
	rows = reconcileGenerations(audited, snaps, cat, opts)
	if rows[0].Charged != "maybe" || !strings.Contains(rows[0].Reason, "1 of 2 stored projects were not re-listed") || !strings.Contains(rows[0].Reason, "sync --max-projects 50") {
		t.Fatalf("unlisted project = %s (%s), want maybe naming the stale count and sync --max-projects 50", rows[0].Charged, rows[0].Reason)
	}
	opts.Listed[fixProjectB] = base.Add(time.Hour) // listed, but before the after-snapshot
	if rows = reconcileGenerations(audited, snaps, cat, opts); rows[0].Charged != "maybe" {
		t.Fatalf("stale listing = %s (%s)", rows[0].Charged, rows[0].Reason)
	}
	opts.Listed[fixProjectB] = base.Add(3 * time.Hour)
	if rows = reconcileGenerations(audited, snaps, cat, opts); rows[0].Charged != "yes" {
		t.Fatalf("fresh listings = %s (%s)", rows[0].Charged, rows[0].Reason)
	}
}

// C1 end to end: a listing recorded by the recorder is what reconcile reads.
func TestRecorderRecordsListingTime(t *testing.T) {
	testenv.Isolate(t)
	t.Cleanup(resetFlowRecorderForTest)
	recordFlowResult("Zzl0ze", "", map[string]any{"project_id": fixProjectA}, []byte(`[{"id":"`+fixWF+`","kind":"image"}]`))
	resetFlowRecorderForTest()
	s, err := store.OpenReadOnly(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	listed, err := loadMediaListings(s)
	if err != nil || listed[fixProjectA].IsZero() {
		t.Fatalf("listing time not recorded: %v %v", listed, err)
	}
}

// C16: --limit keeps the newest audited rows.
func TestReconcileLimitKeepsNewest(t *testing.T) {
	rows := []reconcileRow{{ID: "old"}, {ID: "mid"}, {ID: "new"}}
	var warn bytes.Buffer
	got := newestReconcileRows(rows, 2, &warn)
	if len(got) != 2 || got[0].ID != "mid" || got[1].ID != "new" || !strings.Contains(warn.String(), "newest 2 of 3") {
		t.Fatalf("rows = %+v (%s)", got, warn.String())
	}
}

// C3: an image poll with no status is done, not in flight.
func TestWatchImageWithoutStatusIsDone(t *testing.T) {
	if got := polledStatus(flowrpc.Media{Kind: "image"}, ""); got != "done" {
		t.Fatalf("image kind = %q", got)
	}
	if got := polledStatus(flowrpc.Media{Kind: "video", ImageURL: "https://flow-content.google/image/x"}, "submitted"); got != "done" {
		t.Fatalf("image url = %q", got)
	}
	if got := polledStatus(flowrpc.Media{Kind: "video"}, "running"); got != "running" {
		t.Fatalf("video without status = %q, want the last status", got)
	}
}

// C4: throttling is recognized by type, not by "429" in the text, and the
// typed error survives to the exit code.
func TestRateLimitDetectionIsTyped(t *testing.T) {
	rl := &platform.RateLimitedError{Cause: &cliutil.RateLimitError{URL: "x"}}
	if !isRateLimited(fmt.Errorf("wrapped: %w", rl)) || !isRunStoppingError(rl) {
		t.Fatal("RateLimitedError not recognized")
	}
	if !isRateLimited(&client.APIError{StatusCode: 429}) {
		t.Fatal("APIError 429 not recognized")
	}
	if isRateLimited(errors.New("prompt mentions HTTP 429 and status 429")) {
		t.Fatal("an error whose text contains 429 is not throttling")
	}
	if ExitCode(classifyAPIErrorOnly(rl)) != ExitCode(rateLimitErr(rl)) {
		t.Fatal("rate-limit exit code lost")
	}
}

// C5: a handed-off item is one submit for the 90 s / 120 s windows; its
// output count matters only for the images-per-day window.
func TestPaceHandoffOneSubmitPerItem(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	var handoffs []paceEvent
	for i := 0; i < 3; i++ {
		handoffs = append(handoffs, paceEvent{At: now.Add(-time.Duration(i*10+1) * time.Second), Image: true, Outputs: 4})
	}
	r := computePace(nil, handoffs, now)
	if r.Windows[0].Count != 3 || r.Windows[1].Count != 3 || r.Windows[2].Count != 12 || r.Risk != "low" {
		t.Fatalf("windows = %+v risk %s, want 3 submits and 12 images", r.Windows, r.Risk)
	}
	found := false
	for _, n := range r.Notes {
		found = found || strings.Contains(n, "handed off, actual submit time unknown")
	}
	if !found {
		t.Fatalf("notes = %v", r.Notes)
	}
}

// C7: the recorder writes to the --db path, keeps one store per process,
// and warns once on failure.
func TestRecorderHonoursDBPathAndWarnsOnce(t *testing.T) {
	testenv.Isolate(t)
	t.Cleanup(resetFlowRecorderForTest)
	custom := filepath.Join(t.TempDir(), "custom.db")
	setFlowRecorderDBPath(custom)
	recordFlowResult("nzlxg", "", nil, []byte(`{"balance":77}`))
	recordFlowResult("nzlxg", "", nil, []byte(`{"balance":76}`))
	first := flowRecorder.store
	if first == nil || flowRecorder.path != custom {
		t.Fatalf("recorder store = %v at %q", first, flowRecorder.path)
	}
	resetFlowRecorderForTest()
	s, err := store.OpenReadOnly(custom)
	if err != nil {
		t.Fatal(err)
	}
	snaps, _ := loadCreditSnapshots(s)
	s.Close()
	if len(snaps) != 2 || snaps[0].Balance != 77 {
		t.Fatalf("snapshots in --db = %+v", snaps)
	}
	if _, err := os.Stat(defaultDBPath("flow-pp-cli")); !os.IsNotExist(err) {
		t.Fatal("recorder wrote the default store despite --db")
	}
	var warn bytes.Buffer
	flowRecorder.warnOut = &warn
	setFlowRecorderDBPath(filepath.Join(t.TempDir(), "missing-dir", "sub", "x.db\x00"))
	recordFlowResult("nzlxg", "", nil, []byte(`{"balance":1}`))
	recordFlowResult("nzlxg", "", nil, []byte(`{"balance":2}`))
	if n := strings.Count(warn.String(), "warning:"); n != 1 {
		t.Fatalf("warnings = %d (%q), want exactly 1", n, warn.String())
	}
}

// C13: as29s does not overwrite a stored trash flag, and download refuses
// an argument id the store knows is trashed.
func TestArchivedFlagSurvivesStatusReads(t *testing.T) {
	testenv.Isolate(t)
	f := newDLFakeFlow(t)
	s := seedStore(t)
	trashed := true
	seedMedia(t, s, flowrpc.Media{ID: dlWfVideo, WorkflowID: dlWfVideo, ProjectID: dlProjectA, Kind: "video", Status: "done", Archived: &trashed})
	seedMedia(t, s, flowrpc.Media{ID: dlWfVideo, WorkflowID: dlWfVideo, ProjectID: dlProjectA, Kind: "video", Status: "done"}) // an as29s read
	media, _ := loadLocalMedia(s, mediaFilter{})
	if len(media) != 1 || !isArchived(media[0]) {
		t.Fatalf("status read cleared the trash flag: %+v", media)
	}
	s.Close()
	out, _, err := runFlowCLIA(t, "media", "download", dlWfVideo, "--out", t.TempDir(), "--json")
	if err == nil {
		t.Fatalf("download of a trashed item succeeded: %s", out)
	}
	v := decodeDLView(t, out)
	if v.Failed != 1 || !strings.Contains(v.Items[0].Reason, "trash") || f.downloads.Load() != 0 {
		t.Fatalf("trashed item = %+v (downloads %d)", v.Items, f.downloads.Load())
	}
}

// C14: a held lock refuses a second writer; a save refuses when the file's
// revision moved since load.
func TestQueueLockAndRevisionCheck(t *testing.T) {
	testenv.Isolate(t)
	path := writeHandoffTestQueue(t, fixProjectA)
	var inner error
	ran, err := cliutil.TryWithFileLock(path, func() error {
		_, _, inner = runCLI(t, "queue", "add", path, "--kind", "image", "--model", "m", "--prompt", "p")
		return nil
	})
	if !ran || err != nil || inner == nil || !strings.Contains(inner.Error(), "being changed by another") {
		t.Fatalf("locked queue add = %v (ran %v, %v)", inner, ran, err)
	}
	q, _ := loadQueueFile(path)
	q2, _ := loadQueueFile(path)
	if err := saveQueueFile(path, q2); err != nil {
		t.Fatal(err)
	}
	q.Name = "stale"
	if err := saveQueueFile(path, q); err == nil || !strings.Contains(err.Error(), "changed on disk") {
		t.Fatalf("stale save = %v, want refused", err)
	}
	if cur, _ := loadQueueFile(path); cur.Name == "stale" {
		t.Fatal("stale save overwrote the file")
	}
}

// C15: queue saves keep the file's mode (new files 0644); downloads are 0644.
func TestFileModes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.json")
	q := &QueueFile{Items: []QueueItem{}}
	if err := saveQueueFile(path, q); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o644 {
		t.Fatalf("new queue mode = %v", st.Mode().Perm())
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveQueueFile(path, q); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("saved queue mode = %v, want the existing 0600", st.Mode().Perm())
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(dlFakePNG) }))
	defer srv.Close()
	allowTestMediaHost(t, srv.URL)
	d := &mediaDownloader{out: dir, http: newMediaDownloadClient()}
	p, _, _, err := d.fetch(context.Background(), srv.URL+"/image/x", filepath.Join(dir, fixProjectA), fixWF, "image", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o644 {
		t.Fatalf("download mode = %v", st.Mode().Perm())
	}
}

// C17: when every project listing fails, the exit code is the first
// failure's typed one (auth here), not a generic API error.
func TestSyncAllListingsFailKeepsTypedExit(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			_ = json.NewEncoder(w).Encode(flowrpc.ProjectPage{Projects: []flowrpc.Project{{ID: fixProjectA, Title: "A"}, {ID: fixProjectB, Title: "B"}}})
		case "Zzl0ze":
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"code":16,"status":"UNAUTHENTICATED","message":"signed out"}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	_, _, err := runFlowCLIA(t, "sync", "--json", "--no-learn")
	if err == nil {
		t.Fatal("sync with every listing failing must fail")
	}
	if want := ExitCode(authErr(errors.New("x"))); ExitCode(err) != want {
		t.Fatalf("exit %d (%v), want auth exit %d", ExitCode(err), err, want)
	}
}

// C18: one rpc path helper on flowrpc.BatchPath, one media key helper.
func TestSharedHelpers(t *testing.T) {
	if rpcPath("as29s") != flowrpc.BatchPath+"?rpcids=as29s" {
		t.Fatal(rpcPath("as29s"))
	}
	if mediaKey(flowrpc.Media{ID: "i", WorkflowID: "w"}) != "w" || mediaKey(flowrpc.Media{ID: "i"}) != "i" || firstNonEmpty("", "b") != "b" {
		t.Fatal("helpers")
	}
}
