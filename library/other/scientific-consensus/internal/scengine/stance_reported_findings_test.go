package scengine

// Guards which part of a structured abstract decides the baseline stance. All
// texts are hand-written.

import "testing"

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

// A conclusion that only asks for research names the outcome without a finding;
// the results must decide then.
func TestStanceSkipsOpenQuestions(t *testing.T) {
	const (
		claim = "Drug X reduces the risk of falls"
		null  = "RESULTS: Drug X did not improve balance. There was no benefit. CONCLUSION: "
		harms = "RESULTS: Two adverse events and one adverse effect occurred. CONCLUSION: "
		good  = "RESULTS: Drug X was effective and alleviated symptoms. CONCLUSION: "
	)
	tests := []struct {
		name, abstract string
		want           Stance
	}{
		{"trials needed", null + "Further trials are needed to determine efficacy.", StanceRefuting},
		{"research warranted", null + "More research on the benefits and the efficacy of drug X is warranted.", StanceRefuting},
		{"future studies should", null + "Future studies should examine protective effects.", StanceRefuting},
		{"need for studies", null + "There is a need for larger studies of its efficacy.", StanceRefuting},
		{"whether", null + "The question is whether drug X is effective.", StanceRefuting},
		{"unclear", null + "The efficacy of drug X is unclear.", StanceRefuting},
		{"remains to be proved", null + "The efficacy of drug X remains to be proved.", StanceRefuting},
		{"open question about harm", good + "Studies of adverse effects and toxicity are required.", StanceSupporting},
		{"finding before the request", null + "Drug X did not reduce falls. Trials of its efficacy and benefits are needed.", StanceRefuting},
		{"finding and request in one sentence", "RESULTS: RR 0.70. CONCLUSION: Drug X was effective, but studies of adverse effects are needed.", StanceSupporting},
		{"finding after the request", "RESULTS: RR 0.70. CONCLUSION: Larger trials are needed, although drug X was effective.", StanceSupporting},
		{"the word study in a finding", "RESULTS: RR 1.01. CONCLUSION: In this study drug X did not reduce falls.", StanceRefuting},
		{"recommendation to use", harms + "The evidence shows that drug X is effective and should be offered.", StanceSupporting},
		{"a need that is not research", harms + "Drug X is effective and a daily dose is needed.", StanceSupporting},
		{"evidence in a finding", "RESULTS: RR 0.70. CONCLUSION: The evidence shows that drug X is effective.", StanceSupporting},
	}
	for _, tc := range tests {
		if got, conf := ClassifyStance("Drug X and falls", tc.abstract, claim); got != tc.want {
			t.Errorf("%s: %s (%.2f), want %s", tc.name, got, conf, tc.want)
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
