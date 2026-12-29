// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Regression tests for the second review round (M*, L*). Each fails against
// the code before its fix.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"

	"github.com/spf13/cobra"
)

const (
	fix2MediaA = "c1111111-1111-4111-8111-111111111111"
	fix2MediaB = "c2222222-2222-4222-8222-222222222222"
	fix2MediaC = "c3333333-3333-4333-8333-333333333333"
)

func assertNoStoredMediaURLs(t *testing.T, s *store.Store, when string) {
	t.Helper()
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM media WHERE video_url IS NOT NULL OR image_url IS NOT NULL OR poster_url IS NOT NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%s: %d media rows keep a typed URL column", when, n)
	}
	for _, q := range []string{
		`SELECT data FROM media`,
		`SELECT data FROM resources WHERE resource_type = 'media'`,
		`SELECT content FROM resources_fts WHERE resource_type = 'media'`,
	} {
		rows, err := s.DB().Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var v string
			_ = rows.Scan(&v)
			if strings.Contains(v, "sig=") || strings.Contains(v, "://") || strings.Contains(v, "video_url") {
				rows.Close()
				t.Fatalf("%s: %s kept a signed URL: %s", when, q, v)
			}
		}
		rows.Close()
	}
}

// M2: URLs an older build stored are removed from every column, the data
// JSON and the FTS row: by the one-time cleanup when the recorder opens the
// store, and by primary key on each later save.
func TestStoredMediaURLsRemovedEverywhere(t *testing.T) {
	testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "flow.db")
	old, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{fix2MediaA, fix2MediaB} {
		b, _ := json.Marshal(map[string]any{"id": id, "kind": "video", "prompt": "harbor at dusk",
			"video_url": "https://flow-content.google/video/" + id + "?sig=OLD", "poster_url": "https://lh3.googleusercontent.com/p?sig=P"})
		if err := old.UpsertMedia(b); err != nil {
			t.Fatal(err)
		}
	}
	// An index written by an older build that kept URLs in the content.
	// B is never saved again, so only the one-time cleanup can fix its row.
	for _, id := range []string{fix2MediaA, fix2MediaB} {
		if _, err := old.DB().Exec(`UPDATE resources_fts SET content = content || ' https://flow-content.google/video/a?sig=OLDFTS' WHERE resource_type = 'media' AND id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	var col string
	if err := old.DB().QueryRow(`SELECT video_url FROM media WHERE id = ?`, fix2MediaA).Scan(&col); err != nil || !strings.Contains(col, "sig=") {
		t.Fatalf("precondition: typed column = %q, %v", col, err)
	}
	old.Close()

	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	setFlowRecorderDBPath(path)
	err = withFlowStore(func(s *store.Store) error {
		if err := saveMedia(s, flowrpc.Media{ID: fix2MediaA, Kind: "video", Status: "done", Prompt: "harbor at dusk",
			VideoURL: "https://flow-content.google/video/a?sig=NEW"}, time.Now()); err != nil {
			return err
		}
		assertNoStoredMediaURLs(t, s, "after open + save")
		if _, err := kvGet(s, flowStoreMetaType, mediaURLCleanupMarker); err != nil {
			t.Fatalf("cleanup marker not written: %v", err)
		}
		// A row an older binary writes later (marker already set) is
		// cleaned by the next save of that record.
		b, _ := json.Marshal(map[string]any{"id": fix2MediaC, "kind": "image", "image_url": "https://lh3.googleusercontent.com/i?sig=LATE"})
		if err := s.UpsertMedia(b); err != nil {
			return err
		}
		if err := saveMedia(s, flowrpc.Media{ID: fix2MediaC, Kind: "image"}, time.Now()); err != nil {
			return err
		}
		assertNoStoredMediaURLs(t, s, "after a later save")
		var prompt string
		if err := s.DB().QueryRow(`SELECT prompt FROM media WHERE id = ?`, fix2MediaB).Scan(&prompt); err != nil || prompt != "harbor at dusk" {
			t.Fatalf("cleanup lost other fields: %q %v", prompt, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// L2: a projects-only sync (--media=false) still points the recorder at the
// --db file while it runs, and resets it afterwards.
func TestSyncProjectsOnlyRecordsToDBFlag(t *testing.T) {
	testenv.Isolate(t)
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	dbPath := filepath.Join(t.TempDir(), "other.db")
	var during atomic.Value
	during.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			during.Store(flowRecorderPath())
			_ = json.NewEncoder(w).Encode(flowrpc.ProjectPage{Projects: []flowrpc.Project{{ID: fixProjectA, Title: "A"}}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	if _, stderr, err := runFlowCLIA(t, "sync", "--media=false", "--db", dbPath, "--json", "--no-learn"); err != nil {
		t.Fatalf("sync --media=false: %v\n%s", err, stderr)
	}
	if got := during.Load().(string); got != dbPath {
		t.Fatalf("recorder path during a projects-only sync = %q, want %q", got, dbPath)
	}
	if after := flowRecorderPath(); after == dbPath {
		t.Fatalf("recorder path not reset after sync: %q", after)
	}
}

// L5: signed out part-way through the media listings fails the sync with
// the auth exit code even though one project was listed.
func TestSyncStopsWithTypedExitAfterPartialSuccess(t *testing.T) {
	testenv.Isolate(t)
	var listings atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			_ = json.NewEncoder(w).Encode(flowrpc.ProjectPage{Projects: []flowrpc.Project{{ID: fixProjectA, Title: "A"}, {ID: fixProjectB, Title: "B"}}})
		case "Zzl0ze":
			if listings.Add(1) == 1 {
				_ = json.NewEncoder(w).Encode([]flowrpc.Media{})
				return
			}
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
		t.Fatal("sync signed out after one listing must fail")
	}
	if want := ExitCode(authErr(errors.New("x"))); ExitCode(err) != want {
		t.Fatalf("exit %d (%v), want auth exit %d", ExitCode(err), err, want)
	}
	if listings.Load() != 2 {
		t.Fatalf("listings = %d, want 2 (one ok, one signed out)", listings.Load())
	}
}

// S6: every server-supplied string in the runway table is sanitized,
// including the resolution column.
func TestRunwayHumanOutputSanitizesResolution(t *testing.T) {
	r := runwayReport{Balance: 10, Tier: "max", Models: []runwayRow{{Model: "m", Resolution: "720p\x1b]0;pwned\x07", Cost: 5, Clips: 2}},
		Expiry: runwayExpiry{RefreshAt: "2026-12-22T00:00:00Z\x1b[2J", RefreshIn: "3h"}}
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := renderRunway(cmd, r, true); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out.String(), "\x1b\x07") || !strings.Contains(out.String(), "720p]0;pwned") {
		t.Fatalf("runway output kept control characters: %q", out.String())
	}
}

// Round 3: a failed cleanup is a warning; the store still opens and the
// command's write still happens, and the marker is not written so the
// cleanup runs again next time.
func TestMediaURLCleanupFailureIsAWarning(t *testing.T) {
	testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "flow.db")
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	orig := cleanStoredMediaURLsFn
	t.Cleanup(func() { cleanStoredMediaURLsFn = orig })
	cleanStoredMediaURLsFn = func(*store.Store) error { return errors.New("disk I/O error") }
	var warn bytes.Buffer
	flowRecorder.warnOut = &warn
	setFlowRecorderDBPath(path)
	ran := false
	err := withFlowStore(func(s *store.Store) error {
		ran = true
		if _, err := kvGet(s, flowStoreMetaType, mediaURLCleanupMarker); err == nil {
			t.Fatal("marker written although the cleanup failed")
		}
		return saveCreditSnapshot(s, flowrpc.Credits{Balance: 7}, time.Now())
	})
	if err != nil || !ran {
		t.Fatalf("store open failed on a cleanup error: ran %v, err %v", ran, err)
	}
	if !strings.Contains(warn.String(), "could not remove signed media URLs") || !strings.Contains(warn.String(), "disk I/O error") {
		t.Fatalf("warning = %q", warn.String())
	}
	// The real cleanup then runs and writes its marker.
	cleanStoredMediaURLsFn = orig
	resetFlowRecorderForTest()
	setFlowRecorderDBPath(path)
	if err := withFlowStore(func(s *store.Store) error {
		_, err := kvGet(s, flowStoreMetaType, mediaURLCleanupMarker)
		return err
	}); err != nil {
		t.Fatalf("marker after a successful cleanup: %v", err)
	}
}
