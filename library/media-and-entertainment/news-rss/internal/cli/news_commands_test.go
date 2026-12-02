// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
)

func execCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func newMockRSSServer(t *testing.T) *httptest.Server {
	t.Helper()
	nowRFC := time.Now().UTC().Format(time.RFC1123Z)
	prevRFC := time.Now().UTC().AddDate(0, 0, -2).Format(time.RFC1123Z)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		switch {
		case strings.HasPrefix(r.URL.Path, "/rss/search"):
			q := r.URL.Query().Get("q")
			if strings.Contains(strings.ToLower(q), "zzznomatch") {
				_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Google Search</title></channel></rss>`))
				return
			}
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Google Search</title>
<item><title>Anthropic releases new model - Reuters</title><link>https://news.google.com/rss/articles/g1</link><pubDate>` + nowRFC + `</pubDate><source url="https://www.reuters.com">Reuters</source></item>
<item><title>Anthropic enterprise push - Bloomberg</title><link>https://news.google.com/rss/articles/g2</link><pubDate>` + nowRFC + `</pubDate><source url="https://www.bloomberg.com">Bloomberg</source></item>
<item><title>Anthropic safety benchmark - The Verge</title><link>https://news.google.com/rss/articles/g3</link><pubDate>` + nowRFC + `</pubDate><source url="https://www.theverge.com">The Verge</source></item>
<item><title>Anthropic early preview - TechCrunch</title><link>https://news.google.com/rss/articles/g4</link><pubDate>` + prevRFC + `</pubDate><source url="https://techcrunch.com">TechCrunch</source></item>
</channel></rss>`))
		case strings.HasPrefix(r.URL.Path, "/rss"):
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Google Top</title>
<item>
  <title>Anthropic releases new model - Reuters</title>
  <link>https://news.google.com/rss/articles/top1</link>
  <pubDate>` + nowRFC + `</pubDate>
  <source url="https://www.reuters.com">Reuters</source>
  <description><![CDATA[<ol><li><a href="https://news.google.com/a1">Anthropic releases new model</a> <font color="#6f6f6f">Reuters</font></li><li><a href="https://news.google.com/a2">Anthropic funding update</a> <font color="#6f6f6f">Bloomberg</font></li></ol>]]></description>
</item></channel></rss>`))
		case strings.HasPrefix(r.URL.Path, "/news/search"):
			q := r.URL.Query().Get("q")
			if strings.Contains(strings.ToLower(q), "zzznomatch") {
				_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Bing News</title></channel></rss>`))
				return
			}
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Bing News</title>
<item><title>Anthropic releases new model</title><link>https://www.bing.com/news/apiclick.aspx?url=https%3A%2F%2Fwww.reuters.com%2Ftech%2Fanthropic</link><pubDate>` + nowRFC + `</pubDate><description>Anthropic unveiled a new model for enterprise coding teams.</description></item>
<item><title>Anthropic stock watch</title><link>https://www.bing.com/news/apiclick.aspx?url=https%3A%2F%2Fwww.msn.com%2Fmoney%2Fstory</link><pubDate>` + nowRFC + `</pubDate><description>Syndicated MSN blurb.</description></item>
<item><title>Old 2017 story</title><link>https://www.bing.com/news/apiclick.aspx?url=https%3A%2F%2Fwww.example.com%2Fold</link><pubDate>Mon, 10 Sep 2017 10:00:00 GMT</pubDate><description>Should be dropped by date filter.</description></item>
</channel></rss>`))
		default:
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Mock Feed</title>
<item><title>Anthropic releases new model</title><link>https://simonwillison.net/2026/anthropic</link><pubDate>` + nowRFC + `</pubDate><description><![CDATA[<p>Deep dive with <a href="https://anthropic.com/news">official link</a>.</p>]]></description></item>
</channel></rss>`))
		}
	}))
}

func withMockClient(t *testing.T, srv *httptest.Server) func() {
	t.Helper()
	prev := newsClientFactory
	newsClientFactory = func(flags *rootFlags) *rss.Client {
		c := rss.NewClient(100)
		c.AllowLocalhost = true
		c.GoogleBaseURL = srv.URL
		c.BingBaseURL = srv.URL
		c.HTTP = srv.Client()
		return c
	}
	return func() { newsClientFactory = prev }
}

func TestLiveAggregatedCommandsWithMock(t *testing.T) {
	testenv.Isolate(t)
	srv := newMockRSSServer(t)
	defer srv.Close()
	defer withMockClient(t, srv)()

	t.Run("news_and_select", func(t *testing.T) {
		out, _, err := execCLI(t, "news", "Anthropic", "--days", "7", "--json", "--select", "query,items.publisher")
		if err != nil {
			t.Fatalf("news failed: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, out)
		}
		if m["query"] != "Anthropic" {
			t.Fatalf("unexpected query field: %v", m)
		}
	})

	t.Run("news_negative_query", func(t *testing.T) {
		out, _, err := execCLI(t, "news", "zzznomatch", "--days", "7", "--json")
		if err != nil {
			t.Fatalf("news negative failed: %v", err)
		}
		var res rss.SearchResult
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 items for mismatching query, got %d", len(res.Items))
		}
	})

	t.Run("top_and_geo", func(t *testing.T) {
		out, _, err := execCLI(t, "top", "--topic", "TECHNOLOGY", "--json")
		if err != nil {
			t.Fatalf("top failed: %v", err)
		}
		if !strings.Contains(out, `"outlet_count": 2`) {
			t.Fatalf("expected cluster outlet_count=2, got:\n%s", out)
		}
		outGeo, _, err := execCLI(t, "geo", "Seattle", "--json")
		if err != nil || !strings.Contains(outGeo, `"location": "Seattle"`) {
			t.Fatalf("geo failed: err=%v out=%s", err, outGeo)
		}
	})

	t.Run("corroborate_verdict", func(t *testing.T) {
		out, _, err := execCLI(t, "corroborate", "Anthropic", "--days", "7", "--json")
		if err != nil {
			t.Fatalf("corroborate failed: %v", err)
		}
		var v rss.CorroborationVerdict
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, out)
		}
		if v.Verdict != "front-page" || v.IndependentOutlets < 3 || v.SyndicatorsStripped < 1 {
			t.Fatalf("unexpected corroboration verdict: %+v", v)
		}
	})

	t.Run("sweep_batch", func(t *testing.T) {
		out, _, err := execCLI(t, "sweep", "Anthropic", "OpenAI", "--days", "7", "--json")
		if err != nil {
			t.Fatalf("sweep failed: %v", err)
		}
		var resp sweepResponse
		if err := json.Unmarshal([]byte(out), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if len(resp.Queries) != 2 || resp.TotalItems == 0 {
			t.Fatalf("unexpected sweep response: %+v", resp)
		}
	})

	t.Run("timeline_day_buckets", func(t *testing.T) {
		out, _, err := execCLI(t, "timeline", "Anthropic", "--days", "5", "--bucket", "day", "--json")
		if err != nil {
			t.Fatalf("timeline failed: %v", err)
		}
		var rep rss.TimelineReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if len(rep.Buckets) != 5 || len(rep.SpikePeriods) == 0 {
			t.Fatalf("expected 5 day buckets + spike, got buckets=%d spikes=%v", len(rep.Buckets), rep.SpikePeriods)
		}
	})
}

func TestLocalSQLiteCommands(t *testing.T) {
	testenv.Isolate(t)
	dbPath := filepath.Join(t.TempDir(), "local-news.db")

	// 1. Missing-mirror guards must exit 0 and return valid JSON.
	for _, args := range [][]string{
		{"search", "AI", "--db", dbPath, "--json"},
		{"inbox", "--db", dbPath, "--json"},
		{"read", "latest", "--db", dbPath, "--json"},
		{"overlap", "--db", dbPath, "--json"},
		{"audit", "--db", dbPath, "--json"},
		{"watch", "list", "--db", dbPath, "--json"},
		{"watch", "run", "--db", dbPath, "--json"},
	} {
		out, _, err := execCLI(t, args...)
		if err != nil {
			t.Fatalf("missing-mirror %v failed: %v", args, err)
		}
		var js any
		if err := json.Unmarshal([]byte(out), &js); err != nil {
			t.Fatalf("missing-mirror %v invalid JSON: %v\n%s", args, err, out)
		}
	}

	// 2. Seed SQLite with feeds, overlapping articles, and a cluster.
	ctx := context.Background()
	st, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = st.UpsertFeed(ctx, store.NewsFeed{ID: "f-simon", Name: "Simon Willison", URL: "https://simonwillison.net/atom/everything/", Pack: "newsletters-substacks", Enabled: true})
	_ = st.UpdateFeedSyncState(ctx, "f-simon", 200, `"e1"`, "", "", 2)
	_ = st.UpsertFeed(ctx, store.NewsFeed{ID: "f-ars", Name: "Ars Technica", URL: "https://feeds.arstechnica.com/arstechnica/index", Pack: "tech-ai", Enabled: true})
	_ = st.UpdateFeedSyncState(ctx, "f-ars", 200, `"e2"`, "", "", 1)
	_ = st.UpsertFeed(ctx, store.NewsFeed{ID: "f-broken", Name: "Dead Feed", URL: "https://dead.example.com/rss", Pack: "custom", Enabled: true})
	_ = st.UpdateFeedSyncState(ctx, "f-broken", 404, "", "", "HTTP 404", 0)

	_, err = st.UpsertNewsArticles(ctx, []store.NewsArticle{
		{
			ID: "art-a", Title: "Anthropic Launches Fast Coding Agent", CleanTitle: "Anthropic Launches Fast Coding Agent",
			URL: "https://simonwillison.net/2026/anthropic", CanonicalURL: "https://simonwillison.net/2026/anthropic",
			Publisher: "Simon Willison", PublisherDomain: "simonwillison.net", Source: "rss-pack",
			FeedID: "f-simon", Pack: "newsletters-substacks",
			PublishedAt: now.Format(time.RFC3339), PublishedDate: now.Format("2006-01-02"),
			Summary: "Summary", Content: `<p>Full essay about <a href="https://anthropic.com/agent">Anthropic Agent</a>.</p>`,
		},
		{
			ID: "art-b", Title: "Anthropic Launches Fast Coding Agent for Developers", CleanTitle: "Anthropic Launches Fast Coding Agent for Developers",
			URL: "https://arstechnica.com/2026/anthropic-agent", CanonicalURL: "https://arstechnica.com/2026/anthropic-agent",
			Publisher: "Ars Technica", PublisherDomain: "arstechnica.com", Source: "rss-pack",
			FeedID: "f-ars", Pack: "tech-ai",
			PublishedAt: now.Format(time.RFC3339), PublishedDate: now.Format("2006-01-02"),
			Summary: "Ars summary", Content: "<p>Ars full body.</p>",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.UpsertNewsClusters(ctx, []store.NewsCluster{
		{ID: "cl-1", Headline: "Anthropic Launches Fast Coding Agent", CleanHeadline: "Anthropic Launches Fast Coding Agent", Topic: "TECHNOLOGY", OutletCount: 5, PublishedAt: now.Format(time.RFC3339)},
	})
	st.Close()

	// 3. Test search, read --links, overlap, audit, inbox, watch pack diff, and feeds export/import.
	outSearch, _, err := execCLI(t, "search", "Anthropic", "--db", dbPath, "--json")
	if err != nil || !strings.Contains(outSearch, "art-a") {
		t.Fatalf("search failed: err=%v out=%s", err, outSearch)
	}

	outRead, _, err := execCLI(t, "read", "art-a", "--links", "--mark-read", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	var rr readResponse
	if err := json.Unmarshal([]byte(outRead), &rr); err != nil || !rr.Found || len(rr.Links) != 1 || !rr.MarkedRead {
		t.Fatalf("unexpected read response: %+v err=%v", rr, err)
	}

	outOverlap, _, err := execCLI(t, "overlap", "--hours", "48", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("overlap failed: %v", err)
	}
	var ov overlapResponse
	if err := json.Unmarshal([]byte(outOverlap), &ov); err != nil || len(ov.Groups) == 0 || !ov.Groups[0].CrossesMainstream {
		t.Fatalf("unexpected overlap response: %+v err=%v", ov, err)
	}

	outAudit, _, err := execCLI(t, "audit", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("audit failed: %v", err)
	}
	var au auditResponse
	if err := json.Unmarshal([]byte(outAudit), &au); err != nil || au.BrokenCount != 1 {
		t.Fatalf("unexpected audit response: %+v err=%v", au, err)
	}

	// Watch pack-only add + run twice -> 1st run returns 1 new, 2nd run returns 0 new!
	if _, _, err := execCLI(t, "watch", "add", "--name", "tech-pack", "--pack", "tech-ai", "--db", dbPath, "--json"); err != nil {
		t.Fatalf("watch add failed: %v", err)
	}
	outW1, _, err := execCLI(t, "watch", "run", "--name", "tech-pack", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("watch run 1 failed: %v", err)
	}
	var w1 []watchRunEntry
	if err := json.Unmarshal([]byte(outW1), &w1); err != nil || len(w1) != 1 || w1[0].NewCount != 1 {
		t.Fatalf("watch run 1 expected 1 new, got %+v err=%v", w1, err)
	}
	outW2, _, err := execCLI(t, "watch", "run", "--name", "tech-pack", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("watch run 2 failed: %v", err)
	}
	var w2 []watchRunEntry
	if err := json.Unmarshal([]byte(outW2), &w2); err != nil || len(w2) != 1 || w2[0].NewCount != 0 {
		t.Fatalf("watch run 2 expected 0 new, got %+v err=%v", w2, err)
	}

	// Feeds export -> import roundtrip
	opmlPath := filepath.Join(t.TempDir(), "export.opml")
	if _, _, err := execCLI(t, "feeds", "export", "--output", opmlPath, "--db", dbPath, "--json"); err != nil {
		t.Fatalf("feeds export failed: %v", err)
	}
	if _, err := os.Stat(opmlPath); err != nil {
		t.Fatalf("export file missing: %v", err)
	}
	db2 := filepath.Join(t.TempDir(), "imported.db")
	outImp, _, err := execCLI(t, "feeds", "import", opmlPath, "--pack", "imported", "--db", db2, "--json")
	if err != nil || !strings.Contains(outImp, `"imported": 3`) {
		t.Fatalf("feeds import failed: err=%v out=%s", err, outImp)
	}
}
