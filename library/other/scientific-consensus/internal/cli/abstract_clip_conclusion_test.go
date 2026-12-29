// Hand-authored tests for the conclusion a clipped abstract must keep. They
// call the production clipAbstract.
package cli

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// structuredAbstract builds an over-cap abstract whose conclusion starts past
// the cap.
func structuredAbstract(heading, conclusion string) string {
	return "OBJECTIVE: To test the claim. " + longWordsAbstract(2000) + heading + " " + conclusion
}

func TestClipAbstractKeepsLateConclusion(t *testing.T) {
	const finding = "The treatment increased the risk of falls. Trial registration: NCT0."
	for _, heading := range []string{
		"CONCLUSION:", "CONCLUSIONS:", "Conclusions:", "Conclusion :",
		"AUTHORS' CONCLUSIONS:", "CONCLUSIONS AND RELEVANCE:", "INTERPRETATION:",
	} {
		in := structuredAbstract(heading, finding)
		got, truncated := clipAbstract(in)
		if !truncated {
			t.Errorf("%s: truncated = false; want true", heading)
		}
		if n := utf8.RuneCountInString(got); n > maxAbstractChars || n < maxAbstractChars-abstractCutWindow {
			t.Errorf("%s: %d runes; want just under the cap of %d", heading, n, maxAbstractChars)
		}
		if !strings.HasPrefix(got, "OBJECTIVE: To test the claim. ") {
			t.Errorf("%s: the opening is missing: %q", heading, got[:40])
		}
		if !strings.HasSuffix(got, finding) {
			t.Errorf("%s: the conclusion is missing: ...%q", heading, tailRunes(got, 60))
		}
		opening, _, found := strings.Cut(got, abstractEllipsis+" ")
		if !found || strings.Count(got, abstractEllipsis) != 1 {
			t.Errorf("%s: want exactly one marker, at the gap", heading)
		}
		if !strings.HasPrefix(in, opening) || in[len(opening)] != ' ' {
			t.Errorf("%s: the opening is not cut at a word boundary: ...%q", heading, tailRunes(opening, 20))
		}
	}
}

func TestClipAbstractLongConclusionIsCappedToo(t *testing.T) {
	in := structuredAbstract("CONCLUSIONS:", "First finding. "+longWordsAbstract(1500))
	got, _ := clipAbstract(in)
	opening, conclusion, _ := strings.Cut(got, abstractEllipsis+" ")
	if n := utf8.RuneCountInString(got); n > maxAbstractChars {
		t.Errorf("%d runes; want <= %d", n, maxAbstractChars)
	}
	if n := utf8.RuneCountInString(conclusion); n > maxConclusionChars {
		t.Errorf("conclusion takes %d runes; want <= %d", n, maxConclusionChars)
	}
	if utf8.RuneCountInString(opening) < maxAbstractChars/2-abstractCutWindow {
		t.Errorf("the opening kept only %d runes", utf8.RuneCountInString(opening))
	}
	if !strings.HasPrefix(conclusion, "CONCLUSIONS: First finding.") || !strings.HasSuffix(conclusion, abstractEllipsis) {
		t.Errorf("conclusion = %q...%q; want its start kept and its cut marked", conclusion[:30], tailRunes(conclusion, 10))
	}
}

func TestClipAbstractDropsMethodsBeforeResults(t *testing.T) {
	const (
		results    = "MAIN RESULTS: Falls: RR 1.15 (95% CI 1.02 to 1.30)."
		conclusion = "AUTHORS' CONCLUSIONS: The treatment increased the risk of falls."
	)
	methods := "METHODS: " + longWordsAbstract(2000)
	short := "BACKGROUND: Falls are common. " + methods + results + " " + conclusion
	got, _ := clipAbstract(short)
	if !strings.HasSuffix(got, abstractEllipsis+" "+results+" "+conclusion) {
		t.Errorf("results and conclusion are not kept whole: ...%q", tailRunes(got, 140))
	}
	if n := utf8.RuneCountInString(got); n > maxAbstractChars || n < maxAbstractChars-abstractCutWindow {
		t.Errorf("%d runes; want the opening to fill what results leave", n)
	}

	// Results longer than the space: they are cut, the opening keeps its
	// minimum, the conclusion is untouched.
	long := "BACKGROUND: Falls are common. " + methods + results + " " + longWordsAbstract(2000) + conclusion
	got, _ = clipAbstract(long)
	parts := strings.Split(got, abstractEllipsis+" ")
	if len(parts) != 3 {
		t.Fatalf("%d parts; want opening, results and conclusion", len(parts))
	}
	if n := utf8.RuneCountInString(parts[0]) + 1; n > minOpeningChars || n < minOpeningChars-abstractCutWindow {
		t.Errorf("opening takes %d runes; want about %d", n, minOpeningChars)
	}
	if !strings.HasPrefix(parts[1], results) || parts[2] != conclusion {
		t.Errorf("results start %q, conclusion %q", parts[1][:40], parts[2])
	}
	if n := utf8.RuneCountInString(got); n > maxAbstractChars {
		t.Errorf("%d runes; want <= %d", n, maxAbstractChars)
	}
}

func TestClipAbstractEarlyResultsLeaveOneCut(t *testing.T) {
	in := "Results: early. " + longWordsAbstract(2000) + "Conclusion: no effect."
	got, _ := clipAbstract(in)
	if strings.Count(got, abstractEllipsis) != 1 || !strings.HasPrefix(got, "Results: early. ") || !strings.HasSuffix(got, "Conclusion: no effect.") {
		t.Errorf("got %q ... %q", got[:30], tailRunes(got, 40))
	}
}

func TestClipAbstractUsesTheLastHeading(t *testing.T) {
	in := "Conclusions: of the first trial were disputed. " + structuredAbstract("CONCLUSION:", "No effect was found.")
	if got, _ := clipAbstract(in); !strings.HasSuffix(got, "CONCLUSION: No effect was found.") {
		t.Errorf("ends with %q; want the last conclusion", tailRunes(got, 60))
	}
}

func TestClipAbstractWithoutLateConclusionKeepsTheOpening(t *testing.T) {
	for name, in := range map[string]string{
		"no heading":             longWordsAbstract(2000),
		"word without a colon":   longWordsAbstract(1700) + "The conclusions were disputed by others.",
		"part of another word":   longWordsAbstract(1700) + "misinterpretation: a common error.",
		"heading before the cut": "Conclusion: it works. " + longWordsAbstract(2000),
	} {
		got, truncated := clipAbstract(in)
		if !truncated || !strings.HasSuffix(got, abstractEllipsis) || strings.Count(got, abstractEllipsis) != 1 {
			t.Errorf("%s: want one marker at the end, got ...%q", name, tailRunes(got, 30))
		}
		if !strings.HasPrefix(in, strings.TrimSuffix(got, abstractEllipsis)) {
			t.Errorf("%s: the kept text is not the opening", name)
		}
	}
}

func TestClipAbstractConclusionMultibyte(t *testing.T) {
	in := strings.Repeat("Élettani vizsgálat 研究結果は有意 ", 120) + "CONCLUSION: 有意差なし, a kezelés hatástalan."
	got, _ := clipAbstract(in)
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) > maxAbstractChars {
		t.Errorf("valid=%v runes=%d", utf8.ValidString(got), utf8.RuneCountInString(got))
	}
	if !strings.HasSuffix(got, "CONCLUSION: 有意差なし, a kezelés hatástalan.") {
		t.Errorf("ends with %q", tailRunes(got, 40))
	}
}
