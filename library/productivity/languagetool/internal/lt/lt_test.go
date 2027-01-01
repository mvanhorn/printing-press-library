// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

func TestUTF16ToByteAndLineCol(t *testing.T) {
	doc := "héllo 😀 wörld\nsecond line"
	cases := []struct{ u16, wantByte int }{{0, 0}, {1, 1}, {2, 3}, {6, 7}, {8, 11}, {9, 12}}
	for _, c := range cases {
		if got := UTF16ToByte(doc, c.u16); got != c.wantByte {
			t.Fatalf("UTF16ToByte(%d)=%d want %d", c.u16, got, c.wantByte)
		}
	}
	idx := strings.Index(doc, "second")
	if l, col := LineCol(doc, idx+1); l != 2 || col != 2 {
		t.Fatalf("LineCol = %d:%d want 2:2", l, col)
	}
}

func TestMarkdownSegmentsRoundTripAndSkipCode(t *testing.T) {
	doc := "# Title\n\nSome text with `inline code` and [a link](https://example.com).\n\n```go\nfunc main() {}\n```\n\nMore text.\n"
	segs := MarkdownSegments(doc)
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
		if s.Markup && strings.Contains(s.Text, "Some text") {
			t.Fatalf("prose marked as markup: %q", s.Text)
		}
		if !s.Markup && (strings.Contains(s.Text, "func main") || strings.Contains(s.Text, "inline code") || strings.Contains(s.Text, "https://")) {
			t.Fatalf("code/url left as text: %q", s.Text)
		}
	}
	if b.String() != doc {
		t.Fatalf("segments do not round-trip")
	}
}

func TestChunkSegmentsRespectsMax(t *testing.T) {
	para := strings.Repeat("word ", 50) + "\n\n"
	doc := strings.Repeat(para, 40)
	chunks := ChunkSegments(PlainSegments(doc), 1000)
	if len(chunks) < 10 {
		t.Fatalf("expected many chunks, got %d", len(chunks))
	}
	var b strings.Builder
	for _, c := range chunks {
		if len(c.Raw()) > 1000 {
			t.Fatalf("chunk over max: %d", len(c.Raw()))
		}
		if doc[c.ByteStart:c.ByteStart+len(c.Raw())] != c.Raw() {
			t.Fatalf("chunk ByteStart mismatch")
		}
		b.WriteString(c.Raw())
	}
	if b.String() != doc {
		t.Fatalf("chunks do not reassemble the document")
	}
}

type fakeChecker struct{ calls int }

func (f *fakeChecker) Check(ctx context.Context, text, data string, p CheckParams) (*CheckResponse, error) {
	f.calls++
	r := &CheckResponse{}
	r.Language.Code = "en-US"
	if i := strings.Index(text, "eror"); i >= 0 {
		m := Match{Message: "Possible spelling mistake found.", Offset: len([]rune(text[:i])), Length: 4, Replacements: []Replacement{{Value: "error"}}}
		m.Rule = Rule{ID: "MORFOLOGIK_RULE_EN_US", IssueType: "misspelling", Category: Category{ID: "TYPOS"}}
		r.Matches = append(r.Matches, m)
	}
	return r, nil
}

func TestCheckDocumentMapsPositionsAcrossChunks(t *testing.T) {
	doc := strings.Repeat("Fine sentence here.\n\n", 30) + "An eror here.\n"
	fc := &fakeChecker{}
	res, err := CheckDocument(context.Background(), fc, "a.md", doc, false, 200, CheckParams{})
	if err != nil {
		t.Fatal(err)
	}
	if fc.calls < 2 {
		t.Fatalf("expected chunked requests, got %d", fc.calls)
	}
	if len(res.Diags) != 1 {
		t.Fatalf("want 1 diag, got %d", len(res.Diags))
	}
	d := res.Diags[0]
	if d.Line != 61 || d.Column != 4 || d.MatchedText != "eror" {
		t.Fatalf("got %d:%d %q", d.Line, d.Column, d.MatchedText)
	}
	fixed, edits := ApplyFixes(doc, res.Diags)
	if len(edits) != 1 || !strings.HasSuffix(fixed, "An error here.\n") {
		t.Fatalf("fix failed: %q", fixed[len(fixed)-20:])
	}
}

func TestFilterWordsAndCategories(t *testing.T) {
	ds := []Diag{
		{MatchedText: "Kubernetes", Rule: Rule{ID: "MORFOLOGIK", IssueType: "misspelling", Category: Category{ID: "TYPOS"}}},
		{MatchedText: "has", Rule: Rule{ID: "BASE_FORM", IssueType: "grammar", Category: Category{ID: "GRAMMAR"}}},
	}
	out, sup := Filter{Words: map[string]bool{"kubernetes": true}}.Apply(ds)
	if len(out) != 1 || sup != 1 || out[0].Rule.ID != "BASE_FORM" {
		t.Fatalf("word filter wrong: %+v %d", out, sup)
	}
	out, _ = Filter{Categories: []string{"typos"}}.Apply(ds)
	if len(out) != 1 || out[0].Rule.ID != "MORFOLOGIK" {
		t.Fatalf("category filter wrong")
	}
	out, _ = Filter{Rules: []string{"NOPE"}}.Apply(ds)
	if len(out) != 0 {
		t.Fatalf("negative rule filter kept %d", len(out))
	}
}

func TestRenderFormats(t *testing.T) {
	ds := []Diag{{File: "a.md", Line: 3, Column: 5, Message: "Bad, really", Rule: Rule{ID: "R1", IssueType: "grammar"}, Replacements: []string{"good"}}}
	gh, _ := Render("github", ds)
	if !strings.HasPrefix(gh, "::error file=a.md,line=3,col=5,title=LanguageTool R1::Bad, really") {
		t.Fatalf("github: %q", gh)
	}
	for _, f := range []string{"sarif", "junit", "checkstyle", "lint"} {
		out, err := Render(f, ds)
		if err != nil || !strings.Contains(out, "R1") {
			t.Fatalf("%s: %v %q", f, err, out)
		}
	}
	if _, err := Render("pdf", ds); err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func TestBudgetSummarize(t *testing.T) {
	files := []BudgetFile{{File: "a", Bytes: 100000, Requests: 6}, {File: "b", Bytes: 10, Requests: 1}}
	b := Summarize(files, 100010, 18000, 20, 75000)
	if b.TotalRequests != 7 || b.Bottleneck != "bytes_per_minute" || b.MinMinutes != 1.33 || !b.OverFreeTier {
		t.Fatalf("unexpected budget: %+v", b)
	}
	if e := Summarize(nil, 0, 18000, 20, 75000); e.Bottleneck != "none" || e.TotalRequests != 0 {
		t.Fatalf("empty budget wrong: %+v", e)
	}
}

func TestParseDiffHunks(t *testing.T) {
	diff := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -3,0 +4,2 @@\n+x\n+y\n@@ -10 +12 @@\n-a\n+b\n@@ -20,2 +22,0 @@\n-c\n-d\n"
	h := ParseDiffHunks(diff)
	rs := h["README.md"]
	if len(rs) != 2 || rs[0] != (LineRange{4, 5}) || rs[1] != (LineRange{12, 12}) {
		t.Fatalf("hunks: %+v", rs)
	}
	if !InRanges(5, rs) || InRanges(6, rs) {
		t.Fatal("InRanges wrong")
	}
}

func TestHistoryStoreRoundTrip(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	ds := []Diag{{File: "a.md", Line: 1, Column: 1, Rule: Rule{ID: "R1", Category: Category{ID: "GRAMMAR"}, IssueType: "grammar"}, Message: "m", Fingerprint: "f1", Replacements: []string{"x"}}}
	id, err := SaveRun(ctx, db, "check", "en-US", []string{"a.md"}, 100, ds)
	if err != nil || id != 1 {
		t.Fatalf("SaveRun: %v %d", err, id)
	}
	got, err := RunDiags(ctx, db, id)
	if err != nil || len(got) != 1 || got[0].Rule.ID != "R1" {
		t.Fatalf("RunDiags: %v %+v", err, got)
	}
	rows, words, err := StatsBy(ctx, db, "category", time.Time{}, "", 10)
	if err != nil || words != 100 || len(rows) != 1 || rows[0].Key != "GRAMMAR" || rows[0].PerThousand != 10 {
		t.Fatalf("StatsBy: %v %d %+v", err, words, rows)
	}
	if n, _ := AddWords(ctx, db, []string{"Kubernetes", "kubernetes"}); n != 1 {
		t.Fatalf("AddWords dedupe: %d", n)
	}
	set, _ := WordSet(ctx, db)
	if !set["kubernetes"] {
		t.Fatal("word missing")
	}
	// Two checkouts with the same relative name keep separate baselines,
	// and a fingerprint saved twice is stored with an occurrence count of 2.
	bm := []BaselineMatch{{Key: "/repo-a/a.md", Fingerprint: "f1"}, {Key: "/repo-a/a.md", Fingerprint: "f1"}}
	if n, err := SaveBaseline(ctx, db, []string{"/repo-a/a.md"}, bm); err != nil || n != 2 {
		t.Fatalf("SaveBaseline: %v %d", err, n)
	}
	if _, err := SaveBaseline(ctx, db, []string{"/repo-b/a.md"}, []BaselineMatch{{Key: "/repo-b/a.md", Fingerprint: "f9"}}); err != nil {
		t.Fatal(err)
	}
	counts, total, err := BaselineCounts(ctx, db, []string{"/repo-a/a.md"})
	if err != nil || total != 2 || counts["/repo-a/a.md\x00f1"] != 2 || len(counts) != 1 {
		t.Fatalf("baseline counts: %v %d %v", err, total, counts)
	}
}

func TestRunDoesNotPersistSentences(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	ds := []Diag{{File: "a.md", Line: 1, Column: 1, Rule: Rule{ID: "R1"}, Message: "m", MatchedText: "teh", Sentence: "My private sentence with teh typo.", Fingerprint: "f1"}}
	id, err := SaveRun(ctx, db, "check", "en-US", []string{"a.md"}, 6, ds)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(sentence,'') FROM lt_matches WHERE run_id=?`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "" {
		t.Fatalf("sentence persisted: %q", stored)
	}
}

func TestDiffBaselineCountsOccurrences(t *testing.T) {
	saved := map[string]int{"k\x00f1": 1, "k\x00f2": 1}
	cur := []BaselineMatch{{Key: "k", Fingerprint: "f1"}, {Key: "k", Fingerprint: "f1"}, {Key: "k", Fingerprint: "f3"}}
	newIdx, still, fixed := DiffBaseline(saved, cur)
	// The second copy of f1 is new even though its fingerprint is known.
	if len(newIdx) != 2 || newIdx[0] != 1 || newIdx[1] != 2 || still != 1 || fixed != 1 {
		t.Fatalf("diff: new=%v still=%d fixed=%d", newIdx, still, fixed)
	}
}

func TestFencedCodeSpansCommonMark(t *testing.T) {
	doc := "Intro.\n\n````md\nInside teh block\n```\nstill code\n```\n````\n\nAfter text.\n~~~\ntilde code\n```\nstill tilde\n~~~~\nTail.\n"
	spans := FencedCodeSpans(doc)
	if len(spans) != 2 {
		t.Fatalf("spans: %v", spans)
	}
	first := doc[spans[0][0]:spans[0][1]]
	if !strings.HasPrefix(first, "````md") || !strings.HasSuffix(first, "````") || !strings.Contains(first, "still code") {
		t.Fatalf("four-backtick block not kept whole: %q", first)
	}
	second := doc[spans[1][0]:spans[1][1]]
	if !strings.Contains(second, "still tilde") || !strings.HasSuffix(second, "~~~~") {
		t.Fatalf("tilde block closed by backticks: %q", second)
	}
	// Masked text must not reach LanguageTool as prose.
	var prose strings.Builder
	for _, seg := range MarkdownSegments(doc) {
		if !seg.Markup {
			prose.WriteString(seg.Text)
		}
	}
	if strings.Contains(prose.String(), "still code") || strings.Contains(prose.String(), "still tilde") {
		t.Fatalf("code leaked into prose: %q", prose.String())
	}
	// Unclosed fences run to the end of the document.
	if sp := FencedCodeSpans("a\n```\ncode"); len(sp) != 1 || sp[0][1] != len("a\n```\ncode") {
		t.Fatalf("unclosed: %v", sp)
	}
}

func TestByteWindowLimitsBytesPerMinute(t *testing.T) {
	now := time.Unix(0, 0)
	var slept time.Duration
	w := NewByteWindow(75000, time.Minute)
	w.now = func() time.Time { return now }
	w.sleep = func(_ context.Context, d time.Duration) error { slept += d; now = now.Add(d); return nil }
	for i := 0; i < 4; i++ {
		if err := w.Wait(context.Background(), 18000); err != nil {
			t.Fatal(err)
		}
	}
	if slept != 0 {
		t.Fatalf("72000 bytes should fit in the first minute, slept %v", slept)
	}
	// The fifth 18 KB request would exceed 75 KB in the window: it waits for
	// the first send to age out.
	if err := w.Wait(context.Background(), 18000); err != nil {
		t.Fatal(err)
	}
	if slept != time.Minute {
		t.Fatalf("fifth chunk waited %v, want 1m", slept)
	}
}

func TestParseDiffHunksQuotedAndSpacedPaths(t *testing.T) {
	diff := "+++ b/my notes.md\t\n@@ -1,0 +2,3 @@\n+++ \"b/caf\\303\\251.md\"\n@@ -0,0 +1 @@\n+++ /dev/null\n@@ -1 +0,0 @@\n"
	got := ParseDiffHunks(diff)
	if r := got["my notes.md"]; len(r) != 1 || r[0].Start != 2 || r[0].End != 4 {
		t.Fatalf("spaced path: %+v", got)
	}
	if r := got["café.md"]; len(r) != 1 || r[0].Start != 1 {
		t.Fatalf("quoted path: %+v", got)
	}
	if len(got) != 2 {
		t.Fatalf("unexpected files: %+v", got)
	}
}

func TestMarkdownSegmentsMasksLinkBrackets(t *testing.T) {
	doc := "See the [`skills`](https://example.com/skills) CLI and [docs](https://example.com \"Docs\") here."
	segs := MarkdownSegments(doc)
	var raw, prose strings.Builder
	for _, s := range segs {
		raw.WriteString(s.Text)
		if !s.Markup {
			prose.WriteString(s.Text)
		}
	}
	if raw.String() != doc {
		t.Fatalf("segments do not round-trip: %q", raw.String())
	}
	if p := prose.String(); strings.ContainsAny(p, "[]()") {
		t.Fatalf("link brackets leaked into checkable prose: %q", p)
	}
	if !strings.Contains(prose.String(), "docs") {
		t.Fatalf("link label should stay checkable prose: %q", prose.String())
	}
}

func TestMarkdownSegmentsInlineCodeCapitalizedAtSentenceStart(t *testing.T) {
	doc := "- **`stats`** groups matches.\n  _Indented note._\nRun it. `report` renders and uses `--format` too."
	segs := MarkdownSegments(doc)
	got := map[string]string{}
	for _, s := range segs {
		if s.Markup && strings.HasPrefix(s.Text, "`") {
			got[s.Text] = s.InterpretAs
		}
		if !s.Markup && strings.HasPrefix(s.Text, " ") && strings.Contains(s.Text, "Indented") {
			t.Fatalf("leading indentation leaked into prose: %q", s.Text)
		}
	}
	want := map[string]string{"`stats`": "Code", "`report`": "Code", "`--format`": "code"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("interpretAs for %s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestChunkSegmentsBreaksAtLineBoundary(t *testing.T) {
	doc := "First line here.\nSecond `code` sentence, and more words."
	chunks := ChunkSegments(MarkdownSegments(doc), 40)
	var raw strings.Builder
	for i, ch := range chunks {
		raw.WriteString(ch.Raw())
		if i > 0 && strings.HasPrefix(ch.Raw(), ",") {
			t.Fatalf("chunk %d opens mid-sentence: %q", i, ch.Raw())
		}
		if len(ch.Raw()) > 40 {
			t.Fatalf("chunk %d exceeds max: %d", i, len(ch.Raw()))
		}
	}
	if raw.String() != doc {
		t.Fatalf("chunks do not round-trip: %q", raw.String())
	}
	if !strings.HasPrefix(chunks[1].Raw(), "Second") {
		t.Fatalf("second chunk should start at the line boundary: %q", chunks[1].Raw())
	}
}

func TestMarkdownSegmentsMasksHTMLComments(t *testing.T) {
	doc := "Intro text.\n<!-- pp-anchor-name -->\nRun budget <files> first.<br>"
	for _, s := range MarkdownSegments(doc) {
		if !s.Markup && strings.Contains(s.Text, "pp-anchor-name") {
			t.Fatalf("HTML comment checked as prose: %q", s.Text)
		}
		if s.Text == "<files>" && s.InterpretAs != "code" {
			t.Fatalf("inline placeholder should read as a word, got %q", s.InterpretAs)
		}
		if s.Text == "<br>" && s.InterpretAs != "" {
			t.Fatalf("real tag should be dropped, got %q", s.InterpretAs)
		}
	}
}

func TestJoinReplacementsShowsRemoval(t *testing.T) {
	if got := joinReplacements([]string{"", "x"}); got != "(remove), x" {
		t.Fatalf("joinReplacements = %q", got)
	}
}

func TestStatsBySampleFromSameMatch(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	ds := []Diag{
		{File: "a.md", Rule: Rule{ID: "R1"}, Message: "zzz message", MatchedText: "aaa", Fingerprint: "f1"},
		{File: "a.md", Rule: Rule{ID: "R2"}, Message: "aaa message", MatchedText: "zzz", Fingerprint: "f2"},
	}
	if _, err := SaveRun(ctx, db, "check", "en-US", []string{"a.md"}, 100, ds); err != nil {
		t.Fatal(err)
	}
	rows, _, err := StatsBy(ctx, db, "file", time.Time{}, "", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("StatsBy: %v %+v", err, rows)
	}
	r := rows[0]
	pair := r.SampleMessage + "|" + r.SampleText
	if pair != "zzz message|aaa" && pair != "aaa message|zzz" {
		t.Fatalf("sample message and text come from different matches: %q", pair)
	}
	if r.PerThousand != 0 {
		t.Fatalf("--by file should not report a per-1k ratio: %v", r.PerThousand)
	}
}

func TestFencedCodeSpansInsideListItems(t *testing.T) {
	doc := "1. Install it:\n\n    ```sh\n    go install teh tool\n    ```\n\nReal prose here.\n"
	spans := FencedCodeSpans(doc)
	if len(spans) != 1 {
		t.Fatalf("spans = %v, want one fence inside the list item", spans)
	}
	got := doc[spans[0][0]:spans[0][1]]
	if !strings.Contains(got, "go install teh tool") || strings.Contains(got, "Real prose") {
		t.Fatalf("fence = %q", got)
	}
	// Nested list two levels deep, and a fence on the item's own line.
	doc2 := "- a\n  - b\n\n      ~~~\n      code\n      ~~~\n- ```\n  more code\n  ```\nafter\n"
	spans = FencedCodeSpans(doc2)
	if len(spans) != 2 {
		t.Fatalf("nested spans = %v", spans)
	}
	for _, sp := range spans {
		if strings.Contains(doc2[sp[0]:sp[1]], "after") {
			t.Fatalf("fence swallowed trailing prose: %q", doc2[sp[0]:sp[1]])
		}
	}
	// Outside a list, four spaces is an indented code block, not a fence.
	if spans := FencedCodeSpans("para\n\n    ```\n    x\n"); len(spans) != 0 {
		t.Fatalf("top-level 4-space fence opened: %v", spans)
	}
	// The code inside the list item is masked from prose segments.
	for _, s := range MarkdownSegments(doc) {
		if !s.Markup && strings.Contains(s.Text, "teh") {
			t.Fatalf("list-item code checked as prose: %q", s.Text)
		}
	}
}

func TestFencedCodeSpansIgnoreHTMLComments(t *testing.T) {
	doc := "<!--\n```\nexample\n-->\n\nReal prose with teh typo.\n"
	if spans := FencedCodeSpans(doc); len(spans) != 0 {
		t.Fatalf("fence opened inside a comment: %v", spans)
	}
	found := false
	for _, s := range MarkdownSegments(doc) {
		if !s.Markup && strings.Contains(s.Text, "Real prose with teh typo.") {
			found = true
		}
	}
	if !found {
		t.Fatal("prose after a commented-out fence was not checked")
	}
	// A comment closed on the same line does not suppress a later fence, and
	// "<!--" inside inline code does not open a comment.
	doc2 := "Use `<!--` here. <!-- x -->\n```\ncode\n```\nafter\n"
	spans := FencedCodeSpans(doc2)
	if len(spans) != 1 || strings.Contains(doc2[spans[0][0]:spans[0][1]], "after") {
		t.Fatalf("spans = %v", spans)
	}
}

// TestFencedCodeSpansCommonMarkSpec runs CommonMark 0.31 spec examples for
// fenced code (4.5), blockquotes (5.1), list items (5.2) and HTML comment
// blocks (4.6). code lists text that must be inside a fence; prose lists text
// that must not be.
func TestFencedCodeSpansCommonMarkSpec(t *testing.T) {
	cases := []struct {
		name        string
		doc         string
		code, prose []string
	}{
		{"119 backticks", "```\n<\n >\n```\n", []string{"<\n >"}, nil},
		{"121 two backticks is inline", "``\nfoo\n``\n", nil, []string{"foo"}},
		{"122 tilde inside backtick fence", "```\naaa\n~~~\n```\nafter\n", []string{"aaa\n~~~"}, []string{"after"}},
		{"123 backtick inside tilde fence", "~~~\naaa\n```\n~~~\nafter\n", []string{"aaa\n```"}, []string{"after"}},
		{"124 shorter fence does not close", "````\naaa\n```\n``````\nafter\n", []string{"aaa\n```"}, []string{"after"}},
		{"126 unclosed empty fence", "```", []string{"```"}, nil},
		{"127 unclosed fence runs to EOF", "`````\n\n```\naaa\n", []string{"aaa"}, nil},
		{"128 fence closes with its blockquote", "> ```\n> aaa\n\nbbb\n", []string{"aaa"}, []string{"bbb"}},
		{"131 fence indented one space", " ```\n aaa\naaa\n```\nafter\n", []string{"aaa\naaa"}, []string{"after"}},
		{"134 four spaces is not a fence", "    ```\n    aaa\n    ```\n", nil, []string{"aaa"}},
		{"135 closing fence indented two", "```\naaa\n  ```\nafter\n", []string{"aaa"}, []string{"after"}},
		{"137 closing fence indented four does not close", "```\naaa\n    ```\nstill code\n", []string{"still code"}, nil},
		{"138 inline code span is not a fence", "``` ```\naaa\n", nil, []string{"aaa"}},
		{"139 closing fence cannot have spaces inside", "~~~~~~\naaa\n~~~ ~~\nstill code\n", []string{"still code"}, nil},
		{"140 fence interrupts a paragraph", "foo\n```\nbar\n```\nbaz\n", []string{"bar"}, []string{"foo", "baz"}},
		{"145 backtick info with backtick is not a fence", "``` aa ```\nfoo\n", nil, []string{"foo"}},
		{"146 tilde info may contain backticks", "~~~ aa ``` ~~~\nfoo\n~~~\nafter\n", []string{"foo"}, []string{"after"}},
		{"147 closing fence cannot have info", "```\n``` aaa\n```\nafter\n", []string{"``` aaa"}, []string{"after"}},
		{"5.2 fence in item with blank lines", "- a\n- ```\n  b\n\n\n  ```\n- c\n", []string{"b"}, []string{"c"}},
		{"5.2 fence then paragraph in ordered item", "1. ```\n   foo\n   ```\n\n   bar\n", []string{"foo"}, []string{"bar"}},
		{"5.2 fence after blockquote in item", "- a\n  > b\n  ```\n  c\n  ```\n- d\n", []string{"c"}, []string{"b", "d"}},
		{"5.2 item starting blank", "-\n  foo\n-\n  ```\n  bar\n  ```\n- baz\n", []string{"bar"}, []string{"foo", "baz"}},
		{"5.2 nested list fence", "- a\n  - b\n\n      ~~~\n      code\n      ~~~\n- after\n", []string{"code"}, []string{"after"}},
		{"unclosed item fence then sibling item", "- ~~~\n  code\n\n- This are wrong.\n", []string{"code"}, []string{"This are wrong."}},
		{"unclosed item fence then top-level prose", "1. ```\n   code\n\nThis are wrong.\n", []string{"code"}, []string{"This are wrong."}},
		{"unclosed indented item fence then sibling", "- intro\n\n  ```\n  code\n- This are wrong.\n", []string{"code"}, []string{"This are wrong."}},
		{"blockquote fence closed", "> ```\n> code\n> ```\n> prose\n", []string{"code"}, []string{"prose"}},
		{"unclosed blockquote fence ends with quote", "> ~~~\n> code\nThis are wrong.\n", []string{"code"}, []string{"This are wrong."}},
		{"list inside blockquote", "> - ```\n>   code\n> - This are wrong.\n", []string{"code"}, []string{"This are wrong."}},
		{"fence line inside comment block", "<!--\n```\nexample\n-->\n\nReal prose.\n", nil, []string{"Real prose."}},
		{"comment closed on its line", "<!-- x -->\n```\ncode\n```\nafter\n", []string{"code"}, []string{"after"}},
		{"comment in list item ends with item", "- <!--\n  ```\n- Real prose.\n", nil, []string{"Real prose."}},
		{"inline code mentioning comment", "Use `<!--` here.\n```\ncode\n```\nafter\n", []string{"code"}, []string{"after"}},
		{"fence content looking like comment", "```\n<!--\n```\nReal prose.\n", []string{"<!--"}, []string{"Real prose."}},
		{"new fence after blockquote fence is not its closer", "> ```\n> code\n```\nteh code\n```\nafter\n", []string{"code", "teh code"}, []string{"after"}},
		{"new fence after list item fence is not its closer", "- ```\n  code\n```\nteh code\n```\nafter\n", []string{"code", "teh code"}, []string{"after"}},
		{"new fence after nested quote fence is not its closer", "> > ~~~\n> > code\n> ~~~\n> teh code\n> ~~~\nafter\n", []string{"teh code"}, []string{"after"}},
		{"list then quote then fence", "1. Intro\n\n   > Quote\n\n   ~~~sh\n   echo teh\n   ~~~\n", []string{"echo teh"}, []string{"Intro", "Quote"}},
		{"list then quote then unclosed fence then sibling", "1. Intro\n\n   > Quote\n\n   ~~~sh\n   echo teh\n2. This are wrong.\n", []string{"echo teh"}, []string{"This are wrong."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := FencedCodeSpans(tc.doc)
			in := func(sub string) bool {
				i := strings.Index(tc.doc, sub)
				if i < 0 {
					t.Fatalf("fixture lacks %q", sub)
				}
				for _, sp := range spans {
					if i >= sp[0] && i+len(sub) <= sp[1] {
						return true
					}
				}
				return false
			}
			for _, c := range tc.code {
				if !in(c) {
					t.Errorf("%q should be fenced code; spans %v", c, spans)
				}
			}
			for _, p := range tc.prose {
				i := strings.Index(tc.doc, p)
				for _, sp := range spans {
					if i < sp[1] && i+len(p) > sp[0] {
						t.Errorf("%q should be prose; spans %v", p, spans)
					}
				}
			}
		})
	}
}

// The prose after an unclosed fence in a list item is still sent as text.
func TestUnclosedListFenceKeepsLaterProse(t *testing.T) {
	for _, doc := range []string{"- ~~~\n  code\n\n- This are wrong.\n", "1. ```\n   code\n\nThis are wrong.\n"} {
		found := false
		for _, s := range MarkdownSegments(doc) {
			if !s.Markup && strings.Contains(s.Text, "This are wrong.") {
				found = true
			}
			if !s.Markup && strings.Contains(s.Text, "code") {
				t.Fatalf("%q: fenced code checked as prose", doc)
			}
		}
		if !found {
			t.Fatalf("%q: prose after the list item was hidden", doc)
		}
	}
}

// Every code and raw HTML node is masked and everything else is checked,
// following goldmark's CommonMark block structure.
func TestMarkdownSegmentsMaskCodeAndHTMLNodes(t *testing.T) {
	doc := "1. Intro\n\n   > Quote\n\n   ~~~sh\n   echo teh\n   ~~~\n\nPara one.\n\n    indented teh code\n\n<div>\nblock teh html\n</div>\n\nUse `teh flag` and <kbd>Ctrl</kbd> <!-- teh note --> here.\n"
	var prose strings.Builder
	for _, s := range MarkdownSegments(doc) {
		if !s.Markup {
			prose.WriteString(s.Text)
		}
	}
	got := prose.String()
	if strings.Contains(got, "teh") {
		t.Fatalf("code or HTML checked as prose: %q", got)
	}
	for _, want := range []string{"Intro", "Quote", "Para one.", "Use", "Ctrl", "here."} {
		if !strings.Contains(got, want) {
			t.Fatalf("prose %q was masked: %q", want, got)
		}
	}
	// Segments still concatenate back to the document.
	var all strings.Builder
	for _, s := range MarkdownSegments(doc) {
		all.WriteString(s.Text)
	}
	if all.String() != doc {
		t.Fatal("segments do not reassemble the document")
	}
}

// A fence that opens right after a blockquote or list item fence ends is its
// own block: the closer check must not swallow its opening line, and its
// content stays masked.
func TestAdjacentFenceBlocksStayMasked(t *testing.T) {
	for _, doc := range []string{"> ```\n> code\n```\nteh code\n```\nThis are wrong.\n", "- ```\n  code\n```\nteh code\n```\nThis are wrong.\n"} {
		spans := FencedCodeSpans(doc)
		if len(spans) != 2 {
			t.Fatalf("%q: spans = %v, want two blocks", doc, spans)
		}
		if spans[0][1] >= spans[1][0] {
			t.Fatalf("%q: first block %v runs into the second %v", doc, spans[0], spans[1])
		}
		var prose strings.Builder
		for _, s := range MarkdownSegments(doc) {
			if !s.Markup {
				prose.WriteString(s.Text)
			}
		}
		if strings.Contains(prose.String(), "teh") || !strings.Contains(prose.String(), "This are wrong.") {
			t.Fatalf("%q: prose = %q", doc, prose.String())
		}
	}
}

// PlanFile must count the exact same form-encoded request bytes that Client.do
// charges against ByteWindow, including URL-encoding of multi-byte Unicode,
// Markdown annotation JSON and form fields.
func TestPlanFileMatchesEncodedRequestBytes(t *testing.T) {
	cases := []struct {
		name     string
		doc      string
		markdown bool
		maxBytes int
	}{
		{
			name:     "chinese_54kb",
			doc:      strings.Repeat("中文", 9000), // 54,000 UTF-8 bytes -> ~162 KB form-encoded
			markdown: false,
			maxBytes: DefaultChunkBytes,
		},
		{
			name:     "markdown_with_code_and_links",
			doc:      "# Title\n\nSee [docs](https://example.com) and `inline_code`.\n\n```go\nfunc main() {}\n```\n\nMore prose.\n",
			markdown: true,
			maxBytes: DefaultChunkBytes,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sentBytes, reqs int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				sentBytes += len(b)
				reqs++
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[]}`))
			}))
			defer srv.Close()

			c := NewClient(srv.URL+"/v2", 5*time.Second, 0)
			if _, err := CheckDocument(context.Background(), c, "doc", tc.doc, tc.markdown, tc.maxBytes, CheckParams{}); err != nil {
				t.Fatalf("CheckDocument: %v", err)
			}
			bf, plannedBytes := PlanFile("doc", tc.doc, tc.markdown, tc.maxBytes)
			if bf.Requests != reqs {
				t.Fatalf("planned requests = %d, sent = %d", bf.Requests, reqs)
			}
			if plannedBytes != sentBytes {
				t.Fatalf("planned encoded bytes = %d, actual HTTP body bytes = %d", plannedBytes, sentBytes)
			}
			if tc.name == "chinese_54kb" {
				summary := Summarize([]BudgetFile{bf}, plannedBytes, tc.maxBytes, FreeTierRequestsPerMinute, FreeTierBytesPerMinute)
				if !summary.OverFreeTier {
					t.Fatalf("54KB Chinese batch should be over free tier: %+v", summary)
				}
				if summary.Bottleneck != "bytes_per_minute" || summary.MinMinutes <= 1 {
					t.Fatalf("54KB Chinese batch summary = %+v, want bytes_per_minute > 1 min", summary)
				}
			}
		})
	}
}

// splitText and CheckDocument must never split a multi-byte UTF-8 rune even
// when maxBytes is smaller than a single character.
func TestSplitTextPreservesUnicodeWithSmallLimit(t *testing.T) {
	for _, doc := range []string{"中文", "😀🚀", "a😀b", "中 文"} {
		for _, max := range []int{1, 2, 3} {
			pieces := splitText(doc, max)
			var joined strings.Builder
			for i, p := range pieces {
				if p == "" {
					t.Fatalf("doc=%q max=%d piece %d is empty", doc, max, i)
				}
				if !utf8.ValidString(p) {
					t.Fatalf("doc=%q max=%d piece %d is invalid UTF-8: %q", doc, max, i, p)
				}
				joined.WriteString(p)
			}
			if joined.String() != doc {
				t.Fatalf("doc=%q max=%d round-trip = %q", doc, max, joined.String())
			}
		}
	}

	// End-to-end check with --max-request-bytes 1 on multi-byte text.
	doc := "中文"
	var seen []string
	fc := &recordingChecker{onCheck: func(text string) {
		if !utf8.ValidString(text) {
			t.Errorf("sent invalid UTF-8 chunk: %q", text)
		}
		seen = append(seen, text)
	}}
	res, err := CheckDocument(context.Background(), fc, "u.txt", doc, false, 1, CheckParams{})
	if err != nil {
		t.Fatalf("CheckDocument: %v", err)
	}
	if strings.Join(seen, "") != doc || len(seen) != 2 {
		t.Fatalf("chunks = %q, want [中 文]", seen)
	}
	if len(res.Diags) != 1 || res.Diags[0].Line != 1 || res.Diags[0].Column != 2 || res.Diags[0].MatchedText != "文" {
		t.Fatalf("diags = %+v, want 1:2 matched '文'", res.Diags)
	}
}

type recordingChecker struct {
	onCheck func(text string)
}

func (r *recordingChecker) Check(_ context.Context, text, _ string, _ CheckParams) (*CheckResponse, error) {
	if r.onCheck != nil {
		r.onCheck(text)
	}
	resp := &CheckResponse{}
	resp.Language.Code = "zh-CN"
	if text == "文" {
		resp.Matches = []Match{{
			Message: "test",
			Offset:  0,
			Length:  1,
			Rule:    Rule{ID: "TEST"},
		}}
	}
	return resp, nil
}
