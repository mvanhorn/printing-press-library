// Copyright 2026 laci141 and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// useWatchStateDir points the CLI's state directory at a fresh temp dir. It uses
// t.Setenv, so callers must not run in parallel.
func useWatchStateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLINICAL_TRIALS_STATE_DIR", dir)
	return dir
}

func mustWatchStatePath(t *testing.T, term string) string {
	t.Helper()
	path, err := watchStatePath(term)
	if err != nil {
		t.Fatalf("watchStatePath(%q) error = %v", term, err)
	}
	return path
}

func TestWatchStatePathLocation(t *testing.T) {
	want := filepath.Join(useWatchStateDir(t), "watch")
	path := mustWatchStatePath(t, "vitamin d")

	if got := filepath.Dir(path); got != want {
		t.Errorf("snapshot dir = %q, want %q", got, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("snapshot dir %q was not created (err = %v)", want, err)
	}
	if !strings.HasSuffix(path, ".json") {
		t.Errorf("snapshot path = %q, want a .json name", path)
	}
}

func TestWatchStatePathIdentity(t *testing.T) {
	useWatchStateDir(t)

	base := mustWatchStatePath(t, "vitamin d")
	for _, term := range []string{"Vitamin D", "VITAMIN D", "  vitamin d  "} {
		if got := mustWatchStatePath(t, term); got != base {
			t.Errorf("watchStatePath(%q) = %q, want the path of %q: %q", term, got, "vitamin d", base)
		}
	}

	// Precondition: the slugs are equal, so only the hash can separate the paths.
	if a, b := slugForFilename("a+b"), slugForFilename("ab"); a != b {
		t.Fatalf("slugs differ (%q, %q); this case needs two terms with one slug", a, b)
	}
	if a, b := mustWatchStatePath(t, "a+b"), mustWatchStatePath(t, "ab"); a == b {
		t.Errorf("distinct terms %q and %q share the path %q", "a+b", "ab", a)
	}
}

func TestWatchStatePathErrorsWhenDirIsAFile(t *testing.T) {
	dir := useWatchStateDir(t)
	if err := os.WriteFile(filepath.Join(dir, "watch"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if path, err := watchStatePath("vitamin d"); err == nil {
		t.Errorf("watchStatePath = %q with a regular file at watch, want an error", path)
	}
}

func TestSlugForFilenameCutsLongTerms(t *testing.T) {
	want := strings.Repeat("a", 40)
	if got := slugForFilename(want + "bcdef"); got != want {
		t.Errorf("slugForFilename = %q (%d chars), want %q (40 chars)", got, len(got), want)
	}
}

func TestWatchSnapshotRoundTrip(t *testing.T) {
	useWatchStateDir(t)

	cases := []struct {
		name string
		snap watchSnapshot
	}{
		{"with trials", watchSnapshot{Term: "vitamin d", Trials: map[string]watchEntry{
			"NCT00000001": {Title: "First", Status: "RECRUITING", LastUpdate: "2026-01-01"},
			"NCT00000002": {Title: "Second", Status: "TERMINATED", LastUpdate: "2026-02-01"},
		}}},
		// An empty baseline is still a baseline, not a first run.
		{"empty trials", watchSnapshot{Term: "no matches", Trials: map[string]watchEntry{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := mustWatchStatePath(t, tc.snap.Term)
			if err := saveWatchSnapshot(path, tc.snap); err != nil {
				t.Fatalf("saveWatchSnapshot error = %v", err)
			}
			got, ok := loadWatchSnapshot(path)
			if !ok {
				t.Fatal("loadWatchSnapshot = false for a saved snapshot, want true")
			}
			if !reflect.DeepEqual(got, tc.snap) {
				t.Errorf("loaded snapshot = %+v, want %+v", got, tc.snap)
			}
		})
	}
}

func TestLoadWatchSnapshotRejectsUnusableState(t *testing.T) {
	useWatchStateDir(t)

	t.Run("missing file", func(t *testing.T) {
		if snap, ok := loadWatchSnapshot(mustWatchStatePath(t, "never saved")); ok {
			t.Errorf("loadWatchSnapshot = %+v, true; want false", snap)
		}
	})

	cases := []struct {
		name string
		body string
	}{
		{"truncated JSON", `{"term":"x","trials":{"NCT00000001":{"status":"RECRUITING"}`},
		{"no trials key", `{"term":"x"}`},
		// Decoding fails only after NCT00000001 is in the map, so the map is non-nil.
		{"wrong value type in trials", `{"term":"x","trials":{"NCT00000001":{"status":"RECRUITING"},"NCT00000002":7}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := mustWatchStatePath(t, tc.name)
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if snap, ok := loadWatchSnapshot(path); ok {
				t.Errorf("loadWatchSnapshot = %+v, true; want false", snap)
			}
		})
	}
}
