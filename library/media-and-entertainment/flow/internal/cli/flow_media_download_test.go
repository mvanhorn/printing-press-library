// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

const (
	dlProjectA = "11111111-2222-4333-8444-555555555555"
	dlWfVideo  = "aaaaaaaa-0000-4000-8000-000000000001"
	dlWfImage  = "aaaaaaaa-0000-4000-8000-000000000002"
	dlWfBad    = "aaaaaaaa-0000-4000-8000-000000000003"
	dlWfRun    = "aaaaaaaa-0000-4000-8000-000000000004"
)

var (
	dlFakeMP4 = append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, bytes.Repeat([]byte{7}, 2000)...)
	dlFakePNG = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, 300)...)
)

// dlFakeFlow serves normalized as29s/Zzl0ze replies (the FLOW_BASE_URL host is
// not intercepted by the transport, so the CLI sees these bodies as-is) and
// the media bytes.
type dlFakeFlow struct {
	srv       *httptest.Server
	as29s     atomic.Int32
	downloads atomic.Int32
	cookies   atomic.Int32
}

func newDLFakeFlow(t *testing.T) *dlFakeFlow {
	f := &dlFakeFlow{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" && strings.HasPrefix(r.URL.Path, "/media/") {
			f.cookies.Add(1)
		}
		switch {
		case r.URL.Path == flowrpc.BatchPath && r.URL.Query().Get("rpcids") == "as29s":
			f.as29s.Add(1)
			id := r.URL.Query().Get("workflow_id")
			m := flowrpc.Media{ID: id, WorkflowID: id, ProjectID: dlProjectA, Status: "done", StatusCode: 3}
			switch id {
			case dlWfVideo:
				m.Kind, m.VideoURL = "video", f.srv.URL+"/media/video.mp4"
			case dlWfImage:
				m.Kind, m.Status, m.ImageURL = "image", "", f.srv.URL+"/media/image"
			case dlWfBad:
				m.Kind, m.VideoURL = "video", f.srv.URL+"/media/html"
			case dlWfRun:
				m.Kind, m.Status, m.StatusCode = "video", "running", 2
			default:
				w.WriteHeader(404)
				fmt.Fprint(w, `{"error":{"code":5,"status":"NOT_FOUND","message":"no such generation"}}`)
				return
			}
			_ = json.NewEncoder(w).Encode(m)
		case r.URL.Path == flowrpc.BatchPath && r.URL.Query().Get("rpcids") == "Zzl0ze":
			_ = json.NewEncoder(w).Encode([]flowrpc.Media{
				{ID: dlWfVideo, WorkflowID: dlWfVideo, ProjectID: dlProjectA, Kind: "video", Status: "done"},
				{ID: dlWfImage, WorkflowID: dlWfImage, ProjectID: dlProjectA, Kind: "image"},
				{ID: dlWfRun, WorkflowID: dlWfRun, ProjectID: dlProjectA, Kind: "video", Status: "running"},
				{ID: dlWfBad, WorkflowID: dlWfBad, ProjectID: dlProjectA, Kind: "video", Status: "done", Archived: flowBoolPtr(true)},
			})
		case r.URL.Path == "/media/video.mp4":
			f.downloads.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", fmt.Sprint(len(dlFakeMP4)))
			_, _ = w.Write(dlFakeMP4)
		case r.URL.Path == "/media/image":
			f.downloads.Add(1)
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(dlFakePNG)
		case r.URL.Path == "/media/html":
			f.downloads.Add(1)
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>sign in</html>"))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("FLOW_BASE_URL", f.srv.URL)
	allowTestMediaHost(t, f.srv.URL)
	return f
}

// allowTestMediaHost lets the download allowlist accept the local fake
// (plain http on 127.0.0.1) for this test only.
func allowTestMediaHost(t *testing.T, base string) {
	t.Helper()
	old := mediaURLAllowed
	host := strings.TrimPrefix(base, "http://")
	mediaURLAllowed = func(u *url.URL) bool { return u.Host == host }
	t.Cleanup(func() { mediaURLAllowed = old })
}

func flowBoolPtr(b bool) *bool { return &b }

func runFlowCLIA(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

func decodeDLView(t *testing.T, out string) mediaDownloadView {
	t.Helper()
	var v mediaDownloadView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("output is not a download report: %v\n%s", err, out)
	}
	return v
}

func TestMediaDownloadArgsResumableAndFtypCheck(t *testing.T) {
	testenv.Isolate(t)
	f := newDLFakeFlow(t)
	dir := t.TempDir()

	out, _, err := runFlowCLIA(t, "media", "download", dlWfVideo, dlWfImage, dlWfBad, dlWfRun, "--out", dir, "--json")
	if err != nil {
		t.Fatalf("download: %v\n%s", err, out)
	}
	v := decodeDLView(t, out)
	if v.Requested != 4 || v.Downloaded != 2 || v.Failed != 2 || v.Skipped != 0 {
		t.Fatalf("counts = req %d dl %d skip %d fail %d, want 4/2/0/2\n%s", v.Requested, v.Downloaded, v.Skipped, v.Failed, out)
	}
	mp4 := filepath.Join(dir, dlProjectA, dlWfVideo+".mp4")
	png := filepath.Join(dir, dlProjectA, dlWfImage+".png")
	if b, err := os.ReadFile(mp4); err != nil || !bytes.Equal(b, dlFakeMP4) {
		t.Fatalf("mp4 not written intact: %v", err)
	}
	if b, err := os.ReadFile(png); err != nil || !bytes.Equal(b, dlFakePNG) {
		t.Fatalf("png (extension from magic, not content-type) not written: %v", err)
	}
	reasons := map[string]string{}
	for _, ff := range v.FetchFailures {
		reasons[ff.ID] = ff.Error
	}
	if !strings.Contains(reasons[dlWfBad], "ftyp") {
		t.Fatalf("html body served for a video must fail the ftyp check, got %q", reasons[dlWfBad])
	}
	if !strings.Contains(reasons[dlWfRun], "running") {
		t.Fatalf("running item must fail as unfinished, got %q", reasons[dlWfRun])
	}
	if _, err := os.Stat(filepath.Join(dir, dlProjectA, dlWfBad+".mp4")); !os.IsNotExist(err) {
		t.Fatalf("failed item left a file behind")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, dlProjectA))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".part-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	if f.cookies.Load() != 0 {
		t.Fatalf("media GETs carried cookies")
	}

	// Second run: both files exist with the announced size, so they are skipped.
	before := f.downloads.Load()
	out, _, err = runFlowCLIA(t, "media", "download", dlWfVideo, dlWfImage, "--out", dir, "--json")
	if err != nil {
		t.Fatalf("re-run: %v", err)
	}
	v = decodeDLView(t, out)
	if v.Skipped != 2 || v.Downloaded != 0 {
		t.Fatalf("re-run counts dl %d skip %d, want 0 downloaded and 2 skipped\n%s", v.Downloaded, v.Skipped, out)
	}
	if got := f.downloads.Load() - before; got != 2 {
		t.Fatalf("re-run made %d media GETs, want 2 (each stops at the headers)", got)
	}
}

func TestMediaDownloadProjectListsFinishedOnly(t *testing.T) {
	testenv.Isolate(t)
	f := newDLFakeFlow(t)
	dir := t.TempDir()
	out, _, err := runFlowCLIA(t, "media", "download", "--project", dlProjectA, "--kind", "video", "--out", dir, "--json")
	if err != nil {
		t.Fatalf("download --project: %v\n%s", err, out)
	}
	v := decodeDLView(t, out)
	// Only the done, untrashed video: the running one and the trashed one are not targets.
	if v.Requested != 1 || v.Downloaded != 1 || len(v.Items) != 1 || v.Items[0].WorkflowID != dlWfVideo {
		t.Fatalf("unexpected plan: %s", out)
	}
	if f.as29s.Load() != 1 {
		t.Fatalf("as29s calls = %d, want 1 (fresh URL per item)", f.as29s.Load())
	}
}

func TestMediaDownloadAllFromStore(t *testing.T) {
	testenv.Isolate(t)
	f := newDLFakeFlow(t)
	s, err := store.Open(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []flowrpc.Media{
		{ID: dlWfVideo, WorkflowID: dlWfVideo, ProjectID: dlProjectA, Kind: "video", Status: "done"},
		{ID: dlWfRun, WorkflowID: dlWfRun, ProjectID: dlProjectA, Kind: "video", Status: "running"},
	} {
		b, _ := json.Marshal(m)
		if err := s.UpsertMedia(b); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	dir := t.TempDir()
	out, _, err := runFlowCLIA(t, "media", "download", "--all", "--out", dir, "--json")
	if err != nil {
		t.Fatalf("download --all: %v\n%s", err, out)
	}
	v := decodeDLView(t, out)
	if v.Requested != 1 || v.Downloaded != 1 || v.Items[0].WorkflowID != dlWfVideo {
		t.Fatalf("--all should pick only the finished item: %s", out)
	}
	// With the size known from the store, a complete file is skipped with
	// no network call at all.
	s, err = store.Open(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(flowrpc.Media{ID: dlWfVideo, WorkflowID: dlWfVideo, ProjectID: dlProjectA, Kind: "video", Status: "done", SizeBytes: int64(len(dlFakeMP4))})
	if err := s.UpsertMedia(b); err != nil {
		t.Fatal(err)
	}
	s.Close()
	calls := f.as29s.Load()
	out, _, err = runFlowCLIA(t, "media", "download", "--all", "--out", dir, "--json")
	if err != nil {
		t.Fatal(err)
	}
	v = decodeDLView(t, out)
	if v.Skipped != 1 || f.as29s.Load() != calls {
		t.Fatalf("store-size resume: skipped %d, as29s calls %d -> %d\n%s", v.Skipped, calls, f.as29s.Load(), out)
	}
}

func TestMediaDownloadDryRunTouchesNothing(t *testing.T) {
	testenv.Isolate(t)
	f := newDLFakeFlow(t)
	dir := filepath.Join(t.TempDir(), "flow")
	out, _, err := runFlowCLIA(t, "media", "download", "--all", "--out", dir, "--dry-run", "--json")
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if !strings.Contains(out, `"dry_run":true`) {
		t.Fatalf("dry-run output: %s", out)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("dry-run created the output dir")
	}
	if f.as29s.Load() != 0 || f.downloads.Load() != 0 {
		t.Fatalf("dry-run touched the network")
	}
}

func TestMediaDownloadUsageErrors(t *testing.T) {
	testenv.Isolate(t)
	for _, args := range [][]string{
		{"media", "download", "not-a-uuid"},
		{"media", "download", "--all", "--project", dlProjectA},
		{"media", "download", "--all", "--kind", "gif"},
		{"media", "download", "--out", "x"},
	} {
		_, _, err := runFlowCLIA(t, args...)
		if ExitCode(err) != 2 {
			t.Fatalf("%v: exit %d (%v), want 2", args, ExitCode(err), err)
		}
	}
}

func TestMediaExtensionAndFtyp(t *testing.T) {
	cases := []struct {
		head []byte
		ct   string
		want string
	}{
		{dlFakeMP4[:16], "", "mp4"},
		{[]byte{0xFF, 0xD8, 0xFF, 0xE0}, "", "jpg"},
		{dlFakePNG[:16], "image/jpeg", "png"},
		{[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "", "webp"},
		{[]byte("GIF89a"), "", "gif"},
		{[]byte("????"), "image/jpeg; charset=binary", "jpg"},
		{[]byte("<html>"), "text/html", ""},
	}
	for _, c := range cases {
		if got := mediaExtension(c.head, c.ct); got != c.want {
			t.Errorf("mediaExtension(%q,%q) = %q, want %q", c.head, c.ct, got, c.want)
		}
	}
	if hasFtypBox([]byte("ftypisom")) {
		t.Errorf("ftyp at offset 0 is not an MP4 box header")
	}
}

func TestFinishedTargetAndFilter(t *testing.T) {
	ts := []flowrpc.Media{
		{ID: dlWfVideo, Kind: "video", Status: "done", ProjectID: dlProjectA},
		{ID: dlWfImage, Kind: "image", ProjectID: dlProjectA},
		{ID: dlWfRun, Kind: "video", Status: "running"},
		{ID: dlWfBad, Kind: "video", Status: "done", Archived: flowBoolPtr(true)},
		{ID: "not-a-uuid", Kind: "image"},
	}
	var got []mediaTarget
	for _, m := range ts {
		if tg, ok := finishedTarget(m); ok {
			got = append(got, tg)
		}
	}
	if len(got) != 2 {
		t.Fatalf("finished targets = %+v, want video+image", got)
	}
	if f := filterMediaTargets(append(got, got[0]), "image", 0); len(f) != 1 || f[0].WorkflowID != dlWfImage {
		t.Fatalf("kind filter: %+v", f)
	}
	if f := filterMediaTargets(append(got, got[0]), "", 1); len(f) != 1 {
		t.Fatalf("limit: %+v", f)
	}
	if f := filterMediaTargets(append(got, got[0]), "", 0); len(f) != 2 {
		t.Fatalf("duplicates must collapse: %+v", f)
	}
}
