// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const nightWatchFixture = `{
 "id": "https://id.rijksmuseum.nl/200107928", "type": "HumanMadeObject",
 "identified_by": [
  {"type": "Identifier", "classified_as": [{"id": "http://vocab.getty.edu/aat/300312355"}], "content": "SK-C-5"},
  {"type": "Name", "content": "De Nachtwacht", "language": [{"id": "http://vocab.getty.edu/aat/300388256"}]},
  {"type": "Name", "content": "The Night Watch", "language": [{"id": "http://vocab.getty.edu/aat/300388277"}]}
 ],
 "produced_by": {"type": "Production",
  "timespan": {"begin_of_the_begin": "1642-01-01T00:00:00Z", "end_of_the_end": "1642-12-31T23:59:59Z",
   "identified_by": [{"type": "Name", "content": "1642", "language": [{"id": "http://vocab.getty.edu/aat/300388277"}]}]},
  "part": [{"type": "Production",
   "carried_out_by": [{"id": "https://id.rijksmuseum.nl/2103429", "type": "Person", "notation": [{"@language": "en", "@value": "Rembrandt van Rijn"}]}],
   "referred_to_by": [{"content": "painter: Rembrandt van Rijn, Amsterdam", "language": [{"id": "http://vocab.getty.edu/aat/300388277"}]}]}]},
 "classified_as": [{"id": "https://id.rijksmuseum.nl/2208", "notation": [{"@language": "en", "@value": "painting"}, {"@language": "nl", "@value": "schilderij"}]}],
 "made_of": [{"notation": [{"@language": "en", "@value": "canvas"}]}],
 "dimension": [{"classified_as": [{"notation": [{"@language": "en", "@value": "height"}]}], "value": "379.5", "unit": {"id": "http://vocab.getty.edu/aat/300379098"}}],
 "member_of": [{"id": "https://id.rijksmuseum.nl/260212", "type": "Set"}],
 "subject_of": [
  {"digitally_carried_by": [{"access_point": [{"id": "https://iiif.micr.io/PJEZO/full/max/0/default.jpg"}],
    "referred_to_by": [{"content": "https://creativecommons.org/publicdomain/mark/1.0/"}]}]},
  {"digitally_carried_by": [{"access_point": [{"id": "https://www.rijksmuseum.nl/nl/collectie/object/SK-C-5"}]}]},
  {"language": [{"id": "http://vocab.getty.edu/aat/300388277"}], "part": [{"classified_as": [{"id": "http://vocab.getty.edu/aat/300048722"}], "content": "Rembrandt's largest canvas."}]}
 ]
}`

func TestFlattenObject(t *testing.T) {
	s, err := flattenObject([]byte(nightWatchFixture))
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][2]string{
		"id":            {s.ID, "200107928"},
		"object_number": {s.ObjectNumber, "SK-C-5"},
		"title":         {s.Title, "The Night Watch"},
		"title_nl":      {s.TitleNL, "De Nachtwacht"},
		"maker":         {s.Maker, "Rembrandt van Rijn"},
		"role":          {s.Makers[0].Role, "painter"},
		"maker_id":      {s.Makers[0].ID, "2103429"},
		"date":          {s.Date, "1642"},
		"type":          {strings.Join(s.Types, ","), "painting"},
		"material":      {strings.Join(s.Materials, ","), "canvas"},
		"dimension":     {strings.Join(s.Dimensions, ","), "height 379.5 cm"},
		"image":         {s.ImageURL, "https://iiif.micr.io/PJEZO/full/max/0/default.jpg"},
		"web":           {s.WebURL, "https://www.rijksmuseum.nl/nl/collectie/object/SK-C-5"},
		"description":   {s.Description, "Rembrandt's largest canvas."},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if s.YearStart != 1642 || !isPublicDomain(s.Rights) || len(s.Sets) != 1 {
		t.Errorf("year/rights/sets wrong: %d %q %v", s.YearStart, s.Rights, s.Sets)
	}
}

func TestFlattenObjectEmptyRecord(t *testing.T) {
	s, err := flattenObject([]byte(`{"id":"https://id.rijksmuseum.nl/1","type":"HumanMadeObject"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Maker != "" || s.ImageURL != "" || s.Makers == nil || s.Types == nil {
		t.Errorf("empty record should yield empty non-nil fields: %+v", s)
	}
}

func TestPIDNumber(t *testing.T) {
	for in, want := range map[string]string{
		"https://id.rijksmuseum.nl/200107928":     "200107928",
		"https://data.rijksmuseum.nl/2103429?x=1": "2103429",
		"200107928": "200107928",
		"SK-C-5":    "SK-C-5",
	} {
		if got := pidNumber(in); got != want {
			t.Errorf("pidNumber(%q) = %q, want %q", in, got, want)
		}
	}
	if isNumericID("SK-C-5") || !isNumericID("https://id.rijksmuseum.nl/5") {
		t.Error("isNumericID misclassified")
	}
}

func TestHistogramBuckets(t *testing.T) {
	b, err := histogramBuckets("decade", 1625, 1650, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 4 || b[0][2] != "162?" || b[3][2] != "165?" {
		t.Errorf("decade buckets = %v", b)
	}
	b, _ = histogramBuckets("century", 1600, 1799, nil)
	if len(b) != 2 || b[1][2] != "17??" {
		t.Errorf("century buckets = %v", b)
	}
	if _, err := histogramBuckets("type", 0, 0, nil); err == nil {
		t.Error("type without values should fail")
	}
	if _, err := histogramBuckets("bogus", 0, 0, nil); err == nil {
		t.Error("unknown --by should fail")
	}
}

func TestIIIFSized(t *testing.T) {
	u := "https://iiif.micr.io/PJEZO/full/max/0/default.jpg"
	if got := iiifSized(u, 800); got != "https://iiif.micr.io/PJEZO/full/800,/0/default.jpg" {
		t.Errorf("iiifSized = %q", got)
	}
	if got := iiifSized("https://example.com/x.jpg", 800); got != "https://example.com/x.jpg" {
		t.Errorf("non-IIIF URL should pass through, got %q", got)
	}
	if orientationOf(10, 5) != "landscape" || orientationOf(5, 10) != "portrait" || orientationOf(5, 5) != "square" {
		t.Error("orientationOf wrong")
	}
}

func TestFormatCitation(t *testing.T) {
	s, _ := flattenObject([]byte(nightWatchFixture))
	ch := formatCitation(s, "chicago")
	for _, want := range []string{"Rembrandt van Rijn,", "The Night Watch,", "1642,", "Rijksmuseum, Amsterdam, SK-C-5,", "https://id.rijksmuseum.nl/200107928."} {
		if !strings.Contains(ch, want) {
			t.Errorf("chicago citation %q missing %q", ch, want)
		}
	}
	bib := formatCitation(s, "bibtex")
	if !strings.HasPrefix(bib, "@misc{rijksmuseum_sk-c-5,") || !strings.Contains(bib, "year = {1642}") {
		t.Errorf("bibtex citation wrong: %s", bib)
	}
	if mla := formatCitation(s, "mla"); !strings.HasPrefix(mla, "Rembrandt van Rijn. The Night Watch. 1642.") {
		t.Errorf("mla citation wrong: %s", mla)
	}
}

func TestFlattenObjectAssignedMaker(t *testing.T) {
	raw := []byte(`{"id":"https://id.rijksmuseum.nl/1","type":"HumanMadeObject",
	"produced_by":{"type":"Production","part":[{"type":"Production",
	 "assigned_by":[{"type":"AttributeAssignment","assigned_property":"carried_out_by","assigned":[{"id":"https://id.rijksmuseum.nl/2106183","type":"Person"}]}],
	 "referred_to_by":[
	  {"type":"LinguisticObject","classified_as":[{"id":"http://vocab.getty.edu/aat/300435416"}],"content":"painter: Jacob Isaacksz van Ruisdael (mentioned on object)","language":[{"id":"http://vocab.getty.edu/aat/300388277"}]},
	  {"type":"LinguisticObject","classified_as":[{"id":"http://vocab.getty.edu/aat/300435417"}],"content":"Jacob Isaacksz van Ruisdael (mentioned on object)","language":[{"id":"http://vocab.getty.edu/aat/300388277"}]}]}]}}`)
	s, err := flattenObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Makers) != 1 || s.Makers[0].ID != "2106183" || s.Makers[0].Name != "Jacob Isaacksz van Ruisdael" || s.Makers[0].Role != "painter" {
		t.Fatalf("makers = %+v", s.Makers)
	}
	if s.Maker != "Jacob Isaacksz van Ruisdael" {
		t.Fatalf("maker = %q", s.Maker)
	}
}

func TestCitationMedium(t *testing.T) {
	cases := map[string][]string{
		"oil on canvas":       {"canvas", "oil paint (paint)"},
		"paper, ink":          {"paper", "ink"},
		"oil on panel":        {"oil paint", "panel"},
		"":                    nil,
		"oil, tempera, panel": {"oil paint", "tempera paint", "panel"},
	}
	for want, in := range cases {
		if want == "oil, tempera, panel" {
			want = "oil paint, tempera paint, panel"
		}
		if got := citationMedium(in); got != want {
			t.Errorf("citationMedium(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckImageURL(t *testing.T) {
	if err := checkImageURL("https://iiif.micr.io/abc/full/max/0/default.jpg"); err != nil {
		t.Fatalf("valid IIIF URL refused: %v", err)
	}
	for _, bad := range []string{"file:///tmp/x.app?iiif.", "http://iiif.micr.io/a", "https://evil.example/iiif.micr.io/a", "https://iiif.micr.io.evil.example/a"} {
		if checkImageURL(bad) == nil {
			t.Errorf("checkImageURL(%q) accepted", bad)
		}
	}
}

func TestBibtexEscape(t *testing.T) {
	s := ObjectSummary{ObjectNumber: "RP-P_1#2", Title: "Prints & Drawings 50% _draft_ #1 {x}", Makers: []MakerRef{{Name: "A & B"}}, Maker: "A & B", Materials: []string{"ink"}, PID: "https://id.rijksmuseum.nl/1", YearStart: 1650}
	got := formatCitation(s, "bibtex")
	for _, want := range []string{`title = {Prints \& Drawings 50\% \_draft\_ \#1 \{x\}}`, `RP-P\_1\#2`, `\url{https://id.rijksmuseum.nl/1}`} {
		if !strings.Contains(got, want) {
			t.Errorf("bibtex output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "note = {. ") {
		t.Errorf("empty medium produced a leading period: %s", got)
	}
}

// fakePages serves fixed pages of IDs and records how many were requested.
type fakePages struct {
	pages  [][]string
	served int
}

func (f *fakePages) next(context.Context) ([]string, bool, error) {
	if f.served >= len(f.pages) {
		return nil, true, nil
	}
	p := f.pages[f.served]
	f.served++
	return p, f.served == len(f.pages), nil
}

func hydrateRights(pd map[string]bool, resolved *int) func([]string) ([]ObjectSummary, []FetchFailure) {
	return func(ids []string) ([]ObjectSummary, []FetchFailure) {
		out := make([]ObjectSummary, 0, len(ids))
		for _, id := range ids {
			*resolved++
			r := ObjectSummary{ID: id, Rights: "https://rijksmuseum.nl/copyright"}
			if pd[id] {
				r.Rights = "https://creativecommons.org/publicdomain/zero/1.0/"
			}
			out = append(out, r)
		}
		return out, nil
	}
}

func idsRange(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

func TestScanForPublicDomainStopsEarly(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 100), idsRange("b", 100), idsRange("c", 100)}}
	resolved := 0
	res, err := scanForPublicDomain(context.Background(), pages.next, hydrateRights(map[string]bool{"a0": true}, &resolved), 1, 500, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || pages.served != 1 || resolved != 2 || res.Capped {
		t.Fatalf("rows=%d pagesServed=%d resolved=%d capped=%v; want 1,1,2,false", len(res.Rows), pages.served, resolved, res.Capped)
	}
}

func TestScanForPublicDomainFindsLaterPages(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 100), idsRange("b", 100)}}
	resolved := 0
	res, err := scanForPublicDomain(context.Background(), pages.next, hydrateRights(map[string]bool{"b50": true}, &resolved), 1, 500, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || res.Rows[0].ID != "b50" || res.Capped {
		t.Fatalf("got %+v", res)
	}
}

func TestScanForPublicDomainHonorsExplicitMaxScan(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 100)}}
	resolved := 0
	// --limit 5 with --max-scan 3: the cap must not be raised to the limit.
	res, err := scanForPublicDomain(context.Background(), pages.next, hydrateRights(map[string]bool{"a50": true}, &resolved), 5, 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != 3 || res.Scanned != 3 || !res.Capped || len(res.Rows) != 0 {
		t.Fatalf("resolved=%d scanned=%d capped=%v rows=%d; want 3,3,true,0", resolved, res.Scanned, res.Capped, len(res.Rows))
	}
}

func TestScanForPublicDomainNotCappedWhenSearchEnds(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 3)}}
	resolved := 0
	res, err := scanForPublicDomain(context.Background(), pages.next, hydrateRights(nil, &resolved), 2, 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Capped || res.Scanned != 3 {
		t.Fatalf("capped=%v scanned=%d; want false,3", res.Capped, res.Scanned)
	}
}

// collection wallpapers with --limit 1 must stop resolving (and stop IIIF
// checks) once one image qualifies instead of resolving all of --max-scan.
func TestScanCandidatesStopsKeepChecksAtLimit(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 100)}}
	resolved, checks := 0, 0
	keep := func(ObjectSummary) bool { checks++; return true }
	res, err := scanCandidates(context.Background(), pages.next, hydrateRights(nil, &resolved), keep, 1, 60, wallpaperBatch(1, 6))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || checks != 1 || resolved != 6 || res.Scanned != 6 || res.Capped {
		t.Fatalf("rows=%d checks=%d resolved=%d scanned=%d capped=%v; want 1,1,6,6,false", len(res.Rows), checks, resolved, res.Scanned, res.Capped)
	}
}

func TestScanCandidatesCapsAtMaxScan(t *testing.T) {
	pages := &fakePages{pages: [][]string{idsRange("a", 100)}}
	resolved := 0
	res, err := scanCandidates(context.Background(), pages.next, hydrateRights(nil, &resolved), func(ObjectSummary) bool { return false }, 1, 60, wallpaperBatch(1, 6))
	if err != nil {
		t.Fatal(err)
	}
	if resolved != 60 || !res.Capped || len(res.Rows) != 0 {
		t.Fatalf("resolved=%d capped=%v rows=%d; want 60,true,0", resolved, res.Capped, len(res.Rows))
	}
}

func TestWallpaperBatch(t *testing.T) {
	for _, tc := range []struct{ limit, conc, want int }{{1, 6, 6}, {10, 6, 20}, {500, 6, 100}, {1, 0, 2}} {
		if got := wallpaperBatch(tc.limit, tc.conc); got != tc.want {
			t.Errorf("wallpaperBatch(%d,%d) = %d, want %d", tc.limit, tc.conc, got, tc.want)
		}
	}
}
