// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

func TestSnapshotsSameSecondOrdering(t *testing.T) {
	ctx := context.Background()
	db, err := openLobstersStore(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	base := time.Date(2026, 12, 5, 8, 0, 5, 0, time.UTC)
	first := []lobsters.Story{{ShortID: "abc", Score: 1}}
	second := []lobsters.Story{{ShortID: "abc", Score: 7}}
	if err := recordLobstersSnapshots(ctx, db, first, base); err != nil {
		t.Fatal(err)
	}
	if err := recordLobstersSnapshots(ctx, db, second, base.Add(120*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	got, err := loadLatestSnapshots(ctx, db, base.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got["abc"].Score != 7 {
		t.Fatalf("latest score = %d, want 7 (fixed-width timestamps must sort)", got["abc"].Score)
	}
	got, _ = loadLatestSnapshots(ctx, db, base.Add(100*time.Millisecond))
	if got["abc"].Score != 1 {
		t.Fatalf("cutoff snapshot score = %d, want 1", got["abc"].Score)
	}
}

type captureRT struct{ raw string }

func (c *captureRT) RoundTrip(req *http.Request) (*http.Response, error) {
	c.raw = req.URL.EscapedPath()
	return &http.Response{StatusCode: 200, Body: http.NoBody, Request: req}, nil
}

func TestCommaPathTransport(t *testing.T) {
	inner := &captureRT{}
	req, err := http.NewRequest("GET", "https://lobste.rs/t/go%2Crust/page/1.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (commaPathTransport{base: inner}).RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	if inner.raw != "/t/go,rust/page/1.json" {
		t.Fatalf("escaped path = %q, want literal comma", inner.raw)
	}
}

func TestStoryIDFromArg(t *testing.T) {
	for in, want := range map[string]string{
		"xibh7v":                               "xibh7v",
		" xibh7v ":                             "xibh7v",
		"https://lobste.rs/s/xibh7v/some_slug": "xibh7v",
		"https://lobste.rs/s/xibh7v.json":      "xibh7v",
		"lobste.rs/s/xibh7v?x=1":               "xibh7v",
	} {
		if got := storyIDFromArg(in); got != want {
			t.Errorf("storyIDFromArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRequireLocalData(t *testing.T) {
	t.Setenv(noLocalDataEnvVar, "1")
	if err := requireLocalData("unseen"); err == nil {
		t.Fatal("expected unseen to be refused when local data is disabled")
	}
	t.Setenv(noLocalDataEnvVar, "")
	if err := requireLocalData("unseen"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
