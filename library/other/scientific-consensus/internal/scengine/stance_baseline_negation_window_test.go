package scengine

// The baseline negation gate looks back a fixed number of words before a
// support cue, not a fixed number of characters, and never across the
// sentence start: "no clear indication that the therapy improved" is negated,
// while a "no" farther back ("no prior history ... and symptoms improved")
// belongs to another phrase. "whether or not" is no negation, and a comma
// ends the negation scope ("no side effects, and X improved").

import "testing"

func TestBaselineNegationWordWindow(t *testing.T) {
	const claim = "Therapy improves outcomes"
	cases := []struct {
		abstract string
		want     Stance
	}{
		// Negation within the word window: a null finding.
		{"We found no evidence that the treatment significantly reduced mortality.", StanceRefuting},
		{"There is no clear indication that the therapy improved survival.", StanceRefuting},
		// "no evidence" is itself a null cue and "reduced fractures" is no
		// support cue, so the comma cut plays no part here.
		{"There was no evidence, in adults, that vitamin D reduced fractures.", StanceRefuting},

		// Controls: genuine support. "whether or not" is a pseudo-negation, and
		// a "no" farther back than the window does not reach the cue.
		{"Whether or not the diet improves glycaemic control remains debated.", StanceSupporting},
		{"Patients with no prior history responded well and symptoms improved.", StanceSupporting},
		// Greptile P1 on #2648: a patient-description "no" is no negation.
		{"Patients with no history of cardiovascular disease improved.", StanceSupporting},
		{"Participants with no prior stroke improved.", StanceSupporting},
		{"Adults with no known allergies improved.", StanceSupporting},
		{"Patients with no previous treatment improved.", StanceSupporting},
		{"Women with no family history of cancer improved.", StanceSupporting},
		// The "with" of a patient description may sit past the word window
		// when the description is long; it must still exempt the "no".
		{"Patients with no history of chronic kidney disease improved.", StanceSupporting},
		{"Patients with no known history of severe allergies improved.", StanceSupporting},
		{"Patients with no history of severe chronic kidney disease improved.", StanceSupporting},
		// A real negation in the same sentence shape stays a null finding.
		{"There was no evidence that the drug significantly reduced mortality.", StanceRefuting},
		{"There was no clear indication that symptoms improved.", StanceRefuting},
		{"The drug did not improve outcomes.", StanceRefuting},
		{"No significant improvement was observed.", StanceRefuting},
		{"No patients dropped out and the intervention significantly reduced pain.", StanceSupporting},
		{"Not only did the drug reduce mortality, it improved quality of life.", StanceSupporting},
		// Greptile P1 round 4 on #2648: a pseudo-negation keeps its word count,
		// so an earlier unrelated "no" stays outside the window.
		{"No patients withdrew and treatment was not only effective but well tolerated.", StanceSupporting},
		{"No patients withdrew and treatment was not just effective but well tolerated.", StanceSupporting},
		{"No patients withdrew and patients with no history of stroke improved.", StanceSupporting},
		{"No patients withdrew and patients with no prior surgery found the therapy effective.", StanceSupporting},
		// The comma ends the scope of the "no" before it.
		{"We found no side effects, and vitamin D improved bone density.", StanceSupporting},

		// KNOWN LIMITS, pinned as they behave today. "reduce mortality" is no
		// support cue, so "In no subgroup did" has nothing to negate and the
		// abstract stays inconclusive. In "do not support the claim that the
		// drug improves" the "not" sits outside the word window, so the cue
		// still reads as support. "did not, however, reduce mortality" is a
		// null finding read as inconclusive: "reduce mortality" is no support
		// cue, and the null cues need "did not" right before the verb. The
		// comma cut gives the same label. A fix must move these on purpose.
		{"In no subgroup did the drug reduce mortality.", StanceInconclusive},
		{"The drug did not, however, reduce mortality.", StanceInconclusive},
		{"Results do not support the claim that the drug improves outcomes.", StanceSupporting},
		// Greptile P1 round 2 on #2648: the patient-description exemption
		// applies only after "with". A bare "no known", "no previous", "no
		// prior" or "no history of" is a real negation.
		{"There is no known effective treatment.", StanceRefuting},
		{"No previous trial showed improved survival.", StanceRefuting},
		{"There was no prior evidence that the drug improved outcomes.", StanceRefuting},
		{"No known intervention improved survival.", StanceRefuting},
		{"No previous study reported that therapy improved outcomes.", StanceRefuting},
		{"There is no history of the drug improving outcomes.", StanceRefuting},
		// "whether or not" is a pseudo-negation, and "was unclear" is no null cue.
		{"Whether or not patients improved was unclear.", StanceSupporting},
	}
	for _, tc := range cases {
		t.Run(tc.abstract, func(t *testing.T) {
			got, conf := ClassifyStance("", tc.abstract, claim)
			if got != tc.want {
				t.Errorf("ClassifyStance(%q) = %s (conf %.2f), want %s", tc.abstract, got, conf, tc.want)
			}
		})
	}
}
