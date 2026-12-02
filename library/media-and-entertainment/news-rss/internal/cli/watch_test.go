// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
)

// TestNovelWatchHelpWires smoke-tests that the watch command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelWatchHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"watch", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("watch --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "watch"} {
		if !strings.Contains(help, want) {
			t.Fatalf("watch --help missing %q in output:\n%s", want, help)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("simulated stdout write error")
}

func TestWatchRunRollsBackSeenOnWriteOrDeliverFailure(t *testing.T) {
	testenv.Isolate(t)
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "watch_fail.db")
	st, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	now := time.Now().UTC()
	if _, err := st.UpsertWatch(ctx, store.NewsWatch{Name: "pack-watch", Pack: "tech-ai", Days: 7}); err != nil {
		t.Fatalf("UpsertWatch: %v", err)
	}
	if _, err := st.UpsertNewsArticles(ctx, []store.NewsArticle{
		{
			ID:              "story-1",
			Title:           "Breaking Story",
			CleanTitle:      "Breaking Story",
			URL:             "https://pub.example/story-1",
			CanonicalURL:    "https://pub.example/story-1",
			Publisher:       "Pub",
			PublisherDomain: "pub.example",
			FeedID:          "feed-1",
			Pack:            "tech-ai",
			PublishedAt:     now.Format(time.RFC3339),
			PublishedDate:   now.Format("2006-01-02"),
		},
	}); err != nil {
		t.Fatalf("UpsertNewsArticles: %v", err)
	}
	st.Close()

	// 1. Simulate stdout write failure: story-1 must NOT stay marked seen.
	cmdFail := RootCmd()
	cmdFail.SetArgs([]string{"watch", "run", "--db", dbPath, "--json"})
	cmdFail.SetOut(failingWriter{})
	var errBuf bytes.Buffer
	cmdFail.SetErr(&errBuf)
	if err := cmdFail.Execute(); err == nil {
		t.Fatalf("expected stdout write failure")
	}

	// 2. Retry succeeds and still receives story-1.
	cmdOK := RootCmd()
	cmdOK.SetArgs([]string{"watch", "run", "--db", dbPath, "--json"})
	var outOK bytes.Buffer
	cmdOK.SetOut(&outOK)
	cmdOK.SetErr(&errBuf)
	if err := cmdOK.Execute(); err != nil {
		t.Fatalf("retry watch run failed: %v", err)
	}
	var entries []watchRunEntry
	if err := json.Unmarshal(outOK.Bytes(), &entries); err != nil {
		t.Fatalf("unmarshal retry output: %v\n%s", err, outOK.String())
	}
	if len(entries) != 1 || entries[0].NewCount != 1 {
		t.Fatalf("expected retry to receive 1 unseen story after failed run, got %+v", entries)
	}
}
