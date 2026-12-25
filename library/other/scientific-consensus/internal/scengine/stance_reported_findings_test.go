package scengine

// Guards which part of a structured abstract decides the baseline stance. All
// texts are hand-written.

import (
	"strings"
	"testing"
)

func TestStanceReadsReportedFindings(t *testing.T) {
	const (
		claim = "Drug X reduces the risk of falls."
		title = "Drug X to prevent falls: improving outcomes"
		aim   = "OBJECTIVE: To determine whether drug X would improve adherence and reduce the risk of falls. "
	)
	tests := []struct {
		name, title, abstract string
		want                  Stance
	}{
		{"harm in the conclusion beats the aim", title,
			aim + "RESULTS: Falls occurred in 171 vs 135 women. CONCLUSION: Drug X resulted in an increased risk of falls.", StanceRefuting},
		{"null conclusion beats the aim", title,
			aim + "RESULTS: Falls: RR 1.01. CONCLUSIONS: Drug X did not reduce falls.", StanceRefuting},
		{"conclusion beats an adverse event in the results", title,
			aim + "RESULTS: One adverse event and one adverse effect occurred. CONCLUSION: Drug X was effective.", StanceSupporting},
		{"results decide when the conclusion has no direction", title,
			aim + "RESULTS: Drug X did not reduce falls. CONCLUSION: Larger trials are needed.", StanceRefuting},
		{"results decide without a conclusion heading", title,
			aim + "FINDINGS: Drug X did not reduce falls.", StanceRefuting},
		{"conclusion alone decides without a results heading", title,
			aim + "INTERPRETATION: Drug X did not reduce falls.", StanceRefuting},
		{"the last conclusion heading counts", title,
			"BACKGROUND: Earlier conclusions: drug X was effective and beneficial. RESULTS: RR 1.01. CONCLUSIONS AND RELEVANCE: Drug X did not reduce falls.", StanceRefuting},
		{"title and abstract decide when no part has a direction", "Drug X is effective",
			"RESULTS: 20 women took part. CONCLUSION: Larger trials are needed.", StanceSupporting},
		{"the words without a colon are not headings", "Drug X and falls",
			"Drug X was effective and beneficial. The results and conclusions did not reduce the debate.", StanceSupporting},
		{"part of another word is not a heading", "Drug X and falls",
			"Drug X was effective and beneficial. Misinterpretation: no effect.", StanceSupporting},
	}
	for _, tc := range tests {
		if got, conf := ClassifyStance(tc.title, tc.abstract, claim); got != tc.want {
			t.Errorf("%s: %s (%.2f), want %s", tc.name, got, conf, tc.want)
		}
	}
}

// asWithoutHeadings is the stance the baseline reads from title and whole
// abstract, the behaviour for abstracts without section headings.
func asWithoutHeadings(title, abstract string) Stance {
	stance, _ := baselineStance(strings.ToLower(normalizeText(title + ". " + abstract)))
	return stance
}

// An open question names outcomes without a finding, so a part that has one
// decides only when its direction does not depend on that sentence.
func TestStanceWithOpenQuestions(t *testing.T) {
	const (
		title = "Drug X and falls"
		claim = "Drug X reduces the risk of falls"
		null  = "RESULTS: Drug X did not improve balance. There was no benefit. CONCLUSION: "
		harm  = "RESULTS: One adverse event occurred. CONCLUSION: "
	)
	for _, tc := range []struct {
		abstract string
		want     Stance
	}{
		// The direction is the same with and without the open question.
		{harm + "Drug X was effective. Its best dose is unknown.", StanceSupporting},
		{harm + "Drug X was effective. Further trials should assess its benefits.", StanceSupporting},
		{"RESULTS: Drug X was beneficial. CONCLUSION: Drug X did not reduce falls. Larger trials are needed.", StanceRefuting},
		// "how" in a finding leaves nothing open.
		{harm + "These results establish how drug X improves balance.", StanceSupporting},
		// Dropping a sentence does not join its neighbours.
		{"CONCLUSION: Drug X did not improve. Its dose is unknown. Drug X was effective.", StanceMixed},
	} {
		if got, conf := ClassifyStance(title, tc.abstract, claim); got != tc.want {
			t.Errorf("%q: %s (%.2f), want %s", tc.abstract, got, conf, tc.want)
		}
	}

	// The results decide when only the conclusion depends on it.
	abstract := "OBJECTIVE: To improve balance and prevent falls. " +
		"RESULTS: Drug X did not reduce falls. There was no benefit. There was no effect. " +
		"CONCLUSION: The efficacy of drug X is unclear."
	if got, conf := ClassifyStance("Drug X is effective", abstract, claim); got != StanceRefuting {
		t.Errorf("got %s (%.2f), want refuting from the results", got, conf)
	}

	// When no part decides, the stance is the one read without headings.
	for _, conclusion := range []string{
		"Further trials are needed to determine efficacy.",
		"Trials of its efficacy are needed.",
		"A further trial of its efficacy is under way.",
		"More research on the benefits is warranted.",
		"Studies of its protective effects are required.",
		"The efficacy of drug X is unclear.",
		"The efficacy of drug X is uncertain.",
		"The efficacy of drug X is unknown.",
		"The evidence on its efficacy is inconclusive.",
		"The efficacy of drug X remains debated.",
		"The efficacy of drug X has not been established.",
		"The question is whether drug X is effective.",
		"The benefits should be studied.",
		"There is a need for studies of its efficacy.",
		"We call for studies of its efficacy.",
		"Tell patients if drug X is effective.",
		"A larger trial to confirm its efficacy is under way.",
		"No conclusion is possible, drug X may be effective.",
		"Another trial of its efficacy would be useful.",
		"Studies of its efficacy are necessary.",
		"Trials of its efficacy are justified.",
		"The efficacy of drug X merits study.",
		"Future work will address efficacy.",
		"Drug X was effective but its mechanism remains unclear.",
		"Although further trials are needed, drug X benefited patients.",
		"Further trials are needed to determine whether drug X improves balance while reducing the risk of falls.",
		"Drug X did not reduce falls. Its efficacy and benefits in children are unknown.",
	} {
		for _, results := range []string{null, harm} {
			abstract := results + conclusion
			got, conf := ClassifyStance(title, abstract, claim)
			if want := asWithoutHeadings(title, abstract); got != want {
				t.Errorf("%q: %s (%.2f), want %s as without headings", abstract, got, conf, want)
			}
		}
	}
}

// A harm-asserting claim has its own path with framing and pairing gates; the
// section rule must not reach it.
func TestReportedFindingsLeaveHarmClaimsAlone(t *testing.T) {
	const (
		claim    = "Vaccines cause autism"
		abstract = "BACKGROUND: Vaccines do not cause autism. CONCLUSION: The vaccine schedule was effective."
	)
	if got, _ := ClassifyStance("Vaccines and autism", abstract, claim); got != StanceRefuting {
		t.Errorf("got %s, want refuting", got)
	}
}
