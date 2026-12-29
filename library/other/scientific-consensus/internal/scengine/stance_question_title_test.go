package scengine

import "testing"

// TestQuestionTitleIsNotAFinding: a title that asks a question names the
// outcome under study. When nothing else gives the work a direction, the work
// is inconclusive; a finding in the abstract or a title that states or answers
// something keeps its label.
func TestQuestionTitleIsNotAFinding(t *testing.T) {
	const claim = "vitamin D reduces fractures"
	cases := []struct {
		name, title, abstract string
		want                  Stance
	}{
		{"no abstract", "Does vitamin D reduce the risk of fracture?", "", StanceInconclusive},
		{"abstract without a finding", "Could screening reduce the risk of falls?", "Volume 30 - Issue 1 - p 2", StanceInconclusive},
		{"translated title in brackets", "[Is calcium effective for bone loss?].", "", StanceInconclusive},
		{"masked e-mail address", "Does vitamin D reduce the risk of fracture?", "Corresponding author: [email protected].", StanceInconclusive},
		{"masked e-mail, no-break space", "Does vitamin D reduce the risk of fracture?", "Corresponding author: [email\u00a0protected].", StanceInconclusive},
		{"abstract supports", "Does vitamin D reduce the risk of fracture?", "Supplements were beneficial.", StanceSupporting},
		{"abstract refutes", "Does vitamin D work?", "It does not reduce the risk of fracture.", StanceRefuting},
		{"abstract with a direction keeps the old reading", "Does vitamin D reduce the risk of fracture?", "It does not reduce the risk of fracture.", StanceMixed},
		{"statement", "Vitamin D reduces the risk of fracture", "", StanceSupporting},
		{"answered question", "Can screening improve outcomes? Yes.", "", StanceSupporting},
		{"why takes the effect for granted", "Why does vitamin D reduce the risk of fracture?", "", StanceSupporting},
		{"how does takes the effect for granted", "How does vitamin D reduce the risk of fracture?", "", StanceSupporting},
		{"why after a yes/no question", "Does vitamin D reduce the risk of fracture, and if so, why?", "", StanceInconclusive},
		{"how does after a heading and a yes/no question", "Vitamin D: does it reduce the risk of fracture, and how does it work?", "", StanceInconclusive},
		{"why after a statement", "Vitamin D reduces the risk of fracture, but why?", "", StanceSupporting},
		{"why after a statement with is", "Vitamin D is effective for fractures, but why?", "", StanceSupporting},
		{"answered question, then why", "Does vitamin D reduce the risk of fracture? Yes, but why?", "", StanceSupporting},
		{"yes/no question after why", "Why does vitamin D reduce the risk of fracture: is it the calcium?", "", StanceSupporting},
		{"trailing newline", "Does vitamin D reduce the risk of fracture?\n", "", StanceInconclusive},
		{"trailing tab and no-break space", "Does vitamin D reduce the risk of fracture?\t\u00a0", "", StanceInconclusive},
		{"line break inside how does", "How\n  does vitamin D reduce the risk of fracture?", "", StanceSupporting},
		{"how effective is open", "How effective is vitamin D for fractures?", "", StanceInconclusive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := ClassifyStance(c.title, c.abstract, claim); got != c.want {
				t.Errorf("ClassifyStance(%q, %q) = %s, want %s", c.title, c.abstract, got, c.want)
			}
		})
	}
}

// TestQuestionTitleKeepsHarmPath: a harm-asserting claim has its own question
// gate and never reaches the baseline rule.
func TestQuestionTitleKeepsHarmPath(t *testing.T) {
	const title, claim = "Is coffee effective for alertness?", "coffee causes heart disease"
	want, _ := classifyAgainstHarmClaim("is coffee effective for alertness?. ", claim)
	if got, _ := ClassifyStance(title, "", claim); got != want {
		t.Errorf("harm claim: got %s, want %s", got, want)
	}
}
