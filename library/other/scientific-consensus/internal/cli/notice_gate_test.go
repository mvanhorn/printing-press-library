// Hand-authored tests for the notice gate on the live consensus path: notices
// about, and replies to, another paper reach neither the score nor the counts,
// and stay listed with their reason. No network. Not generated.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/scientific-consensus/internal/scengine"
)

const noticeClaim = "vitamin D reduces fractures"

// noticeWorks holds one study, one correction and one reply that would count as
// supporting studies, and one notice the source index also flags as retracted.
func noticeWorks() []retractionFixture {
	return []retractionFixture{
		{title: "Vitamin D did not reduce fractures in a cohort study", citedBy: 10},
		{title: "Correction: Vitamin D reduces the risk of fractures: a meta-analysis", citedBy: 5000},
		{title: "Vitamin D reduces the risk of fractures-Reply.", citedBy: 700},
		{title: "Retraction Note: Vitamin D reduces the risk of fractures", citedBy: 90, isRetracted: true},
	}
}

func checkNoticeResult(t *testing.T, got consensusOutput) {
	t.Helper()
	if got.StudyCount != 1 || got.Supporting != 0 || got.TotalCitations != 10 {
		t.Errorf("study_count=%d supporting=%d total_citations=%d, want 1, 0, 10: a notice was scored",
			got.StudyCount, got.Supporting, got.TotalCitations)
	}
	if got.ApexDesign == scengine.DesignMetaAnalysis {
		t.Errorf("apex_design = %q: a correction set the evidence tier", got.ApexDesign)
	}
	if got.NoticesExcluded != 2 || got.RetractedExcluded != 1 {
		t.Errorf("notices_excluded=%d retracted_excluded=%d, want 2 and 1", got.NoticesExcluded, got.RetractedExcluded)
	}
	if len(got.AllStudies) != 4 {
		t.Fatalf("all_studies has %d entries, want 4: excluded works must stay listed", len(got.AllStudies))
	}
	want := []scengine.Notice{scengine.NotNotice, scengine.NotNotice, scengine.NoticeEditorial, scengine.NoticeReply}
	for i, s := range got.AllStudies {
		if s.Notice != want[i] {
			t.Errorf("all_studies[%d] (%q) notice = %q, want %q", i, s.Title, s.Notice, want[i])
		}
		if s.NoticeNote != want[i].Label() {
			t.Errorf("all_studies[%d] notice_note = %q, want %q", i, s.NoticeNote, want[i].Label())
		}
		if s.Notice != scengine.NotNotice && s.Stance != "" {
			t.Errorf("all_studies[%d] stance = %q for an unscored work, want empty", i, s.Stance)
		}
	}
	if got.AllStudies[1].Retraction != scengine.RetractionFlagged {
		t.Errorf("a notice flagged as retracted lost that reason: %q", got.AllStudies[1].Retraction)
	}
}

func TestComputeConsensusExcludesNotices(t *testing.T) {
	c := &fakeRetractionClient{works: noticeWorks()}
	got, err := computeConsensus(context.Background(), c, noticeClaim, 10, 0, false)
	if err != nil {
		t.Fatalf("computeConsensus error: %v", err)
	}
	checkNoticeResult(t, got)
}

// TestConsensusCommandExcludesNotices drives the real command, which has its own
// copy of the gate sequence.
func TestConsensusCommandExcludesNotices(t *testing.T) {
	fake := &fakeRetractionClient{works: noticeWorks()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := fake.Get(r.Context(), r.URL.Path, map[string]string{})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("SCIENTIFIC_CONSENSUS_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("SCIENTIFIC_CONSENSUS_BASE_URL", srv.URL)
	for _, k := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "DEEPSEEK_API_KEY", "GEMINI_API_KEY", "GROQ_API_KEY", "MISTRAL_API_KEY"} {
		t.Setenv(k, "")
	}

	var flags rootFlags
	root := newRootCmd(&flags)
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"consensus", noticeClaim, "--json", "--no-cache", "--enrich=false"})
	if err := root.Execute(); err != nil {
		t.Fatalf("consensus command error: %v", err)
	}
	var got consensusOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("decoding command output: %v\n%s", err, stdout.String())
	}
	checkNoticeResult(t, got)
	if want := "2 notice(s) or replies excluded from the score"; !strings.Contains(got.Note, want) {
		t.Errorf("note = %q, want it to contain %q", got.Note, want)
	}
}

func TestFilterNoticesDoesNotMutateInput(t *testing.T) {
	in := []scWork{{Title: "Correction: Vitamin D reduces fractures"}, {Title: "Vitamin D reduces fractures"}}
	kept, excluded := filterNotices(in)
	if len(kept) != 1 || len(excluded) != 1 {
		t.Fatalf("kept %d, excluded %d, want 1 and 1", len(kept), len(excluded))
	}
	if in[0].Notice != scengine.NotNotice {
		t.Errorf("input mutated: %q", in[0].Notice)
	}
}

// A notice stays citable: the study list keeps its bibliographic fields.
func TestNoticeBriefsKeepCitationDetails(t *testing.T) {
	_, excluded := filterNotices([]scWork{{
		Title: "Correction: Vitamin D reduces fractures", Authors: []string{"A. One", "B. Two"},
		Venue: "Bone", Year: 2021, DOI: "10.1000/x", CitedBy: 7, Abstract: "Table 2 was wrong.",
	}})
	got := noticeBriefs(excluded)
	if len(got) != 1 {
		t.Fatalf("got %d briefs, want 1", len(got))
	}
	b := got[0]
	if strings.Join(b.Authors, "|") != "A. One|B. Two" || b.Journal != "Bone" {
		t.Errorf("authors = %q, journal = %q: citation details were dropped", b.Authors, b.Journal)
	}
	if b.Year != 2021 || b.DOI != "10.1000/x" || b.CitedBy != 7 || b.Abstract != "Table 2 was wrong." {
		t.Errorf("year, doi, citations or abstract were dropped: %+v", b)
	}
}

func TestConsensusNoteNotices(t *testing.T) {
	cases := []struct {
		studyCount, retracted, notices, dropped int
		want                                    string
	}{
		{0, 0, 2, 0, "no scorable works remained; 2 relevant work(s) were excluded as notices or replies"},
		{0, 1, 2, 3, "no scorable works remained; 1 relevant work(s) were excluded as retracted, 2 relevant work(s) were excluded as notices or replies, 3 off-topic work(s) were excluded by the relevance gate"},
		{5, 1, 2, 0, "1 retracted work(s) excluded from the score; 2 notice(s) or replies excluded from the score"},
	}
	for _, c := range cases {
		if got := consensusNote(c.studyCount, c.retracted, c.notices, c.dropped, scengine.VerdictSupports); got != c.want {
			t.Errorf("consensusNote(%d, %d, %d, %d) =\n  %q\nwant\n  %q", c.studyCount, c.retracted, c.notices, c.dropped, got, c.want)
		}
	}
}

func TestCompareNoteNotices(t *testing.T) {
	scored := consensusOutput{StudyCount: 5}
	missing := consensusOutput{}
	notices := consensusOutput{NoticesExcluded: 1, AllStudies: []workBrief{{Title: "Correction: x"}}}
	retracted := consensusOutput{RetractedExcluded: 1, AllStudies: []workBrief{{Title: "RETRACTED: x"}}}
	cases := []struct {
		name string
		a, b consensusOutput
		want string
	}{
		{"notices only", scored, notices, "one or both claims had all fetched work(s) excluded as notices or replies; comparison may be unreliable"},
		{"notices first", notices, scored, "one or both claims had all fetched work(s) excluded as notices or replies; comparison may be unreliable"},
		{"notices and missing", notices, missing, "one claim returned no works and the other had all fetched work(s) excluded as notices or replies; comparison may be unreliable"},
		{"retracted and notices", retracted, notices, "one or both claims had all fetched work(s) excluded as retracted, notices or replies; comparison may be unreliable"},
	}
	for _, c := range cases {
		if got := compareNote(c.a, c.b); got != c.want {
			t.Errorf("%s: compareNote() =\n  %q\nwant\n  %q", c.name, got, c.want)
		}
	}
}

func TestRenderConsensusShowsNotices(t *testing.T) {
	var with, without bytes.Buffer
	renderConsensus(&with, consensusOutput{NoticesExcluded: 3})
	renderConsensus(&without, consensusOutput{})
	if want := "Notices/replies:   3 excluded from the score"; !strings.Contains(with.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, with.String())
	}
	if strings.Contains(without.String(), "Notices/replies") {
		t.Errorf("zero notices must not be printed:\n%s", without.String())
	}
}
