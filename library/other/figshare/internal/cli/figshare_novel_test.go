// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored behavior tests for the figshare novel commands.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/cliutil/testenv"
)

func TestParseFigshareRef(t *testing.T) {
	cases := []struct {
		in      string
		id      int64
		version int
		doi     string
		wantErr bool
	}{
		{in: "33458047", id: 33458047},
		{in: "10.6084/m9.figshare.33458047.v2", id: 33458047, version: 2, doi: "10.6084/m9.figshare.33458047.v2"},
		{in: "https://doi.org/10.6084/m9.figshare.33458047", id: 33458047, doi: "10.6084/m9.figshare.33458047"},
		{in: "doi:10.6084/M9.FIGSHARE.123", id: 123, doi: "10.6084/M9.FIGSHARE.123"},
		{in: "https://figshare.com/articles/dataset/Some_title/33458047/3", id: 33458047, version: 3},
		{in: "https://figshare.com/articles/dataset/Some_title/33458047", id: 33458047},
		{in: "https://figshare.com/articles/dataset/2020/33458047", id: 33458047},
		{in: "https://figshare.com/articles/dataset/2020/33458047/2", id: 33458047, version: 2},
		{in: "doi.org/10.6084/m9.figshare.33458047", id: 33458047, doi: "10.6084/m9.figshare.33458047"},
		{in: "https://www.doi.org/10.6084/m9.figshare.33458047.v1", id: 33458047, version: 1, doi: "10.6084/m9.figshare.33458047.v1"},
		{in: "10.6084/m9.figshare.c.8887554", wantErr: true},
		{in: "https://doi.org/10.17028/rd.lboro.c.8091436", wantErr: true},
		{in: "https://evilfigshare.com/articles/x/33458047", wantErr: true},
		{in: "10.1371/journal.pone.0123456", doi: "10.1371/journal.pone.0123456"},
		{in: "https://example.com/articles/1234567", wantErr: true},
		{in: "not-a-ref", wantErr: true},
		{in: "-5", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tc := range cases {
		got, err := parseFigshareRef(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseFigshareRef(%q) expected error, got %+v", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseFigshareRef(%q) error: %v", tc.in, err)
			continue
		}
		if got.ArticleID != tc.id || got.Version != tc.version || got.DOI != tc.doi {
			t.Errorf("parseFigshareRef(%q) = %+v, want id=%d version=%d doi=%q", tc.in, got, tc.id, tc.version, tc.doi)
		}
	}
}

func TestCleanFigshareText(t *testing.T) {
	in := `<b>Spatial heterogeneity</b> &amp; <b><i>Amorphophallus</i></b>`
	if got := cleanFigshareText(in); got != "Spatial heterogeneity & Amorphophallus" {
		t.Fatalf("cleanFigshareText = %q", got)
	}
}

func TestDiffArticleVersions(t *testing.T) {
	a := fsArticle{Title: "Old", Tags: []string{"b", "a"}}
	b := fsArticle{Title: "New", Tags: []string{"a", "b"}}
	af := []fsFile{{Name: "keep.csv", ComputedMD5: "1", Size: 10}, {Name: "gone.csv", ComputedMD5: "2"}, {Name: "edit.csv", ComputedMD5: "3", Size: 5}}
	bf := []fsFile{{Name: "keep.csv", ComputedMD5: "1", Size: 10}, {Name: "new.csv", SuppliedMD5: "4"}, {Name: "edit.csv", ComputedMD5: "9", Size: 6}}
	v := diffArticleVersions(a, b, af, bf)
	if v.Identical {
		t.Fatal("expected differences")
	}
	if len(v.FilesAdded) != 1 || v.FilesAdded[0].Name != "new.csv" || v.FilesAdded[0].ToMD5 != "4" {
		t.Errorf("added = %+v", v.FilesAdded)
	}
	if len(v.FilesRemoved) != 1 || v.FilesRemoved[0].Name != "gone.csv" {
		t.Errorf("removed = %+v", v.FilesRemoved)
	}
	if len(v.FilesChanged) != 1 || v.FilesChanged[0].ToMD5 != "9" {
		t.Errorf("changed = %+v", v.FilesChanged)
	}
	if v.FilesSame != 1 {
		t.Errorf("unchanged = %d", v.FilesSame)
	}
	if len(v.FieldsChanged) != 1 || v.FieldsChanged[0].Field != "title" {
		t.Errorf("fields = %+v (tag order must not count as a change)", v.FieldsChanged)
	}

	same := diffArticleVersions(a, a, af, af)
	if !same.Identical || len(same.FilesAdded) != 0 || len(same.FieldsChanged) != 0 {
		t.Errorf("identical versions reported changes: %+v", same)
	}
	raw, _ := json.Marshal(same)
	if strings.Contains(string(raw), "null") {
		t.Errorf("empty diff should marshal lists as [], got %s", raw)
	}
}

func TestEvaluateReuse(t *testing.T) {
	ccby := &fsLicense{Name: "CC BY 4.0"}
	allowed := map[string]bool{normalizeLicense("cc-by"): true, normalizeLicense("CC0"): true}
	cases := []struct {
		name    string
		art     fsArticle
		allowed map[string]bool
		ok      bool
	}{
		{"open license allowed", fsArticle{License: ccby}, allowed, true},
		{"no allowlist ignores license", fsArticle{License: &fsLicense{Name: "MIT"}}, nil, true},
		{"license outside allowlist", fsArticle{License: &fsLicense{Name: "CC BY-NC 4.0"}}, allowed, false},
		{"unknown license fails allowlist", fsArticle{}, allowed, false},
		{"embargoed always flagged", fsArticle{License: ccby, IsEmbargoed: true, EmbargoDate: "2027-01-01"}, nil, false},
		{"confidential always flagged", fsArticle{License: ccby, IsConfidential: true}, nil, false},
	}
	for _, tc := range cases {
		row := evaluateReuse(tc.art, tc.allowed)
		if row.OK != tc.ok {
			t.Errorf("%s: ok=%v problems=%v", tc.name, row.OK, row.Problems)
		}
		if row.Problems == nil {
			t.Errorf("%s: problems must be non-nil", tc.name)
		}
	}
	if got := evaluateReuse(fsArticle{}, nil).License; got != "unknown" {
		t.Errorf("missing license should render as unknown, got %q", got)
	}
}

func TestFormatCitation(t *testing.T) {
	a := fsArticle{
		ID: 33458047, Version: 2, Title: "Soil data & more", DOI: "10.6084/m9.figshare.33458047.v2",
		DefinedTypeName: "dataset", PublishedDate: "2026-12-05T11:14:49Z",
		Authors: []fsAuthor{{FullName: "Jane Q Smith"}, {FullName: "Li Wei"}},
	}
	bib, err := formatCitation(a, "bibtex")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@misc{figshare_33458047_v2,", "author = {Smith, Jane Q and Wei, Li}", `title = {{Soil data \& more}}`, "year = {2026}", "doi = {10.6084/m9.figshare.33458047.v2}"} {
		if !strings.Contains(bib, want) {
			t.Errorf("bibtex missing %q:\n%s", want, bib)
		}
	}
	ris, _ := formatCitation(a, "ris")
	if !strings.HasPrefix(ris, "TY  - DATA\n") || !strings.Contains(ris, "AU  - Smith, Jane Q\n") || !strings.HasSuffix(ris, "ER  - ") {
		t.Errorf("ris output wrong:\n%s", ris)
	}
	apa, _ := formatCitation(a, "apa")
	if apa != "Smith, J. Q., & Wei, L. (2026). Soil data & more [Data set]. figshare. https://doi.org/10.6084/m9.figshare.33458047.v2" {
		t.Errorf("apa = %q", apa)
	}
	noAuthor := a
	noAuthor.Authors = nil
	apa2, _ := formatCitation(noAuthor, "apa")
	if !strings.HasPrefix(apa2, "Soil data & more [Data set]. (2026).") {
		t.Errorf("apa without authors = %q", apa2)
	}
	csl, _ := formatCitation(a, "csl-json")
	var item map[string]any
	if err := json.Unmarshal([]byte(csl), &item); err != nil {
		t.Fatalf("csl-json not valid JSON: %v", err)
	}
	if item["type"] != "dataset" || item["DOI"] != a.DOI {
		t.Errorf("csl-json fields wrong: %v", item)
	}
	if strings.Contains(csl, `"2026"`) || !strings.Contains(csl, "2026") {
		t.Errorf("csl-json issued year must be an integer: %s", csl)
	}
	noDOI := a
	noDOI.DOI = ""
	if c2, _ := formatCitation(noDOI, "csl-json"); strings.Contains(c2, `"DOI"`) {
		t.Errorf("csl-json must omit empty DOI: %s", c2)
	}
	dotted := a
	dotted.Title = "DMH."
	dotted.DefinedTypeName = "figure"
	if apa3, _ := formatCitation(dotted, "apa"); !strings.Contains(apa3, "DMH [Figure].") {
		t.Errorf("apa trailing period not trimmed: %q", apa3)
	}
	if _, err := formatCitation(a, "mla"); err == nil {
		t.Error("unknown format should error")
	}
}

func TestMatchItemTypeAndCategory(t *testing.T) {
	types := []fsItemType{{ID: 3, Name: "dataset", StringID: "dataset"}, {ID: 6, Name: "journal contribution", StringID: "journal_contribution"}}
	for in, want := range map[string]int64{"dataset": 3, "Datasets": 3, "3": 3, "journal_contribution": 6, "Journal Contribution": 6} {
		got, err := matchItemType(types, in)
		if err != nil || got.ID != want {
			t.Errorf("matchItemType(%q) = %+v, %v; want id %d", in, got, err, want)
		}
	}
	if _, err := matchItemType(types, "spaceship"); err == nil {
		t.Error("unknown item type should error")
	}
	cats := []fsCategoryNode{{ID: 1, Title: "Soil sciences"}, {ID: 2, Title: "Soil biology"}, {ID: 3, Title: "Ecology"}}
	if c, err := resolveCategory(cats, "soil SCIENCES"); err != nil || c.ID != 1 {
		t.Errorf("exact match failed: %+v %v", c, err)
	}
	if c, err := resolveCategory(cats, "ecol"); err != nil || c.ID != 3 {
		t.Errorf("unique substring failed: %+v %v", c, err)
	}
	if _, err := resolveCategory(cats, "soil"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("ambiguous match should error, got %v", err)
	}
	if _, err := resolveCategory(cats, "astronomy"); err == nil {
		t.Error("no match should error")
	}
}

func TestVerifyAgainstDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := []fsFile{
		{Name: "a.txt", ComputedMD5: "b1946ac92492d2347c6235b4d2611184", Size: 6},
		{Name: "b.txt", ComputedMD5: "00000000000000000000000000000000", Size: 7},
		{Name: "c.txt", ComputedMD5: "ffffffffffffffffffffffffffffffff", Size: 3},
	}
	v, err := verifyAgainstDir(dir, files, false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Matched != 1 || v.Mismatched != 1 || v.Missing != 1 || v.OK {
		t.Errorf("counts wrong: %+v", v)
	}
	if len(v.ExtraLocal) != 1 || v.ExtraLocal[0] != "extra.bin" {
		t.Errorf("extra_local = %v", v.ExtraLocal)
	}
	link, _ := verifyAgainstDir(dir, []fsFile{files[0], {Name: "remote.zip", IsLinkOnly: true}}, false)
	if !link.OK || link.Files[1].Status != "link_only" {
		t.Errorf("link-only files must not count as missing: %+v", link)
	}
	all, _ := verifyAgainstDir(dir, files[:1], false)
	if !all.OK {
		t.Errorf("single matching file should be ok: %+v", all)
	}
}

func TestParseTargetArgs(t *testing.T) {
	if k, id, err := parseTargetArgs([]string{"33458047"}); err != nil || k != "article" || id != "33458047" {
		t.Errorf("bare id: %s %s %v", k, id, err)
	}
	if k, _, err := parseTargetArgs([]string{"Collections", "1"}); err != nil || k != "collection" {
		t.Errorf("collection: %s %v", k, err)
	}
	if _, _, err := parseTargetArgs([]string{"folder", "1"}); err == nil {
		t.Error("unknown kind should error")
	}
}

func TestStripDOIVersion(t *testing.T) {
	if got := stripDOIVersion(" 10.6084/M9.figshare.1.v3 "); got != "10.6084/m9.figshare.1" {
		t.Errorf("stripDOIVersion = %q", got)
	}
	if stripDOIVersion("10.1371/journal.pone.0000001.g009") == stripDOIVersion("10.1371/journal.pone.0000001") {
		t.Error("figure DOI must not equal paper DOI")
	}
}

// Greptile #2581: a size-only match without a published checksum must not pass.
func TestVerifyUnverifiedIsNotOK(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := []fsFile{{Name: "a.txt", Size: 6}}
	v, err := verifyAgainstDir(dir, files, false)
	if err != nil {
		t.Fatal(err)
	}
	if v.OK || v.Unverified != 1 || v.Files[0].Status != "unverified" {
		t.Errorf("unverified file must make ok=false: %+v", v)
	}
	allowed, _ := verifyAgainstDir(dir, files, true)
	if !allowed.OK || allowed.Unverified != 1 {
		t.Errorf("--allow-unverified should accept size-only match: %+v", allowed)
	}
	wrongSize, _ := verifyAgainstDir(dir, []fsFile{{Name: "a.txt", Size: 7}}, true)
	if wrongSize.OK || wrongSize.Files[0].Status != "size_mismatch" {
		t.Errorf("size mismatch must still fail: %+v", wrongSize)
	}
}

// Greptile #2581: verify reads the local filesystem and must stay CLI-only.
func TestVerifyHiddenFromMCP(t *testing.T) {
	cmd := newNovelVerifyCmd(&rootFlags{})
	if cmd.Annotations["mcp:hidden"] != "true" {
		t.Errorf("verify must be mcp:hidden, got %v", cmd.Annotations)
	}
	if _, ok := cmd.Annotations["mcp:read-flags"]; ok {
		t.Error("verify must not expose filesystem flags to MCP")
	}
}

// Greptile #2581: reuse-check --fail must not pass an audit cut short at --max-articles.
func TestReuseGateFailsWhenIncomplete(t *testing.T) {
	clean := reuseView{Complete: true}
	if reuseGateFails(clean) {
		t.Error("complete clean audit should pass")
	}
	if !reuseGateFails(reuseView{Complete: false, Truncated: true}) {
		t.Error("truncated audit must fail under --fail")
	}
	if !reuseGateFails(reuseView{Complete: true, Violations: 1}) {
		t.Error("violations must fail")
	}
	if !reuseGateFails(reuseView{Complete: false, FetchFailures: []fsFetchFailure{{ArticleID: 1}}}) {
		t.Error("fetch failures must fail")
	}
}

// Greptile #2581: file lists page until a short page and never silently truncate.
func TestPageFigshareFiles(t *testing.T) {
	full := make([]fsFile, fsFilePageSize)
	calls := 0
	got, err := pageFigshareFiles(1, func(page, size int) ([]fsFile, error) {
		calls++
		if page <= 60 {
			return full, nil
		}
		return []fsFile{{Name: "last"}}, nil
	})
	if err != nil || len(got) != 60*fsFilePageSize+1 || calls != 61 {
		t.Fatalf("paged %d files in %d calls, err %v; want all 6001 past the old 50-page cap", len(got), calls, err)
	}
	old := fsMaxFilePages
	fsMaxFilePages = 3
	defer func() { fsMaxFilePages = old }()
	if _, err := pageFigshareFiles(1, func(int, int) ([]fsFile, error) { return full, nil }); err == nil {
		t.Error("exceeding the page cap must be an error, not a truncated list")
	}
}

// Greptile #2631: manifest --csv (and --plain) must warn on stderr when
// --max-articles truncates the container inventory, without mixing prose into CSV.
func TestManifestCSVTruncatedWarnsStderr(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/collections/42/articles":
			_, _ = w.Write([]byte(`[
				{"id":101,"title":"Art 1","doi":"10.6084/m9.figshare.101"},
				{"id":102,"title":"Art 2","doi":"10.6084/m9.figshare.102"},
				{"id":103,"title":"Art 3","doi":"10.6084/m9.figshare.103"}
			]`))
		case "/articles/101/files":
			_, _ = w.Write([]byte(`[{"id":1,"name":"a.csv","size":10,"computed_md5":"aaa","mimetype":"text/csv","download_url":"https://example.test/1"}]`))
		case "/articles/102/files":
			_, _ = w.Write([]byte(`[{"id":2,"name":"b.csv","size":20,"computed_md5":"bbb","mimetype":"text/csv","download_url":"https://example.test/2"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("FIGSHARE_BASE_URL", srv.URL)

	for _, flag := range []string{"--csv", "--plain"} {
		t.Run(flag, func(t *testing.T) {
			cmd := RootCmd()
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs([]string{"manifest", "collection", "42", "--max-articles", "2", flag})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("manifest %s failed: %v (stderr=%s)", flag, err, stderr.String())
			}
			if !strings.Contains(stderr.String(), "warning:") || !strings.Contains(stderr.String(), "stopped after 2 articles") {
				t.Errorf("manifest %s missing truncation warning on stderr: %q", flag, stderr.String())
			}
			out := stdout.String()
			if strings.Contains(out, "stopped after 2 articles") {
				t.Errorf("manifest %s leaked warning prose into stdout:\n%s", flag, out)
			}
			if !strings.Contains(out, "a.csv") || !strings.Contains(out, "b.csv") {
				t.Errorf("manifest %s missing expected file rows:\n%s", flag, out)
			}
		})
	}
}

// Greptile #2631: find must use read-only PostQueryWithParams so searches keep
// cached HTTP reads intact and work under PRINTING_PRESS_VERIFY=1 without LIVE_HTTP=1.
func TestFindUsesPostQueryPreservesCacheAndVerifyMode(t *testing.T) {
	testenv.Isolate(t)
	var getCategoriesCount, postCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/categories":
			getCategoriesCount++
			_, _ = w.Write([]byte(`[{"id":1,"title":"Soil sciences","parent_id":0,"path":"/1"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/articles/search":
			postCount++
			_, _ = w.Write([]byte(`[{"id":33458047,"title":"Soil data","doi":"10.6084/m9.figshare.33458047","defined_type_name":"dataset","published_date":"2026-12-05T00:00:00Z","url_public_html":"https://figshare.com/articles/dataset/Soil/33458047"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("FIGSHARE_BASE_URL", srv.URL)

	home := t.TempDir()

	// Seed HTTP cache via a GET request (find --list-categories hits GET /categories).
	cmd1 := RootCmd()
	var out1, err1 bytes.Buffer
	cmd1.SetOut(&out1)
	cmd1.SetErr(&err1)
	cmd1.SetArgs([]string{"--home", home, "find", "--list-categories", "soil", "--json"})
	if err := cmd1.Execute(); err != nil {
		t.Fatalf("find --list-categories seed failed: %v (stderr=%s)", err, err1.String())
	}
	if getCategoriesCount != 1 {
		t.Fatalf("expected 1 GET /categories request, got %d", getCategoriesCount)
	}

	// Run find: must NOT evict the cached GET /categories response.
	cmd2 := RootCmd()
	var out2, err2 bytes.Buffer
	cmd2.SetOut(&out2)
	cmd2.SetErr(&err2)
	cmd2.SetArgs([]string{"--home", home, "find", "soil", "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("find failed: %v (stderr=%s)", err, err2.String())
	}

	// Re-run find --list-categories: must be served from the HTTP cache without
	// another GET /categories request to the server.
	cmd2b := RootCmd()
	var out2b, err2b bytes.Buffer
	cmd2b.SetOut(&out2b)
	cmd2b.SetErr(&err2b)
	cmd2b.SetArgs([]string{"--home", home, "find", "--list-categories", "soil", "--json"})
	if err := cmd2b.Execute(); err != nil {
		t.Fatalf("second find --list-categories failed: %v (stderr=%s)", err, err2b.String())
	}
	if getCategoriesCount != 1 {
		t.Errorf("find evicted cached HTTP reads: GET /categories hit server %d times (want 1)", getCategoriesCount)
	}

	// Run find under PRINTING_PRESS_VERIFY=1 without LIVE_HTTP=1: must hit
	// the real read-only search transport and decode the array cleanly.
	t.Setenv("PRINTING_PRESS_VERIFY", "1")
	t.Setenv("LIVE_HTTP", "")
	postsBefore := postCount
	cmd3 := RootCmd()
	var out3, err3 bytes.Buffer
	cmd3.SetOut(&out3)
	cmd3.SetErr(&err3)
	cmd3.SetArgs([]string{"--home", home, "find", "soil", "--json"})
	if err := cmd3.Execute(); err != nil {
		t.Fatalf("find under PRINTING_PRESS_VERIFY=1 failed: %v (stderr=%s)", err, err3.String())
	}
	if postCount <= postsBefore {
		t.Fatalf("expected find under PRINTING_PRESS_VERIFY=1 to hit /articles/search via PostQueryWithParams")
	}
	if !strings.Contains(out3.String(), "33458047") {
		t.Errorf("expected decoded article in find output, got:\n%s", out3.String())
	}

	// Invalid --order and calendar --since must fail before hitting the server.
	postsBefore = postCount
	for _, badArgs := range [][]string{
		{"--home", home, "find", "soil", "--order", "bogus"},
		{"--home", home, "find", "soil", "--since", "2025-02-30"},
	} {
		c := RootCmd()
		var o, e bytes.Buffer
		c.SetOut(&o)
		c.SetErr(&e)
		c.SetArgs(badArgs)
		if err := c.Execute(); err == nil {
			t.Errorf("find %v expected validation error", badArgs)
		}
	}
	if postCount != postsBefore {
		t.Errorf("invalid find flags should fail before sending search requests")
	}
}

// Greptile #2631: cite must decode and prefer Figshare's first_name and
// last_name fields over splitting full_name on the last space.
func TestFormatCitationUsesFirstAndLastName(t *testing.T) {
	a := fsArticle{
		ID: 123, Version: 1, Title: "Symphony Dataset", DOI: "10.6084/m9.figshare.123.v1",
		DefinedTypeName: "dataset", PublishedDate: "2026-12-05T00:00:00Z",
		Authors: []fsAuthor{
			{FirstName: "Ludwig", LastName: "van Beethoven", FullName: "Ludwig van Beethoven"},
			{FullName: "Jane Q Smith"}, // fallback when structured fields absent
			{LastName: "CERN Collaboration", FullName: "CERN Collaboration"},
		},
	}

	bib, err := formatCitation(a, "bibtex")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bib, "author = {van Beethoven, Ludwig and Smith, Jane Q and CERN Collaboration}") {
		t.Errorf("bibtex author wrong:\n%s", bib)
	}

	ris, err := formatCitation(a, "ris")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"AU  - van Beethoven, Ludwig\n", "AU  - Smith, Jane Q\n", "AU  - CERN Collaboration\n"} {
		if !strings.Contains(ris, want) {
			t.Errorf("ris missing %q:\n%s", want, ris)
		}
	}

	apa, err := formatCitation(a, "apa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(apa, "van Beethoven, L., Smith, J. Q., & CERN Collaboration (2026).") {
		t.Errorf("apa author wrong: %q", apa)
	}

	csl, err := formatCitation(a, "csl-json")
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Author []struct {
			Family string `json:"family"`
			Given  string `json:"given"`
		} `json:"author"`
	}
	if err := json.Unmarshal([]byte(csl), &parsed); err != nil {
		t.Fatalf("csl-json unmarshal: %v", err)
	}
	if len(parsed.Author) != 3 ||
		parsed.Author[0].Family != "van Beethoven" || parsed.Author[0].Given != "Ludwig" ||
		parsed.Author[1].Family != "Smith" || parsed.Author[1].Given != "Jane Q" ||
		parsed.Author[2].Family != "CERN Collaboration" || parsed.Author[2].Given != "" {
		t.Errorf("csl-json authors wrong: %+v", parsed.Author)
	}

	// End-to-end JSON decode through cite command against a fake server.
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/articles/123" {
			_, _ = w.Write([]byte(`{
				"id": 123, "version": 1, "title": "Symphony Dataset",
				"doi": "10.6084/m9.figshare.123.v1", "defined_type_name": "dataset",
				"published_date": "2026-12-05T00:00:00Z",
				"authors": [{"id": 1, "first_name": "Ludwig", "last_name": "van\nBeethoven", "full_name": "Ludwig van Beethoven"}]
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("FIGSHARE_BASE_URL", srv.URL)

	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"cite", "123", "--format", "bibtex", "--human-friendly"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("cite command failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "author = {van Beethoven, Ludwig}") {
		t.Errorf("cite command did not preserve structured last_name:\n%s", stdout.String())
	}
}

func TestNegativeVersionRejected(t *testing.T) {
	testenv.Isolate(t)
	dir := t.TempDir()
	for _, args := range [][]string{
		{"manifest", "article", "123", "--version", "-1"},
		{"verify", "123", "--dir", dir, "--version", "-1"},
	} {
		cmd := RootCmd()
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}
