package scengine

// The claim-agnostic baseline of ClassifyStance (benefit-asserting and
// ambiguous claims) must not count a support cue that its own clause negates:
// "vitamin D did not reduce the risk of fractures" is a null finding, not
// support. The controls pin what the gate must leave alone: pseudo-negations
// ("not only", "not inferior"), words that are not triggers ("without", a "no"
// in another clause) and a negation whose scope ends at "but" or a sentence
// break.

import "testing"

const baselineNegationClaim = "Vitamin D supplementation reduces the risk of fractures."

func TestBaselineStanceNegatedSupportCues(t *testing.T) {
	cases := []struct {
		abstract string
		want     Stance
	}{
		// A negated support cue is a null finding.
		{"Vitamin D did not reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D does not reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D doesn't reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D doesn’t reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D didn't lower the risk of fractures.", StanceRefuting},
		{"Vitamin D haven't reduced the risk of fractures.", StanceRefuting},
		{"Vitamin D hasn't reduced the risk of fractures.", StanceRefuting},
		{"Vitamin D has not reduced the risk of fractures.", StanceRefuting},
		{"Vitamin D have not been shown to reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D wasn't associated with a reduced risk of fractures.", StanceRefuting},
		{"Vitamin D isn't effective for fractures.", StanceRefuting},
		{"Vitamin D cannot reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D can't reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D won't reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D couldn't reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D failed to reduce the risk of fractures.", StanceRefuting},
		{"Vitamin D did not prevent fractures.", StanceRefuting},
		{"Vitamin D supplementation was not associated with a reduced risk of fractures.", StanceRefuting},
		{"Vitamin D neither reduced the risk of fractures nor improved bone density.", StanceRefuting},
		{"No significant improvement in bone density was seen with vitamin D.", StanceRefuting},
		// Reached by the word window (baselineBack); the old 25-character
		// look-back missed the "no" and read these as support.
		{"There was no evidence that vitamin D could reduce the risk of fractures.", StanceRefuting},
		{"In no subgroup did vitamin D reduce the risk of fractures.", StanceRefuting},

		// Controls: genuine support, including pseudo-negations, words that are
		// not triggers and a "no" outside the cue's clause.
		{"Vitamin D reduced the risk of fractures.", StanceSupporting},
		{"Vitamin D not only reduced the risk of fractures.", StanceSupporting},
		{"Vitamin D was not inferior and reduced the risk of fractures.", StanceSupporting},
		{"Without delay vitamin D reduced the risk of fractures.", StanceSupporting},
		{"We found no side effects, and vitamin D improved bone density.", StanceSupporting},
		{"Vitamin D significantly improved bone density and reduced the risk of fractures.", StanceSupporting},
		{"Not surprisingly, vitamin D reduced the risk of fractures.", StanceSupporting},
		{"No patient was lost; vitamin D reduced the risk of fractures.", StanceSupporting},

		// A null finding next to a genuine one: the negation's scope ends at the
		// clause boundary, so the later cue still counts.
		{"No effect but vitamin D reduced the risk of fractures.", StanceMixed},
		{"Vitamin D did not reduce falls, and it reduced the risk of fractures.", StanceMixed},
		{"Vitamin D did not reduce falls; it reduced the risk of fractures.", StanceMixed},
		{"Vitamin D did not affect falls, although it reduced the risk of fractures.", StanceMixed},
		// One negated cue is one null finding: counted twice, it would outvote
		// the genuine finding and read as refuting.
		{"Vitamin D hasn't lowered the risk of falls, but it reduced the risk of fractures.", StanceMixed},

		// KNOWN LIMIT: a null finding misread as support. In "non-significant
		// reduction" the cue "significant reduc" starts inside the word, so only
		// "non-" is left in front of it, which is no trigger. A fix must move it
		// to the refuting group on purpose.
		{"Vitamin D produced a non-significant reduction in the risk of fractures.", StanceSupporting},
	}
	for _, tc := range cases {
		t.Run(tc.abstract, func(t *testing.T) {
			got, conf := ClassifyStance("", tc.abstract, baselineNegationClaim)
			if got != tc.want {
				t.Errorf("ClassifyStance(%q) = %s (conf %.2f), want %s", tc.abstract, got, conf, tc.want)
			}
		})
	}
}

// The trigger list and the null cues must not over-reach: "failure" is a
// disease noun, not a negation; a negated increase is direction-ambiguous
// ("does not increase LDL" is good news); and "yet" after "not" starts no new
// clause, so "not yet effective" stays negated.
func TestBaselineStanceNegationCueBoundaries(t *testing.T) {
	cases := []struct {
		abstract, claim string
		want            Stance
	}{
		{"Patients with heart failure improved.", "Therapy improves heart function", StanceSupporting},
		{"Renal failure patients improved after therapy.", "Therapy improves kidney function", StanceSupporting},
		{"Therapy improved outcomes but does not increase LDL.", "Therapy improves outcomes", StanceSupporting},
		{"The treatment is not yet effective.", "The treatment is effective", StanceRefuting},
	}
	for _, tc := range cases {
		t.Run(tc.abstract, func(t *testing.T) {
			got, conf := ClassifyStance("", tc.abstract, tc.claim)
			if got != tc.want {
				t.Errorf("ClassifyStance(%q, claim %q) = %s (conf %.2f), want %s", tc.abstract, tc.claim, got, conf, tc.want)
			}
		})
	}
}
