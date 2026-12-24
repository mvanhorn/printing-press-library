// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/store"
)

func TestIsoDate(t *testing.T) {
	cases := []struct{ y, m, d, want string }{
		{"2009", "7", "24", "2009-07-24"},
		{"2026", "12", "4", "2026-12-04"},
		{"2006", "1", "1", "2006-01-01"},
		{"", "1", "1", ""},
		{"2009", "13", "1", ""},
		{"2009", "x", "1", ""},
	}
	for _, c := range cases {
		if got := isoDate(c.y, c.m, c.d); got != c.want {
			t.Errorf("isoDate(%q,%q,%q) = %q, want %q", c.y, c.m, c.d, got, c.want)
		}
	}
}

func TestParseComic(t *testing.T) {
	raw := []byte(`{"month": "7", "num": 614, "link": "", "year": "2009", "news": "", "safe_title": "Woodpecker", "transcript": "[[A man]]", "alt": "If you don't have an extension cord I can get that too.", "img": "https://imgs.xkcd.com/comics/woodpecker.png", "title": "Woodpecker", "day": "24"}`)
	rec, err := parseComic(raw)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Num != 614 || rec.Title != "Woodpecker" || rec.Date != "2009-07-24" || rec.URL != "https://xkcd.com/614/" {
		t.Fatalf("unexpected parse: %+v", rec)
	}
	if _, err := parseComic([]byte(`{"title":"no num"}`)); err == nil {
		t.Fatal("expected error for missing num")
	}
}

func TestBuildFTSQuery(t *testing.T) {
	cases := []struct {
		q    string
		any  bool
		want string
	}{
		{"password strength", false, `"password" AND "strength"`},
		{"password strength", true, `"password" OR "strength"`},
		{"the xkcd about standards", true, `"standards"`},
		{"the", true, `"the"`},
		{`"; DROP TABLE x --`, false, `"drop" AND "table" AND "x"`},
		{"   ", false, ""},
	}
	for _, c := range cases {
		if got := buildFTSQuery(c.q, c.any); got != c.want {
			t.Errorf("buildFTSQuery(%q,%v) = %q, want %q", c.q, c.any, got, c.want)
		}
	}
}

func TestFormatCitation(t *testing.T) {
	rec := comicRec{Num: 927, Title: "Standards", SafeTitle: "Standards", Alt: "Fortunately, the charging one has been solved now.", Year: "2011", Month: "7", Day: "20", Date: "2011-07-20", URL: "https://xkcd.com/927/"}
	cases := map[string]string{
		"md":     "[xkcd #927: Standards](https://xkcd.com/927/)\n> Fortunately",
		"slack":  "<https://xkcd.com/927/|xkcd #927: Standards>",
		"plain":  "xkcd #927: Standards (2011-07-20) https://xkcd.com/927/",
		"html":   `<a href="https://xkcd.com/927/">xkcd #927: Standards</a>`,
		"bibtex": "@misc{xkcd927,",
	}
	for format, want := range cases {
		if got := formatCitation(rec, format); !strings.Contains(got, want) {
			t.Errorf("formatCitation(%s) = %q, want it to contain %q", format, got, want)
		}
	}
}

func TestExtractRefs(t *testing.T) {
	text := "See xkcd 927 (\"Standards\") and https://xkcd.com/936/ plus\nxkcd #404 and XKCD:99999: Fake Title."
	refs := extractRefs(text)
	if len(refs) != 4 {
		t.Fatalf("got %d refs, want 4: %+v", len(refs), refs)
	}
	want := []struct {
		num     int
		line    int
		claimed string
	}{{927, 1, "Standards"}, {936, 1, ""}, {404, 2, ""}, {99999, 2, "Fake Title"}}
	for i, w := range want {
		if refs[i].num != w.num || refs[i].line != w.line || refs[i].claimed != w.claimed {
			t.Errorf("ref %d = %+v, want %+v", i, refs[i], w)
		}
	}
	if got := extractRefs("no references here, just xkcdish words"); len(got) != 0 {
		t.Errorf("expected no refs, got %+v", got)
	}
}

func TestParseMonthDay(t *testing.T) {
	if m, d, err := parseMonthDay("04-01"); err != nil || m != 4 || d != 1 {
		t.Fatalf("parseMonthDay(04-01) = %d %d %v", m, d, err)
	}
	for _, bad := range []string{"4/1", "13-01", "01-32", "x"} {
		if _, _, err := parseMonthDay(bad); err == nil {
			t.Errorf("parseMonthDay(%q) expected error", bad)
		}
	}
}

func TestPublishedWindow(t *testing.T) {
	cases := []struct {
		year, month  int
		since, until string
		from, to     string
		wantErr      bool
	}{
		{2009, 0, "", "", "2009-01-01", "2009-12-31", false},
		{2024, 2, "", "", "2024-02-01", "2024-02-29", false},
		{0, 0, "2024-01-15", "2024-03-01", "2024-01-15", "2024-03-01", false},
		{2024, 0, "2024-06-01", "", "2024-06-01", "2024-12-31", false},
		{0, 3, "", "", "", "", true},
		{2024, 0, "June", "", "", "", true},
	}
	for _, c := range cases {
		from, to, err := publishedWindow(c.year, c.month, c.since, c.until)
		if (err != nil) != c.wantErr {
			t.Errorf("publishedWindow(%+v) err = %v", c, err)
			continue
		}
		if !c.wantErr && (from != c.from || to != c.to) {
			t.Errorf("publishedWindow(%+v) = %s..%s, want %s..%s", c, from, to, c.from, c.to)
		}
	}
}

func TestHasDownloadableImage(t *testing.T) {
	cases := map[string]bool{
		"https://imgs.xkcd.com/comics/woodpecker.png": true,
		"https://imgs.xkcd.com/comics/a.jpg":          true,
		"https://imgs.xkcd.com/comics/":               false,
		"":                                            false,
	}
	for img, want := range cases {
		if got := hasDownloadableImage(comicRec{Img: img}); got != want {
			t.Errorf("hasDownloadableImage(%q) = %v, want %v", img, got, want)
		}
	}
}

func TestStoreSearchAndDates(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	recs := []comicRec{
		{Num: 936, Title: "Password Strength", SafeTitle: "Password Strength", Alt: "To anyone who understands information theory and security", Year: "2011", Month: "8", Day: "10"},
		{Num: 927, Title: "Standards", SafeTitle: "Standards", Alt: "Fortunately, the charging one has been solved now that we've all standardized on mini-USB.", Year: "2011", Month: "7", Day: "20"},
		{Num: 614, Title: "Woodpecker", SafeTitle: "Woodpecker", Alt: "If you don't have an extension cord", Transcript: "A woodpecker! It's your birthday!", Year: "2009", Month: "7", Day: "24"},
		{Num: 1000, Title: "1000 Comics", SafeTitle: "1000 Comics", Alt: "Thank you for making me feel less alone.", Year: "2012", Month: "1", Day: "6"},
	}
	if err := upsertComics(ctx, db, recs); err != nil {
		t.Fatal(err)
	}
	// Re-upsert must not duplicate FTS rows.
	if err := upsertComics(ctx, db, recs[:1]); err != nil {
		t.Fatal(err)
	}
	var ftsRows int
	if err := db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM xkcd_comics_fts WHERE num = 936`).Scan(&ftsRows); err != nil || ftsRows != 1 {
		t.Fatalf("fts rows for 936 = %d (%v), want 1", ftsRows, err)
	}

	hits, err := ftsSearch(ctx, db, buildFTSQuery("password strength security", true), [4]float64{10, 10, 4, 1}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Num != 936 {
		t.Fatalf("relevant top hit = %+v, want 936", hits)
	}
	for _, h := range hits {
		if h.Num == 1000 {
			t.Fatalf("unrelated comic 1000 matched: %+v", hits)
		}
	}
	// Transcript-only match.
	hits, err = ftsSearch(ctx, db, buildFTSQuery("birthday", false), [4]float64{3, 3, 2, 1}, 10)
	if err != nil || len(hits) != 1 || hits[0].Num != 614 {
		t.Fatalf("transcript search = %+v %v, want [614]", hits, err)
	}
	// Negative: no match returns empty, not unrelated rows.
	hits, err = ftsSearch(ctx, db, buildFTSQuery("zeppelin", false), [4]float64{3, 3, 2, 1}, 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("expected no hits, got %+v %v", hits, err)
	}

	got, err := queryComics(ctx, db, `WHERE CAST(month AS INTEGER) = ? AND CAST(day AS INTEGER) = ? ORDER BY num`, 7, 24)
	if err != nil || len(got) != 1 || got[0].Num != 614 {
		t.Fatalf("on-this-day 07-24 = %+v %v", got, err)
	}
	from, to, _ := publishedWindow(2011, 0, "", "")
	got, err = queryComics(ctx, db, `WHERE pub_date >= ? AND pub_date <= ? ORDER BY pub_date, num`, from, to)
	if err != nil || len(got) != 2 || got[0].Num != 927 || got[1].Num != 936 {
		t.Fatalf("published 2011 = %+v %v", got, err)
	}
	count, maxNum, err := localComicStats(ctx, db)
	if err != nil || count != 4 || maxNum != 1000 {
		t.Fatalf("stats = %d %d %v", count, maxNum, err)
	}
	if err := metaSet(ctx, db, freshCursorKey, "3333"); err != nil {
		t.Fatal(err)
	}
	if v, ok, err := metaGet(ctx, db, freshCursorKey); err != nil || !ok || v != "3333" {
		t.Fatalf("metaGet = %q %v %v", v, ok, err)
	}
}

func TestCleanTextAndStripTags(t *testing.T) {
	garbled := "Oh dear" + string([]rune{0xe2, 0x80, 0x94}) + "did he break something?"
	if got := cleanText(garbled); got != "Oh dear—did he break something?" {
		t.Errorf("cleanText(garbled) = %q", got)
	}
	for _, keep := range []string{"café", "plain ascii", "em—dash", ""} {
		if got := cleanText(keep); got != keep {
			t.Errorf("cleanText(%q) changed it to %q", keep, got)
		}
	}
	if got := stripTags(`<span style="color: #0000ED">House</span> of Pancakes`); got != "House of Pancakes" {
		t.Errorf("stripTags = %q", got)
	}
}

func TestBoostRelevant(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	recs := []comicRec{
		{Num: 927, Title: "Standards", SafeTitle: "Standards", Alt: "Fortunately, the charging one has been solved now.", Year: "2011", Month: "7", Day: "20"},
		{Num: 2091, Title: "Countdown Standard", SafeTitle: "Countdown Standard", Alt: "standard standard standard", Year: "2019", Month: "1", Day: "1"},
		{Num: 327, Title: "Exploits of a Mom", SafeTitle: "Exploits of a Mom", Alt: "Her daughter is named Help I'm trapped in a driver's license factory.", Year: "2007", Month: "10", Day: "10"},
		{Num: 1, Title: "Barrel - Part 1", SafeTitle: "Barrel - Part 1", Alt: "Don't we all. Injection.", Year: "2006", Month: "1", Day: "1"},
	}
	if err := upsertComics(ctx, db, recs); err != nil {
		t.Fatal(err)
	}
	hits, err := ftsSearch(ctx, db, buildFTSQuery("standards", true), [4]float64{10, 10, 4, 1}, 25)
	if err != nil {
		t.Fatal(err)
	}
	hits, err = boostRelevant(ctx, db, "Standards", hits)
	if err != nil || len(hits) == 0 || hits[0].Num != 927 {
		t.Fatalf("exact title not first: %+v %v", hits, err)
	}
	hits, err = ftsSearch(ctx, db, buildFTSQuery("sql injection", true), [4]float64{10, 10, 4, 1}, 25)
	if err != nil {
		t.Fatal(err)
	}
	hits, err = boostRelevant(ctx, db, "SQL injection", hits)
	if err != nil || len(hits) == 0 || hits[0].Num != 327 {
		t.Fatalf("alias not first: %+v %v", hits, err)
	}
	for _, h := range hits[1:] {
		if h.Num == 327 {
			t.Fatalf("alias duplicated: %+v", hits)
		}
	}
}

func TestRepairComicJSON(t *testing.T) {
	in := []byte(`{"num":472,"title":"<span style=\"color: #0000ED\">House</span> of Pancakes","transcript":"dearâ\u0080\u0094did"}`)
	var got map[string]any
	if err := json.Unmarshal(repairComicJSON(in), &got); err != nil {
		t.Fatal(err)
	}
	if got["title"] != "House of Pancakes" || got["transcript"] != "dear—did" || got["num"] != float64(472) {
		t.Fatalf("repairComicJSON = %+v", got)
	}
	clean := []byte(`{"num":614,"title":"Woodpecker"}`)
	if string(repairComicJSON(clean)) != string(clean) {
		t.Fatal("clean input should be unchanged")
	}
	if string(repairComicJSON([]byte(`[1,2]`))) != `[1,2]` {
		t.Fatal("non-object should be unchanged")
	}
}

func TestClaimPatternIgnoresPlainSentences(t *testing.T) {
	refs := extractRefs("xkcd 927: it explains why standards proliferate. Also xkcd 936: Password Strength, and xkcd 1 (Barrel - Part 1).")
	if len(refs) != 3 {
		t.Fatalf("got %d refs: %+v", len(refs), refs)
	}
	want := []string{"", "Password Strength", "Barrel - Part 1"}
	for i, w := range want {
		if refs[i].claimed != w {
			t.Errorf("ref %d claimed = %q, want %q", i, refs[i].claimed, w)
		}
	}
}

func TestSafeImageBase(t *testing.T) {
	cases := map[string]string{
		"https://imgs.xkcd.com/comics/woodpecker.png": "woodpecker.png",
		`https://x/a\..\..\evil.png`:                  "evil.png",
		"https://x/..png":                             "_png",
		"https://x/":                                  "image",
	}
	for in, want := range cases {
		if got := safeImageBase(in); got != want {
			t.Errorf("safeImageBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClaimPatternSentenceStarters(t *testing.T) {
	for _, text := range []string{"xkcd 927: It explains why", "xkcd 927: This is relevant.", "xkcd 927: I love it", "xkcd 927 (see also 1000)"} {
		refs := extractRefs(text)
		if len(refs) != 1 || refs[0].claimed != "" {
			t.Errorf("extractRefs(%q) = %+v, want one ref with no claim", text, refs)
		}
	}
	refs := extractRefs("xkcd 927: Standards.\n")
	if len(refs) != 1 || refs[0].claimed != "Standards" {
		t.Errorf("single-word title claim = %+v", refs)
	}
}

func TestEnsureParentDirForFreshLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "dir", "data.db")
	if err := ensureParentDir(path); err != nil {
		t.Fatal(err)
	}
	if err := cliutil.WithFileLock(path+".fresh.lock", func() error { return nil }); err != nil {
		t.Fatalf("lock in new dir: %v", err)
	}
}

func TestLocalLatestRawShape(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := upsertComics(ctx, db, []comicRec{{Num: 3333, Title: "Canal Construction", SafeTitle: "Canal Construction", Year: "2026", Month: "12", Day: "4"}, {Num: 614, Title: "Woodpecker", Year: "2009", Month: "7", Day: "24"}}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	data, prov, err := localLatestRaw(ctx, path, "api_unreachable")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["num"] != float64(3333) || prov.Source != "local" || prov.Reason != "api_unreachable" {
		t.Fatalf("localLatestRaw = %s %+v", data, prov)
	}
	wrapped, err := wrapWithProvenance(data, prov)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(wrapped, &env); err != nil || env["results"] == nil || env["meta"] == nil {
		t.Fatalf("envelope = %s %v", wrapped, err)
	}
	if _, _, err := localLatestRaw(ctx, filepath.Join(t.TempDir(), "missing.db"), "user_requested"); err == nil {
		t.Fatal("expected not-found error for missing archive")
	}
}
