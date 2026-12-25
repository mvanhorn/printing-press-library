package scengine

// Guards which part of a structured abstract decides the baseline stance. All
// texts are hand-written.

import (
	"fmt"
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
		{"two outcomes, one question", null + "The benefits and the efficacy of drug X remain unclear.", StanceRefuting},
		{"a list in one request", null + "Trials of the efficacy, the benefits, and the protective effects are needed.", StanceRefuting},
		{"purpose before the request", null + "To show that drug X is effective, larger trials are needed.", StanceRefuting},
		{"not yet", null + "The efficacy of drug X has not yet been studied and is unknown.", StanceRefuting},
		{"open question about harm", good + "Studies of adverse effects and toxicity are required.", StanceSupporting},
		{"finding before the request", null + "Drug X did not reduce falls. Trials of its efficacy and benefits are needed.", StanceRefuting},
		{"finding and request in one sentence", "RESULTS: RR 0.70. CONCLUSION: Drug X was effective, but studies of adverse effects are needed.", StanceSupporting},
		{"finding after the request", "RESULTS: RR 0.70. CONCLUSION: Larger trials are needed, although drug X was effective.", StanceSupporting},
		{"the word study in a finding", "RESULTS: RR 1.01. CONCLUSION: In this study drug X did not reduce falls.", StanceRefuting},
		{"recommendation to use", harms + "The evidence shows that drug X is effective and should be offered.", StanceSupporting},
		{"a need that is not research", harms + "Drug X prevents falls where a walking aid is needed.", StanceSupporting},
		{"evidence in a finding", "RESULTS: RR 0.70. CONCLUSION: The evidence shows that drug X is effective.", StanceSupporting},
	}
	for _, tc := range tests {
		if got, conf := ClassifyStance("Drug X and falls", tc.abstract, claim); got != tc.want {
			t.Errorf("%s: %s (%.2f), want %s", tc.name, got, conf, tc.want)
		}
	}
}

// A finding keeps its direction whatever open question shares its sentence, on
// either side and with any join. The results carry the opposite direction, so a
// lost finding shows.
func TestStanceKeepsFindingNextToOpenQuestion(t *testing.T) {
	const (
		claim = "Drug X reduces the risk of falls"
		harms = "RESULTS: Two adverse events and one adverse effect occurred. CONCLUSION: "
		gains = "RESULTS: Drug X was beneficial and improved balance. CONCLUSION: "
	)
	findings := []struct {
		text, results string
		want          Stance
	}{
		{"drug X was effective", harms, StanceSupporting},
		{"drug X reduced the risk of falls", harms, StanceSupporting},
		{"drug X did not reduce falls", gains, StanceRefuting},
		{"drug X had no effect", gains, StanceRefuting},
	}
	questions := []string{
		"its mechanism remains unclear",
		"the best dose is unknown",
		"further trials are needed",
		"more research on its efficacy is warranted",
		"there is a need for larger studies",
		"its efficacy in children remains to be proved",
	}
	for _, f := range findings {
		for _, q := range questions {
			for _, sentence := range []string{
				f.text + " but " + q + ".",
				f.text + ", but " + q + ".",
				f.text + "; however, " + q + ".",
				f.text + ", although " + q + ".",
				f.text + " while " + q + ".",
				f.text + ", yet " + q + ".",
				f.text + " and " + q + ".",
				f.text + ", and " + q + ".",
				f.text + ". " + q + ".",
				q + ", but " + f.text + ".",
				"it is unknown whether children benefit, but " + f.text + ".",
				"the best dose is unknown but " + f.text + ".",
				q + "; " + f.text + ".",
				q + ", yet " + f.text + ".",
				f.text + ", " + q + ".",
				"although " + q + ", " + f.text + ".",
				"while " + q + ", " + f.text + ".",
			} {
				if got, conf := ClassifyStance("Drug X and falls", f.results+sentence, claim); got != f.want {
					t.Errorf("%q: %s (%.2f), want %s", sentence, got, conf, f.want)
				}
			}
		}
	}
}

// An open question alone never decides, whichever outcome words it names.
func TestStanceOpenQuestionAloneNeverDecides(t *testing.T) {
	const null = "RESULTS: Drug X did not improve balance. There was no benefit. CONCLUSION: "
	outcomes := []string{
		"the efficacy of drug X", "the benefits and the efficacy of drug X",
		"protective effects", "any preventive or beneficial effect",
	}
	questions := []string{
		"%s remains unclear.",
		"%s has not been established.",
		"%s has not yet been studied and is unknown.",
		"%s remains to be proved, and trials are under way.",
		"%s should be studied further.",
		"%s warrants further investigation.",
		"Further trials are needed to determine %s and safety.",
		"Larger studies are required to confirm %s in children, women, and older adults.",
		"Randomized trials assessing %s, with adequate power, are needed.",
		"Additional studies of %s would be useful.",
		"There is a need for trials of %s.",
		"To confirm %s, larger trials are needed.",
		"In order to prove that drug X is effective through %s, more data are needed.",
		"Although data exist, %s remains unclear.",
		"The evidence on %s is inconclusive.",
		"No conclusion on %s can be drawn.",
	}
	for _, o := range outcomes {
		for _, q := range questions {
			sentence := fmt.Sprintf(q, o)
			if got, conf := ClassifyStance("Drug X and falls", null+sentence, "Drug X reduces the risk of falls"); got != StanceRefuting {
				t.Errorf("%q: %s (%.2f), want refuting from the results", sentence, got, conf)
			}
		}
	}
}

// A phrase that belongs to an open question goes with it, whatever joins them.
func TestStanceDropsTheWholeQuestion(t *testing.T) {
	const null = "RESULTS: Drug X did not improve balance. There was no benefit. CONCLUSION: "
	questions := []string{
		"Further trials are needed to determine whether drug X improves balance",
		"It is unclear whether drug X improves balance",
		"Larger studies are required to show that drug X improves balance",
		"Whether drug X improves balance is unknown",
		"It is not clear if drug X improves balance",
	}
	tails := []string{
		"while reducing the risk of falls", ", while reducing the risk of falls",
		"while it reduces the risk of falls", ", while it reduces the risk of falls",
		"and reduces the risk of falls", ", and prevents falls",
		"but also prevents falls", "but does not prevent benefits",
		", thereby reducing the risk of falls", ", reducing the risk of falls",
		"although not improving strength", "whereas it improves strength", ", whereas it improves strength",
		"but it prevents falls",
		"without increased risk, and with protective effects",
	}
	for _, q := range questions {
		for _, tail := range tails {
			sentence := strings.Replace(q+" "+tail+".", " ,", ",", 1)
			if got, conf := ClassifyStance("Drug X and falls", null+sentence, "Drug X reduces the risk of falls"); got != StanceRefuting {
				t.Errorf("%q: %s (%.2f), want refuting from the results", sentence, got, conf)
			}
		}
	}
	for _, sentence := range []string{
		"The efficacy but not the safety of drug X remains unclear.",
		"While promising for effective prevention, its efficacy is unclear.",
		"The best dose is unknown but with protective effects.",
		"The best dose is unknown but may have benefits.",
		"Whether drug X improves balance, is beneficial, and prevents falls remains to be established.",
		"Although trials are needed, improving balance and preventing falls.",
	} {
		if got, conf := ClassifyStance("Drug X and falls", null+sentence, "Drug X reduces the risk of falls"); got != StanceRefuting {
			t.Errorf("%q: %s (%.2f), want refuting from the results", sentence, got, conf)
		}
	}
}

// Dropping a clause must not join the sentences around it: the "not" of the
// first would otherwise negate the second.
func TestDropOpenQuestionsKeepsSentencesApart(t *testing.T) {
	abstract := "CONCLUSION: Drug X did not improve, but more research is needed. Drug X was effective."
	if got, conf := ClassifyStance("Drug X and falls", abstract, "Drug X reduces the risk of falls"); got != StanceMixed {
		t.Errorf("got %s (%.2f), want mixed", got, conf)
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
