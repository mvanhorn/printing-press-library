// Copyright 2026 laci141 and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/clinical-trials/internal/source"

	"github.com/spf13/cobra"
)

// Hand-authored. These tests call buildDrugProfile, renderCompareHuman and
// renderProfileDetail directly. TestCompareAggregation in compare_test.go
// mirrors buildDrugProfile's counters in its own body, so changing the
// recruiting filter in compare.go left the package green; these do not.

// profileCtgov is a ctgovClient that records every call's params, answers a
// count query with 40 (no status filter) or 10 (RECRUITING), serves a fixed
// study list for the fetch, and can fail on a chosen call.
type profileCtgov struct {
	studies []json.RawMessage
	failOn  int // zero-based call index that returns errCtgovProbe; negative = never
	calls   []map[string]string
}

func (f *profileCtgov) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	cp := map[string]string{}
	for k, v := range params {
		cp[k] = v
	}
	f.calls = append(f.calls, cp)
	if f.failOn == len(f.calls)-1 {
		return nil, errCtgovProbe
	}
	if params["countTotal"] == "true" {
		n := 40
		if params["filter.overallStatus"] == "RECRUITING" {
			n = 10
		}
		return json.Marshal(map[string]any{"totalCount": n})
	}
	return json.Marshal(map[string]any{"studies": f.studies})
}

func newProfileCtgov() *profileCtgov {
	return &profileCtgov{
		failOn: -1,
		studies: []json.RawMessage{
			studyJSON("NCT1", "RECRUITING", "PHASE3", "Merck", "INDUSTRY"),
			studyJSON("NCT2", "COMPLETED", "PHASE2", "Merck", "INDUSTRY"),
			studyJSON("NCT3", "RECRUITING", "PHASE1", "NCI", "NIH"),
		},
	}
}

func fixedNormalizer(d *source.Drug, err error) func(context.Context, string) (*source.Drug, error) {
	return func(context.Context, string) (*source.Drug, error) { return d, err }
}

func TestBuildDrugProfileHappyPath(t *testing.T) {
	fake := newProfileCtgov()
	drug := &source.Drug{Query: "Keytruda", RxCUI: "1547545", Name: "pembrolizumab", Synonyms: []string{"Keytruda", "pembrolizumab"}, Resolved: true}
	p, err := buildDrugProfile(context.Background(), fake, fixedNormalizer(drug, nil), "Keytruda", 50, 1, 5, 8)
	if err != nil {
		t.Fatalf("buildDrugProfile: %v", err)
	}
	if p.TotalTrials != 40 || p.RecruitingTrials != 10 || p.RecruitingPct != 25 {
		t.Errorf("total/recruiting/pct = %d/%d/%d, want 40/10/25", p.TotalTrials, p.RecruitingTrials, p.RecruitingPct)
	}
	if p.SampleSize != 3 {
		t.Errorf("SampleSize = %d, want 3", p.SampleSize)
	}
	if p.Query != "Keytruda" || p.NormalizedName != "pembrolizumab" || p.RxCUI != "1547545" || !p.Resolved {
		t.Errorf("identity fields = %q %q %q %v", p.Query, p.NormalizedName, p.RxCUI, p.Resolved)
	}
	if want := []string{"pembrolizumab", "Keytruda"}; !reflect.DeepEqual(p.SearchTerms, want) {
		t.Errorf("SearchTerms = %v, want %v", p.SearchTerms, want)
	}

	var recruitingCalls, totalCalls int
	for _, c := range fake.calls {
		if got := c["query.intr"]; got != "pembrolizumab OR Keytruda" {
			t.Errorf("query.intr = %q, want %q", got, "pembrolizumab OR Keytruda")
		}
		if c["countTotal"] != "true" {
			continue
		}
		switch st, ok := c["filter.overallStatus"]; {
		case !ok:
			totalCalls++
		case st == "RECRUITING":
			recruitingCalls++
		default:
			t.Errorf("unexpected filter.overallStatus %q", st)
		}
	}
	if recruitingCalls != 1 || totalCalls != 1 {
		t.Errorf("recruiting/total count calls = %d/%d, want 1/1", recruitingCalls, totalCalls)
	}
}

func TestBuildDrugProfileMaxTerms(t *testing.T) {
	drug := &source.Drug{Query: "alpha", Name: "alpha", Synonyms: []string{"beta", "gamma delta", "epsilon"}, Resolved: true}
	cases := []struct {
		maxTerms int
		terms    []string
		intr     string
	}{
		{2, []string{"alpha", "beta"}, "alpha OR beta"},
		{0, []string{"alpha", "beta", "gamma delta", "epsilon"}, `alpha OR beta OR "gamma delta" OR epsilon`},
	}
	for _, tc := range cases {
		fake := newProfileCtgov()
		p, err := buildDrugProfile(context.Background(), fake, fixedNormalizer(drug, nil), "alpha", 50, 1, 5, tc.maxTerms)
		if err != nil {
			t.Fatalf("maxTerms %d: %v", tc.maxTerms, err)
		}
		if !reflect.DeepEqual(p.SearchTerms, tc.terms) {
			t.Errorf("maxTerms %d: SearchTerms = %v, want %v", tc.maxTerms, p.SearchTerms, tc.terms)
		}
		for _, c := range fake.calls {
			if c["query.intr"] != tc.intr {
				t.Errorf("maxTerms %d: query.intr = %q, want %q", tc.maxTerms, c["query.intr"], tc.intr)
			}
		}
	}
}

func TestBuildDrugProfileUnresolvedPassesThrough(t *testing.T) {
	fake := newProfileCtgov()
	drug := &source.Drug{Query: "xyzzy", Resolved: false}
	p, err := buildDrugProfile(context.Background(), fake, fixedNormalizer(drug, nil), "xyzzy", 50, 1, 5, 8)
	if err != nil {
		t.Fatalf("unresolved drug returned error: %v", err)
	}
	if p.Resolved || p.NormalizedName != "" || p.Query != "xyzzy" {
		t.Errorf("profile = %+v", p)
	}
	if !reflect.DeepEqual(p.SearchTerms, []string{"xyzzy"}) || fake.calls[0]["query.intr"] != "xyzzy" {
		t.Errorf("SearchTerms = %v, intr = %q", p.SearchTerms, fake.calls[0]["query.intr"])
	}
}

func TestBuildDrugProfileErrors(t *testing.T) {
	drug := &source.Drug{Query: "a", Name: "a", Resolved: true}

	t.Run("normalize", func(t *testing.T) {
		fake := newProfileCtgov()
		p, err := buildDrugProfile(context.Background(), fake, fixedNormalizer(nil, errCtgovProbe), "a", 50, 1, 5, 8)
		if p != nil || !errors.Is(err, errCtgovProbe) {
			t.Errorf("got %v, %v", p, err)
		}
		if len(fake.calls) != 0 {
			t.Errorf("ctgov called %d times after normalize error", len(fake.calls))
		}
	})
	for i, name := range []string{"total count", "recruiting count", "fetch"} {
		t.Run(name, func(t *testing.T) {
			fake := newProfileCtgov()
			fake.failOn = i
			p, err := buildDrugProfile(context.Background(), fake, fixedNormalizer(drug, nil), "a", 50, 1, 5, 8)
			if p != nil || !errors.Is(err, errCtgovProbe) {
				t.Errorf("got %v, %v; want nil, errCtgovProbe", p, err)
			}
		})
	}
}

func renderCompareToString(v compareView) string {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	_ = renderCompareHuman(cmd, v)
	return buf.String()
}

func TestRenderCompareHuman(t *testing.T) {
	a := &drugProfile{Query: "Keytruda", NormalizedName: "pembrolizumab", TotalTrials: 40, RecruitingTrials: 10, RecruitingPct: 25}
	b := &drugProfile{Query: "Opdivo", NormalizedName: "nivolumab", TotalTrials: 20, RecruitingTrials: 12, RecruitingPct: 60}

	out := renderCompareToString(compareView{DrugA: a, DrugB: b, Note: "check spelling"})
	if !strings.HasPrefix(out, "Head-to-head: pembrolizumab vs nivolumab\n") {
		t.Errorf("header missing:\n%s", out)
	}
	found := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Recruiting share") {
			found = true
			if got := strings.Fields(line); !reflect.DeepEqual(got, []string{"Recruiting", "share", "25%", "60%"}) {
				t.Errorf("recruiting share row = %q", line)
			}
		}
	}
	if !found {
		t.Errorf("no Recruiting share row:\n%s", out)
	}
	if !strings.Contains(out, "note: check spelling\n") {
		t.Errorf("note line missing:\n%s", out)
	}

	if out := renderCompareToString(compareView{DrugA: a, DrugB: b}); strings.Contains(out, "note:") {
		t.Errorf("note line printed with empty Note:\n%s", out)
	}
}

func TestRenderProfileDetail(t *testing.T) {
	var buf bytes.Buffer
	renderProfileDetail(&buf, &drugProfile{NormalizedName: "alpha"})
	out := buf.String()
	if !strings.Contains(out, "  (no sampled trials)\n") {
		t.Errorf("empty phase distribution not reported:\n%s", out)
	}
	if strings.Contains(out, "top sponsors:") {
		t.Errorf("sponsor header printed with no sponsors:\n%s", out)
	}

	buf.Reset()
	renderProfileDetail(&buf, &drugProfile{
		NormalizedName:    "alpha",
		PhaseDistribution: []rankedEntry{{Label: "Phase 3", Count: 2}},
		TopSponsors:       []rankedEntry{{Label: "Merck", Count: 2}, {Label: "NCI", Count: 1}},
	})
	out = buf.String()
	if strings.Contains(out, "(no sampled trials)") {
		t.Errorf("empty marker printed with phases present:\n%s", out)
	}
	if !strings.Contains(out, "alpha — top sponsors:\n") {
		t.Errorf("sponsor header missing:\n%s", out)
	}
	var sponsorLines int
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && (f[0] == "Merck" && f[1] == "2" || f[0] == "NCI" && f[1] == "1") {
			sponsorLines++
		}
	}
	if sponsorLines != 2 {
		t.Errorf("sponsor lines = %d, want 2:\n%s", sponsorLines, out)
	}
}
