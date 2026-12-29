// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/cliutil"
)

func TestSafePathSegment(t *testing.T) {
	got := safePathSegment("vid/abc:123")
	if got != "vid_abc_123" {
		t.Fatalf("safePathSegment = %q", got)
	}
}

func TestCutSnapshotDirConfinesSegments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TELLA_CONFIG_DIR", "")
	restore, err := cliutil.SetHomeOverride(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	root := filepath.Join(home, "config", "cut-snapshots")
	segments := []struct{ id, want string }{{"", "_"}, {".", "_"}, {"..", "_"}, {"vid_1-a.b", "vid_1-a.b"}}
	for _, video := range segments {
		for _, clip := range segments {
			got, err := cutSnapshotDir(video.id, clip.id)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(root, video.want, clip.want); got != want {
				t.Errorf("cutSnapshotDir(%q, %q) = %q, want %q", video.id, clip.id, got, want)
			}
		}
	}
}

func TestReadCutSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.json")
	wantCuts := []map[string]int{{"fromMs": 100, "toMs": 200}}
	data, err := json.Marshal(cutSnapshot{VideoID: "vid", ClipID: "clip", CreatedAt: time.Unix(0, 0).UTC(), Cuts: wantCuts})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	snap, err := readCutSnapshot(path)
	if err != nil {
		t.Fatalf("readCutSnapshot returned error: %v", err)
	}
	if snap.VideoID != "vid" || snap.ClipID != "clip" {
		t.Fatalf("snapshot identity = %s/%s", snap.VideoID, snap.ClipID)
	}
	cuts, ok := snap.Cuts.([]any)
	if !ok || len(cuts) != 1 {
		t.Fatalf("cuts = %#v", snap.Cuts)
	}
}

func TestCutEditFailedPostSnapshot(t *testing.T) {
	// Observe the original failure status without HTTP retries.
	t.Setenv(cliutil.DogfoodEnvVar, "1")
	for _, tc := range []struct {
		name     string
		status   int
		afterCut bool
	}{
		{"rejected first edit", http.StatusBadRequest, false},
		{"server error", http.StatusServiceUnavailable, false},
		{"connection lost", 0, false},
		{"rejected filler pass after cut", http.StatusBadRequest, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TELLA_CONFIG_DIR", t.TempDir())
			previous, err := persistCutSnapshot(cutSnapshot{
				VideoID: "v", ClipID: "c", CreatedAt: time.Unix(1, 0).UTC(),
				Cuts: []any{}, ExpectedCuts: []any{map[string]int{"startTimeMs": 10, "durationMs": 20}},
			})
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet:
					fmt.Fprint(w, `{"clip":{"cuts":[{"startTimeMs":10,"durationMs":20}]}}`)
				case r.URL.Path == "/v1/videos/v/clips/c/cut":
					fmt.Fprint(w, `{"clip":{"cuts":[]}}`)
				case tc.status == 0:
					panic(http.ErrAbortHandler)
				default:
					http.Error(w, "edit failed", tc.status)
				}
			}))
			defer server.Close()
			api := fixtureClient(server)
			var edit cutEdit
			if tc.afterCut {
				if _, _, err := edit.post(t.Context(), api, "v", "c", "cut", map[string]any{}); err != nil {
					t.Fatal(err)
				}
			}
			if _, status, err := edit.post(t.Context(), api, "v", "c", "remove-fillers", map[string]any{}); err == nil || status != tc.status {
				t.Fatalf("post returned status %d, error %v", status, err)
			}
			latest, err := latestCutSnapshotPath("v", "c")
			if err != nil {
				t.Fatal(err)
			}
			if tc.status == http.StatusBadRequest && !tc.afterCut {
				if latest != previous {
					t.Fatalf("rejected edit hid previous undo point: %s", latest)
				}
				return
			}
			if latest == previous || latest != edit.path {
				t.Fatalf("lost recovery snapshot: %s", latest)
			}
			saved, err := readCutSnapshot(latest)
			if err != nil || (saved.ExpectedCuts != nil) != tc.afterCut {
				t.Fatalf("unexpected undo state: %+v, error %v", saved, err)
			}
		})
	}
}
