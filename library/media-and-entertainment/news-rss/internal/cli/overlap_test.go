// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
)

// TestNovelOverlapHelpWires smoke-tests that the overlap command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelOverlapHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"overlap", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("overlap --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "overlap"} {
		if !strings.Contains(help, want) {
			t.Fatalf("overlap --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestOverlapDetectsSharedArticleAcrossFeeds(t *testing.T) {
	testenv.Isolate(t)
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "overlap.db")
	st, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	now := time.Now().UTC()
	base := store.NewsArticle{
		ID:              "shared-url-1",
		Title:           "Major AI Chip Benchmark Released",
		CleanTitle:      "Major AI Chip Benchmark Released",
		URL:             "https://pub.example/ai-chip",
		CanonicalURL:    "https://pub.example/ai-chip",
		Publisher:       "Pub",
		PublisherDomain: "pub.example",
		PublishedAt:     now.Format(time.RFC3339),
		PublishedDate:   now.Format("2006-01-02"),
	}
	a1 := base
	a1.FeedID = "feed-home"
	a1.Pack = "tech-ai"
	a2 := base
	a2.FeedID = "feed-tech"
	a2.Pack = "business-markets"
	if _, err := st.UpsertNewsArticles(ctx, []store.NewsArticle{a1, a2}); err != nil {
		t.Fatalf("UpsertNewsArticles: %v", err)
	}
	st.Close()

	cmd := RootCmd()
	cmd.SetArgs([]string{"overlap", "--db", dbPath, "--hours", "24", "--min-feeds", "2", "--json"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("overlap execute: %v", err)
	}
	var resp overlapResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal overlap output: %v\n%s", err, out.String())
	}
	if len(resp.Groups) != 1 || resp.Groups[0].FeedCount != 2 || len(resp.Groups[0].Packs) != 2 {
		t.Fatalf("expected 1 overlap group with 2 feeds and 2 packs, got %+v", resp.Groups)
	}
}
