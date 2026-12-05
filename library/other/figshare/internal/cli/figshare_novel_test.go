// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored behavior tests for the figshare novel commands.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
