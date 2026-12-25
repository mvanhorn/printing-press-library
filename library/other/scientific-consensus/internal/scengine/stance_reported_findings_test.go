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
