// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil/testenv"
)

// fakeHunt is a minimal in-memory HuntAPI: downloads queue a job that runs
// on the first poll and completes on the second.
type fakeHunt struct {
	mu         sync.Mutex
	srv        *httptest.Server
	submits    int
	polls      map[string]int
	queries    map[string]string
	kinds      map[string]string
	remaining  int
	used       int
	noFile     bool             // complete jobs with success=false and no file
	jobID      func(int) string // custom job ids (path tests)
	pollFail   bool             // job polls answer 400
	metaCalls  int
	usageCalls int
}

func newFakeHunt(t *testing.T, remaining int) *fakeHunt {
	t.Helper()
	f := &fakeHunt{polls: map[string]int{}, queries: map[string]string{}, kinds: map[string]string{}, remaining: remaining}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/video/download", f.submit)
	mux.HandleFunc("/v1/audio/download", f.submit)
	mux.HandleFunc("/v1/jobs/", f.job)
	mux.HandleFunc("/v1/media/metadata", f.metadata)
	mux.HandleFunc("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.usageCalls++
		fmt.Fprintf(w, `{"remaining":%d,"total_used":%d,"renewal_date":"2099-01-01"}`, f.remaining, f.used)
	})
	mux.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fake media bytes"))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeHunt) submit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.remaining <= 0 {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":"Insufficient credits"}`))
		return
	}
	f.submits++
	f.remaining--
	f.used++
	id := fmt.Sprintf("job-%d", f.submits)
	if f.jobID != nil {
		id = f.jobID(f.submits)
	}
	f.queries[id], _ = body["query"].(string)
	f.kinds[id] = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/"), "/download")
	fmt.Fprintf(w, `{"job_id":%q}`, id)
}

func (f *fakeHunt) job(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.queries[id]
	if f.pollFail {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"poll refused"}`))
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"Job not found"}`))
		return
	}
	f.polls[id]++
	args := map[string]any{"query": q}
	job := map[string]any{"id": id, "args": args, "endpoint": "/api/" + f.kinds[id] + "/download", "created_at": time.Now().UTC().Format(time.RFC3339)}
	if f.polls[id] < 2 {
		job["status"], job["progress"], job["result"] = "Running", 40, nil
	} else if f.noFile {
		job["status"], job["progress"], job["success"], job["result"] = "CompletedJob", 100, false, map[string]any{"error": "no file"}
	} else {
		job["status"], job["progress"], job["success"] = "CompletedJob", 100, true
		job["result"] = map[string]any{
			"response": f.srv.URL + fmt.Sprintf("/files/file-%d.mp4?sig=secret", len(f.polls)),
			"metadata": map[string]any{"title": "Demo " + id, "channel": "Chan", "duration": 61.0, "extractor": "youtube"},
		}
	}
	_ = json.NewEncoder(w).Encode(job)
}

func (f *fakeHunt) metadata(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("query")
	f.mu.Lock()
	f.metaCalls++
	f.mu.Unlock()
	switch {
	case strings.Contains(q, "denied"):
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Invalid API Key"}`))
	case strings.Contains(q, "gone"):
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Video unavailable"}`))
	case strings.Contains(q, "long"):
		_, _ = w.Write([]byte(`{"metadata":{"title":"Long one","duration":99999,"filesize":5000,"extractor":"youtube"}}`))
	default:
		_, _ = w.Write([]byte(`{"metadata":{"title":"Short one","duration":60,"filesize":1000,"filesize_human":"1000 B","extractor":"youtube"}}`))
	}
}

func setupFake(t *testing.T, remaining int) *fakeHunt {
	t.Helper()
	testenv.Isolate(t)
	f := newFakeHunt(t, remaining)
	t.Setenv("HUNTAPI_BASE_URL", f.srv.URL)
	t.Setenv("HUNTAPI_API_KEY", "test-key-not-real")
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	old := defaultPollInterval
	defaultPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { defaultPollInterval = old })
	return f
}

func runHunt(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetIn(strings.NewReader(stdin))
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

func TestCanonicalMediaURL(t *testing.T) {
	cases := map[string]string{
		"https://youtu.be/Z5YP8kznWZs?si=abc":                       "https://youtube.com/watch?v=Z5YP8kznWZs",
		"https://www.youtube.com/watch?v=Z5YP8kznWZs&feature=share": "https://youtube.com/watch?v=Z5YP8kznWZs",
		"https://m.youtube.com/shorts/Z5YP8kznWZs":                  "https://youtube.com/watch?v=Z5YP8kznWZs",
		"https://www.tiktok.com/@a/video/123/?utm_source=x":         "https://tiktok.com/@a/video/123",
		"https://twitter.com/a/status/1#frag":                       "https://x.com/a/status/1",
		"vimeo.com/76979871":                                        "https://vimeo.com/76979871",
	}
	for in, want := range cases {
		if got := canonicalMediaURL(in); got != want {
			t.Errorf("canonicalMediaURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseFlags(t *testing.T) {
	if n, err := parseSizeFlag("max-size", "1.5MB"); err != nil || n != 1572864 {
		t.Fatalf("parseSizeFlag 1.5MB = %d, %v", n, err)
	}
	if n, err := parseSecondsFlag("max-duration", "30m"); err != nil || n != 1800 {
		t.Fatalf("parseSecondsFlag 30m = %v, %v", n, err)
	}
	if d, err := parseLooseDuration("2w"); err != nil || d != 14*24*time.Hour {
		t.Fatalf("parseLooseDuration 2w = %v, %v", d, err)
	}
	if _, err := parseSinceFlag("yesterday"); err == nil {
		t.Fatal("parseSinceFlag accepted garbage")
	}
}

func TestDownloadSavesReusesAndRecords(t *testing.T) {
	f := setupFake(t, 5)
	dir := filepath.Join(t.TempDir(), "media")
	url := "https://www.youtube.com/watch?v=Z5YP8kznWZs"

	out, stderr, err := runHunt(t, "", "download", url, "--save", dir, "--json")
	if err != nil {
		t.Fatalf("download: %v\nstderr: %s", err, stderr)
	}
	var res downloadResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("download output is not JSON: %v\n%s", err, out)
	}
	if res.Status != "CompletedJob" || res.CreditsSpent != 1 || res.Reused || res.Title != "Demo job-1" {
		t.Fatalf("unexpected first result: %+v", res)
	}
	data, err := os.ReadFile(res.LocalPath)
	if err != nil || string(data) != "fake media bytes" || len(res.SHA256) != 64 {
		t.Fatalf("saved file wrong: path=%q sha=%q err=%v data=%q", res.LocalPath, res.SHA256, err, data)
	}

	// Same video through a short link: reused, no second submit.
	out, stderr, err = runHunt(t, "", "download", "https://youtu.be/Z5YP8kznWZs?si=x", "--save", dir, "--json")
	if err != nil {
		t.Fatalf("second download: %v\nstderr: %s", err, stderr)
	}
	res = downloadResult{}
	_ = json.Unmarshal([]byte(out), &res)
	if !res.Reused || res.CreditsSpent != 0 || f.submits != 1 {
		t.Fatalf("expected reuse without a new submit, got %+v (submits=%d)", res, f.submits)
	}

	out, _, err = runHunt(t, "", "history", "--json")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	var jobs []huntJob
	if err := json.Unmarshal([]byte(out), &jobs); err != nil || len(jobs) != 1 || jobs[0].Status != "CompletedJob" || jobs[0].LocalPath == "" {
		t.Fatalf("history wrong: %v\n%s", err, out)
	}

	out, _, err = runHunt(t, "", "manifest", "--format", "csv")
	if err != nil || !strings.Contains(out, "job_id,url") || !strings.Contains(out, res.SHA256) {
		t.Fatalf("manifest csv wrong: %v\n%s", err, out)
	}

	out, _, err = runHunt(t, "", "spend", "--by", "endpoint", "--json")
	if err != nil {
		t.Fatalf("spend: %v", err)
	}
	var sp spendOutput
	if err := json.Unmarshal([]byte(out), &sp); err != nil || sp.JobsSubmitted != 1 || len(sp.Groups) != 1 || sp.Groups[0].Key != "video" || sp.Balance.Source != "live" || *sp.Balance.Remaining != 4 {
		t.Fatalf("spend wrong: %v\n%s", err, out)
	}
}

func TestPreflightKeepsAndDrops(t *testing.T) {
	setupFake(t, 3)
	list := "# comment\nhttps://youtube.com/watch?v=okvideo1\nhttps://youtube.com/watch?v=gonevid1\nhttps://youtube.com/watch?v=longvid1\nhttps://youtu.be/okvideo1\n"
	outFile := filepath.Join(t.TempDir(), "kept.txt")
	out, stderr, err := runHunt(t, list, "preflight", "-", "--max-duration", "1h", "--out", outFile, "--json")
	if err != nil {
		t.Fatalf("preflight: %v\nstderr: %s", err, stderr)
	}
	var pf preflightOutput
	if err := json.Unmarshal([]byte(out), &pf); err != nil {
		t.Fatalf("preflight output: %v\n%s", err, out)
	}
	if len(pf.Kept) != 1 || len(pf.Dropped) != 2 || pf.Verdict.CreditsNeeded != 1 || pf.Verdict.Fits == nil || !*pf.Verdict.Fits {
		t.Fatalf("unexpected preflight result: %s", out)
	}
	reasons := pf.Dropped[0].Reason + " " + pf.Dropped[1].Reason
	if !strings.Contains(reasons, "unavailable") || !strings.Contains(reasons, "too_long") {
		t.Fatalf("drop reasons wrong: %s", reasons)
	}
	kept, _ := os.ReadFile(outFile)
	if strings.TrimSpace(string(kept)) != "https://youtube.com/watch?v=okvideo1" {
		t.Fatalf("--out wrong: %q", kept)
	}
	// Second run answers from the metadata cache.
	out, _, _ = runHunt(t, list, "preflight", "-", "--json")
	if !strings.Contains(out, `"cached": true`) && !strings.Contains(out, `"cached":true`) {
		t.Fatalf("expected cached metadata on second run:\n%s", out)
	}
}

func TestBatchStopsAtCreditCap(t *testing.T) {
	f := setupFake(t, 10)
	list := "https://youtube.com/watch?v=aaaaaaa1\nhttps://youtube.com/watch?v=bbbbbbb2\nhttps://youtube.com/watch?v=aaaaaaa1\n"
	out, stderr, err := runHunt(t, list, "batch", "-", "--max-credits", "1", "--concurrency", "2", "--json")
	if err != nil {
		t.Fatalf("batch: %v\nstderr: %s", err, stderr)
	}
	var b batchOutput
	if err := json.Unmarshal([]byte(out), &b); err != nil {
		t.Fatalf("batch output: %v\n%s", err, out)
	}
	if b.Summary.Total != 2 || b.Summary.Completed != 1 || b.Summary.Skipped != 1 || b.Summary.CreditsSpent != 1 || f.submits != 1 {
		t.Fatalf("unexpected batch summary: %+v (submits=%d)", b.Summary, f.submits)
	}
}

func TestReconcileRefreshesPending(t *testing.T) {
	f := setupFake(t, 5)
	out, stderr, err := runHunt(t, "", "download", "https://youtube.com/watch?v=ccccccc3", "--no-wait", "--json")
	if err != nil || !strings.Contains(out, `"Queued"`) {
		t.Fatalf("no-wait download: %v\n%s\n%s", err, out, stderr)
	}
	f.mu.Lock()
	f.polls["job-1"] = 1 // next poll completes
	f.mu.Unlock()
	out, stderr, err = runHunt(t, "", "reconcile", "--json")
	if err != nil {
		t.Fatalf("reconcile: %v\n%s", err, stderr)
	}
	var rc reconcileOutput
	if err := json.Unmarshal([]byte(out), &rc); err != nil || rc.Summary.Checked != 1 || rc.Summary.Finished != 1 || rc.Refreshed[0].After != "CompletedJob" {
		t.Fatalf("reconcile wrong: %v\n%s", err, out)
	}
	if _, _, err := runHunt(t, "", "reconcile", "--retry-failed"); err == nil {
		t.Fatal("--retry-failed without --max-credits must fail")
	}
}

func TestLocalCommandsEmptyStore(t *testing.T) {
	setupFake(t, 1)
	for _, args := range [][]string{{"history", "--json"}, {"manifest", "--json"}} {
		out, _, err := runHunt(t, "", args...)
		if err != nil || strings.TrimSpace(out) != "[]" {
			t.Fatalf("%v on empty store: err=%v out=%q", args, err, out)
		}
	}
}

func TestReuseRespectsOptions(t *testing.T) {
	f := setupFake(t, 5)
	url := "https://www.youtube.com/watch?v=Z5YP8kznWZs"
	if _, se, err := runHunt(t, "", "download", url, "--audio", "--max-duration", "30", "--json"); err != nil {
		t.Fatalf("clip download: %v %s", err, se)
	}
	out, se, err := runHunt(t, "", "download", url, "--audio", "--json")
	if err != nil {
		t.Fatalf("full download: %v %s", err, se)
	}
	var res downloadResult
	_ = json.Unmarshal([]byte(out), &res)
	if res.Reused || f.submits != 2 {
		t.Fatalf("a 30s clip must not be reused for the full file: %+v submits=%d", res, f.submits)
	}
	// Explicit API defaults match the implicit ones.
	out, _, _ = runHunt(t, "", "download", url, "--audio", "--format", "mp3", "--quality", "best", "--json")
	res = downloadResult{}
	_ = json.Unmarshal([]byte(out), &res)
	if !res.Reused || f.submits != 2 {
		t.Fatalf("defaults should match: %+v submits=%d", res, f.submits)
	}
}

func TestCompletedWithoutFileIsNotReused(t *testing.T) {
	f := setupFake(t, 5)
	f.noFile = true
	url := "https://youtube.com/watch?v=nofile01"
	if _, _, err := runHunt(t, "", "download", url, "--json"); err == nil {
		t.Fatal("a completed job without a file must fail")
	}
	f.mu.Lock()
	f.noFile = false
	f.mu.Unlock()
	out, se, err := runHunt(t, "", "download", url, "--json")
	if err != nil || f.submits != 2 || !strings.Contains(out, `"CompletedJob"`) {
		t.Fatalf("expected a fresh submit: err=%v submits=%d out=%s %s", err, f.submits, out, se)
	}
}

func TestExpiredInFlightJobIsResubmitted(t *testing.T) {
	f := setupFake(t, 5)
	url := "https://youtube.com/watch?v=expired1"
	if _, _, err := runHunt(t, "", "download", url, "--no-wait", "--json"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	delete(f.queries, "job-1") // HuntAPI forgot the job
	f.mu.Unlock()
	out, se, err := runHunt(t, "", "download", url, "--json")
	if err != nil || f.submits != 2 || !strings.Contains(out, `"job-2"`) {
		t.Fatalf("expected resubmit after 404: err=%v submits=%d out=%s %s", err, f.submits, out, se)
	}
	out, _, _ = runHunt(t, "", "history", "--status", "NotFound", "--json")
	if !strings.Contains(out, `"job-1"`) {
		t.Fatalf("expired job should be marked NotFound: %s", out)
	}
}

func TestSaveRejectsHostileJobID(t *testing.T) {
	f := setupFake(t, 5)
	f.jobID = func(int) string { return "aaaa/../../x" }
	dir := filepath.Join(t.TempDir(), "media")
	out, se, err := runHunt(t, "", "download", "https://youtube.com/watch?v=hostile1", "--save", dir, "--json")
	if err != nil {
		t.Fatalf("download: %v %s", err, se)
	}
	var res downloadResult
	_ = json.Unmarshal([]byte(out), &res)
	if filepath.Dir(res.LocalPath) != dir {
		t.Fatalf("file escaped --save: %q", res.LocalPath)
	}
}

func TestCSVSafeAndRedaction(t *testing.T) {
	if csvSafe("=HYPERLINK(1)") != "'=HYPERLINK(1)" || csvSafe("plain") != "plain" {
		t.Fatal("csvSafe")
	}
	args := decodeArgs(`{"query":"q","webhook_authorization":"Bearer secret"}`)
	if _, ok := args["webhook_authorization"]; ok {
		t.Fatal("webhook secret must be redacted")
	}
	if strings.Contains(redactArgsJSON([]byte(`{"webhook_authorization":"s","query":"q"}`)), "webhook_authorization") {
		t.Fatal("redactArgsJSON kept the secret")
	}
	if _, err := parseUsage([]byte(`{"plan":"free"}`)); err == nil {
		t.Fatal("parseUsage must reject a response with no balance")
	}
}

func TestPreflightAcceptsURLArgsAndManifestJSON(t *testing.T) {
	setupFake(t, 2)
	out, se, err := runHunt(t, "", "preflight", "https://youtube.com/watch?v=okvideo1", "https://youtube.com/watch?v=longvid1", "--max-duration", "3600", "--json")
	if err != nil {
		t.Fatalf("preflight with URL args: %v %s", err, se)
	}
	var pf preflightOutput
	if err := json.Unmarshal([]byte(out), &pf); err != nil || len(pf.Kept) != 1 || len(pf.Dropped) != 1 {
		t.Fatalf("unexpected preflight output: %v\n%s", err, out)
	}
	if _, _, err := runHunt(t, "", "preflight", "a.txt", "b.txt"); err == nil {
		t.Fatal("two list files must be a usage error")
	}
	out, _, err = runHunt(t, "", "manifest", "--format", "jsonl", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("manifest --format jsonl --json must print JSON: err=%v out=%q", err, out)
	}
}

func TestPreflightFailsWhenEveryFetchIsRefusedForAuth(t *testing.T) {
	setupFake(t, 3)
	_, _, err := runHunt(t, "", "preflight", "https://youtube.com/watch?v=denied01", "https://youtube.com/watch?v=denied02", "--json")
	var ce *cliError
	if !errors.As(err, &ce) || ce.code != 4 {
		t.Fatalf("expected an auth error (exit 4), got %v", err)
	}
	// One URL refused for auth next to one that works keeps the partial verdict.
	out, _, err := runHunt(t, "", "preflight", "https://youtube.com/watch?v=denied03", "https://youtube.com/watch?v=okvideo9", "--json")
	if err != nil {
		t.Fatalf("partial auth failure should not fail the run: %v", err)
	}
	var pf preflightOutput
	if err := json.Unmarshal([]byte(out), &pf); err != nil || len(pf.Kept) != 1 || len(pf.FetchFailures) != 1 {
		t.Fatalf("unexpected partial result: %v\n%s", err, out)
	}
}

func TestStatusFilterRejectsUnknownValues(t *testing.T) {
	got, err := normalizeStatuses([]string{"RUNNING", "completed"})
	if err != nil || strings.Join(got, ",") != "Running,CompletedJob" {
		t.Fatalf("normalizeStatuses = %v, %v", got, err)
	}
	setupFake(t, 1)
	for _, args := range [][]string{{"history", "--status", "bogus"}, {"manifest", "--status", "bogus"}} {
		_, _, err := runHunt(t, "", args...)
		var ce *cliError
		if !errors.As(err, &ce) || ce.code != 2 {
			t.Fatalf("%v: expected a usage error (exit 2), got %v", args, err)
		}
	}
}
