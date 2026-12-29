// Hand-authored novel command: consensus engine. Not generated.
package cli

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mvanhorn/printing-press-library/library/other/scientific-consensus/internal/scengine"
	"github.com/spf13/cobra"
)

type workBrief struct {
	Title string `json:"title"`
	// Authors carries the full OpenAlex author list, in OpenAlex order and
	// verbatim (no "et al.", no initials conversion), so downstream
	// consumers cite real authors instead of inventing them. Omitted when
	// the work has no authorships.
	Authors []string `json:"authors,omitempty"`
	// Journal is the primary location's source display name. Omitted when
	// the work has no primary_location.source — normal, not an error.
	Journal    string          `json:"journal,omitempty"`
	Year       int             `json:"year,omitempty"`
	DOI        string          `json:"doi,omitempty"`
	CitedBy    int             `json:"cited_by_count"`
	Design     scengine.Design `json:"design"`
	Stance     scengine.Stance `json:"stance"`
	StanceConf float64         `json:"stance_confidence"`
	// Abstract is the reconstructed OpenAlex abstract, capped at
	// maxAbstractChars so downstream LLM prompts built from this JSON stay
	// bounded. Empty string when the source has no abstract.
	Abstract string `json:"abstract"`
	// AbstractTruncated is true when Abstract was clipped; "…" marks each cut.
	AbstractTruncated bool `json:"abstract_truncated,omitempty"`
	// Retraction and RetractionNote are set only for works a retraction
	// signal kept out of the score. They are omitempty so the JSON of an
	// ordinary study is byte-identical to what it was before retraction
	// exclusion existed.
	Retraction     scengine.Retraction `json:"retraction,omitempty"`
	RetractionNote string              `json:"retraction_note,omitempty"`
	// Notice and NoticeNote are set only for works kept out of the score
	// because they are a notice about, or a reply to, another paper.
	Notice     scengine.Notice `json:"notice,omitempty"`
	NoticeNote string          `json:"notice_note,omitempty"`
}

type consensusOutput struct {
	Claim            string                    `json:"claim"`
	Verdict          scengine.Verdict          `json:"verdict"`
	ConsensusScore   float64                   `json:"consensus_score"`
	Confidence       float64                   `json:"confidence"`
	EvidenceStrength scengine.EvidenceStrength `json:"evidence_strength"`
	NearUnanimous    bool                      `json:"near_unanimous,omitempty"`
	ApexDesign       scengine.Design           `json:"apex_design"`
	StudyCount       int                       `json:"study_count"`
	Supporting       int                       `json:"supporting"`
	Refuting         int                       `json:"refuting"`
	Mixed            int                       `json:"mixed"`
	Inconclusive     int                       `json:"inconclusive"`
	TotalCitations   int                       `json:"total_citations"`
	// RetractedExcluded counts works kept out of the score by a retraction
	// signal. Reported separately from StudyCount so a reader can see that
	// works were dropped and why, rather than inferring it from a gap.
	RetractedExcluded int `json:"retracted_excluded,omitempty"`
	// NoticesExcluded counts notices and replies kept out of the score. They
	// are not retracted papers, so they have a count of their own.
	NoticesExcluded int    `json:"notices_excluded,omitempty"`
	Method          string `json:"stance_method"`
	// RelevanceGate names the gate that filtered the works: pico,
	// llm_split:<provider> or token_overlap. Empty when nothing was fetched.
	RelevanceGate string      `json:"relevance_gate,omitempty"`
	TopSupporting []workBrief `json:"top_supporting"`
	TopRefuting   []workBrief `json:"top_refuting"`
	// AllStudies lists every analyzed work (post relevance gate) in fetch
	// (relevance) order, so content-aware consumers can re-filter by
	// abstract instead of trusting the top lists alone. Works excluded as
	// retracted, then notices and replies, are appended at the end carrying
	// their reason, because a work dropped from the score must remain visible
	// to the reader.
	AllStudies []workBrief `json:"all_studies"`
	Note       string      `json:"note,omitempty"`
}

// maxAbstractChars bounds per-study abstract length in JSON output, in runes,
// including the "…" that marks each cut in a truncated abstract.
const maxAbstractChars = 1500

// abstractCutWindow is how far back from the cap clipAbstract looks for a
// word boundary before falling back to a plain rune cut.
const abstractCutWindow = 200

// maxConclusionChars bounds, in runes, how much of the cap the conclusion of a
// clipped abstract may take, so the text before it keeps at least half.
const maxConclusionChars = 750

// minOpeningChars is how much of the opening, in runes, a clipped abstract
// keeps when its results alone would fill the space before the conclusion.
const minOpeningChars = 350

// conclusionHeading and resultsHeading match section headings of a structured
// abstract. The colon is required: the words themselves are ordinary prose.
var (
	conclusionHeading = regexp.MustCompile(`(?i)\b(?:authors['\x{2019}]\s+)?(?:conclusions?|interpretation)(?:\s+and\s+\w+)?\s*:`)
	resultsHeading    = regexp.MustCompile(`(?i)\b(?:main\s+)?(?:results|findings)\s*:`)
)

// clipAbstract caps an abstract at maxAbstractChars runes. When a conclusion
// heading starts past the cut, the middle is dropped instead of the end: the
// clipped text is the opening, the results and the conclusion, with "…" at each
// cut, because an abstract states its finding last. Without such a heading the
// opening alone is kept and ends with "…". The bool reports whether anything
// was removed.
func clipAbstract(s string) (string, bool) {
	if len(s) <= maxAbstractChars {
		return s, false
	}
	r := []rune(s)
	if len(r) <= maxAbstractChars {
		return s, false
	}
	at := conclusionHeading.FindAllStringIndex(s, -1)
	if len(at) == 0 {
		return cutAtWord(r, maxAbstractChars), true
	}
	conclusionByte := at[len(at)-1][0]
	start := utf8.RuneCountInString(s[:conclusionByte])
	conclusion := cutAtWord(r[start:], maxConclusionChars)
	room := maxAbstractChars - utf8.RuneCountInString(conclusion) - 1 // the joining space
	if start <= room {
		return cutAtWord(r, maxAbstractChars), true
	}
	return clipBeforeConclusion(s[:conclusionByte], room) + " " + conclusion, true
}

// clipBeforeConclusion caps the text before the conclusion at limit runes. The
// results come first and the opening gets the rest, at least minOpeningChars;
// what is dropped is the end of the opening, usually the methods.
func clipBeforeConclusion(s string, limit int) string {
	r := []rune(s)
	at := resultsHeading.FindStringIndex(s)
	if at == nil {
		return cutAtWord(r, limit)
	}
	start := utf8.RuneCountInString(s[:at[0]])
	openingRoom := max(limit-(len(r)-start)-1, minOpeningChars)
	if start <= openingRoom {
		return cutAtWord(r, limit)
	}
	opening := cutAtWord(r[:start], openingRoom)
	results := cutAtWord(r[start:], limit-utf8.RuneCountInString(opening)-1)
	return opening + " " + strings.TrimSpace(results)
}

// cutAtWord caps r at limit runes. Longer text is cut at the last whitespace in
// the final abstractCutWindow runes (or on a rune boundary when there is none)
// and ends with "…", which counts toward limit.
func cutAtWord(r []rune, limit int) string {
	if len(r) <= limit {
		return string(r)
	}
	end := limit - 1 // leave room for the marker
	for i := end; i >= end-abstractCutWindow; i-- {
		if unicode.IsSpace(r[i]) {
			return strings.TrimRightFunc(string(r[:i]), unicode.IsSpace) + "…"
		}
	}
	return string(r[:end]) + "…"
}

func newNovelConsensusCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var yearFrom int
	var enrich bool

	cmd := &cobra.Command{
		Use:   "consensus <claim>",
		Short: "Answer 'what does the evidence say about X' with a consensus score across sources",
		Long: "Fetch the most relevant works for a claim, classify each study's design and\n" +
			"stance, and compute a tier- and citation-weighted Consensus Score, Confidence,\n" +
			"and Evidence Strength. Stance is heuristic without an AI key. Do NOT treat the\n" +
			"score as a peer-reviewed conclusion; use `evidence` to inspect study designs.\n\n" +
			"Optional LLM-assisted stance classification: set one of these API keys (checked\n" +
			"in this priority order, first one set wins) to classify stance with that model\n" +
			"instead of the lexical heuristic:\n" +
			"  1. ANTHROPIC_API_KEY  (claude-haiku-4-5-20251001)\n" +
			"  2. OPENAI_API_KEY     (gpt-4o-mini)\n" +
			"  3. GEMINI_API_KEY     (gemini-2.0-flash)\n" +
			"  4. GROQ_API_KEY       (llama-3.3-70b-versatile)\n" +
			"  5. MISTRAL_API_KEY    (mistral-small-latest)\n" +
			"The LLM path is best-effort: a single attempt with a 15s timeout, and any error\n" +
			"silently falls back to the heuristic. The method used is reported as\n" +
			"stance_method (heuristic or llm:<provider>).\n\n" +
			"The same key also backs the relevance gate: when a claim has no polarity verb to\n" +
			"split on, one LLM call splits it into intervention and outcome. Any error or empty\n" +
			"split falls back to the title/topic overlap gate. The gate used is reported as\n" +
			"relevance_gate (pico, llm_split:<provider> or token_overlap).",
		Example:     "  scientific-consensus-pp-cli consensus \"vitamin D reduces respiratory infections\" --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:no-error-path-probe": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				fmt.Fprintln(cmd.OutOrStdout(), "would analyze consensus for the claim")
				return nil
			}
			claim, err := requireQuery(args)
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			filter := ""
			if yearFrom > 0 {
				filter = fmt.Sprintf("from_publication_date:%d-01-01", yearFrom)
			}
			works, _, err := fetchWorks(ctx, c, claim, filter, "relevance_score:desc", limit)
			if err != nil {
				return classifyAPIError(err, flags)
			}

			// Relevance gate: drop works whose title/topic share no content
			// token with the claim, before enrichment so excluded works cost
			// no PubMed lookups and never enter the score.
			fetched := len(works)
			// Detect retractions and twins first: a twin dropped by the
			// relevance gate must still mark its relevant copy.
			works = markRetractions(works)
			works, gate := filterRelevant(ctx, claim, works)
			dropped := fetched - len(works)

			// Retraction gate: a retracted work is not evidence, so it is
			// dropped before enrichment and scoring. The excluded works are
			// kept in retracted for the study list, with their reason.
			works, retracted := filterRetracted(works)
			// Notices and replies are not studies; same treatment.
			works, notices := filterNotices(works)

			if enrich {
				enrichPubTypes(ctx, works, 50)
			}

			// Status line on stderr while stance classification runs (which can
			// be slow when an AI key drives per-work LLM calls). Auto-disabled
			// for --json/pipes so machine output stays clean.
			prog := newProgress(flags, "analyzing works", len(works))
			prog.update(len(works))
			scored, stances := scoreWorks(ctx, works, claim)
			prog.done()
			result := scengine.Consensus(scored)

			out := consensusOutput{
				Claim: claim, Verdict: result.Verdict, ConsensusScore: result.ConsensusScore,
				Confidence: result.Confidence, EvidenceStrength: result.EvidenceStrength,
				ApexDesign: result.ApexDesign, StudyCount: result.StudyCount,
				Supporting: result.Supporting, Refuting: result.Refuting, Mixed: result.Mixed,
				Inconclusive: result.Inconclusive, TotalCitations: result.TotalCitations,
				NearUnanimous:     result.NearUnanimous,
				RetractedExcluded: len(retracted),
				NoticesExcluded:   len(notices),
				Method:            stanceMethodLabel(stances),
				RelevanceGate:     gate,
			}
			out.TopSupporting = topByStance(stances, scengine.StanceSupporting, 3)
			out.TopRefuting = topByStance(stances, scengine.StanceRefuting, 3)
			out.AllStudies = append(allStudyBriefs(stances), retractedBriefs(retracted)...)
			out.AllStudies = append(out.AllStudies, noticeBriefs(notices)...)
			out.Note = consensusNote(result.StudyCount, len(retracted), len(notices), dropped, result.Verdict)

			return emit(cmd, flags, out, func(w io.Writer) { renderConsensus(w, out) })
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 40, "number of works to analyze (max 200)")
	cmd.Flags().IntVar(&yearFrom, "year-from", 0, "only include works published from this year onward")
	cmd.Flags().BoolVar(&enrich, "enrich", true, "enrich study-design classification with PubMed publication types")
	return cmd
}

// consensusNote is the single home for the advisory note on a consensus
// result. Two distinct populations feed it and they are not interchangeable:
// dropped counts works the relevance gate removed from everything fetched,
// while retracted counts works that already passed that gate and were then
// excluded as retracted. So retracted works are described as "relevant" and
// dropped works as "fetched" or "off-topic" — and an empty score with
// retractions is never reported as "no works found", because works were
// found. The same holds for notices, which also passed the relevance gate.
// Every branch lives here so the wording cannot drift between stages.
func consensusNote(studyCount, retracted, notices, dropped int, verdict scengine.Verdict) string {
	if studyCount == 0 {
		switch {
		case notices > 0:
			var parts []string
			if retracted > 0 {
				parts = append(parts, fmt.Sprintf("%d relevant work(s) were excluded as retracted", retracted))
			}
			parts = append(parts, fmt.Sprintf("%d relevant work(s) were excluded as notices or replies", notices))
			if dropped > 0 {
				parts = append(parts, fmt.Sprintf("%d off-topic work(s) were excluded by the relevance gate", dropped))
			}
			return "no scorable works remained; " + strings.Join(parts, ", ")
		case retracted > 0 && dropped > 0:
			return fmt.Sprintf("no scorable works remained; %d relevant work(s) were excluded as retracted and %d off-topic work(s) were excluded by the relevance gate", retracted, dropped)
		case retracted > 0:
			return fmt.Sprintf("all %d relevant work(s) were excluded as retracted; try a broader claim, different sources, or review the retraction labels", retracted)
		case dropped > 0:
			return fmt.Sprintf("no relevant works remained; %d fetched work(s) were excluded by the relevance gate", dropped)
		default:
			return "no works found; try a broader claim or --data-source live"
		}
	}

	var frags []string
	if verdict == scengine.VerdictInsufficient {
		frags = append(frags, "fewer than 3 directional studies; treat as preliminary")
	}
	if dropped > 0 {
		frags = append(frags, fmt.Sprintf("%d off-topic work(s) excluded by relevance gate", dropped))
	}
	if retracted > 0 {
		frags = append(frags, fmt.Sprintf("%d retracted work(s) excluded from the score", retracted))
	}
	if notices > 0 {
		frags = append(frags, fmt.Sprintf("%d notice(s) or replies excluded from the score", notices))
	}
	return strings.Join(frags, "; ")
}

// stanceMethodLabel summarizes how stance was classified across the analyzed
// works. Without an AI key every work is "heuristic"; with a key configured the
// dispatcher uses the LLM and falls back to heuristic per-work on any error, so
// we report the LLM provider when at least one work was classified by it.
func stanceMethodLabel(stances []workStance) string {
	if len(stances) == 0 {
		// No works classified: reflect the configured upgrade path, if any.
		if name := scengine.LLMProviderName(); name != "" {
			return "llm:" + name
		}
		return "heuristic"
	}
	for _, s := range stances {
		if strings.HasPrefix(s.StanceMethod, "llm:") {
			return s.StanceMethod
		}
	}
	return "heuristic"
}

func topByStance(stances []workStance, stance scengine.Stance, n int) []workBrief {
	matches := make([]workStance, 0)
	for _, s := range stances {
		if s.Stance == stance {
			matches = append(matches, s)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Work.CitedBy > matches[j].Work.CitedBy })
	if len(matches) > n {
		matches = matches[:n]
	}
	out := make([]workBrief, 0, len(matches))
	for _, m := range matches {
		abstract, truncated := clipAbstract(m.Work.Abstract)
		out = append(out, workBrief{
			Title: m.Work.Title, Authors: m.Work.Authors, Journal: m.Work.Venue,
			Year: m.Work.Year, DOI: m.Work.DOI, CitedBy: m.Work.CitedBy,
			Design: m.Design, Stance: m.Stance, StanceConf: m.Confidence,
			Abstract: abstract, AbstractTruncated: truncated,
		})
	}
	return out
}

// allStudyBriefs converts every analyzed work into a workBrief, preserving the
// input (relevance) order. Always returns a non-nil slice so JSON emits [] for
// zero studies rather than null.
func allStudyBriefs(stances []workStance) []workBrief {
	out := make([]workBrief, 0, len(stances))
	for _, s := range stances {
		abstract, truncated := clipAbstract(s.Work.Abstract)
		out = append(out, workBrief{
			Title: s.Work.Title, Authors: s.Work.Authors, Journal: s.Work.Venue,
			Year: s.Work.Year, DOI: s.Work.DOI, CitedBy: s.Work.CitedBy,
			Design: s.Design, Stance: s.Stance, StanceConf: s.Confidence,
			Abstract: abstract, AbstractTruncated: truncated,
		})
	}
	return out
}

// retractedBriefs converts retraction-excluded works into workBriefs carrying
// the reason they were dropped. Stance and Design are deliberately left empty:
// these works were never classified, and emitting a zero-value stance would
// read as "inconclusive finding" rather than "not assessed".
func retractedBriefs(works []scWork) []workBrief {
	out := make([]workBrief, 0, len(works))
	for _, w := range works {
		abstract, truncated := clipAbstract(w.Abstract)
		out = append(out, workBrief{
			Title: w.Title, Year: w.Year, DOI: w.DOI, CitedBy: w.CitedBy,
			Abstract: abstract, AbstractTruncated: truncated,
			Retraction: w.Retraction, RetractionNote: w.Retraction.Label(),
		})
	}
	return out
}

// noticeBriefs is retractedBriefs for the works filterNotices excluded.
func noticeBriefs(works []scWork) []workBrief {
	out := make([]workBrief, 0, len(works))
	for _, w := range works {
		abstract, truncated := clipAbstract(w.Abstract)
		out = append(out, workBrief{
			Title: w.Title, Year: w.Year, DOI: w.DOI, CitedBy: w.CitedBy,
			Abstract: abstract, AbstractTruncated: truncated,
			Authors: w.Authors, Journal: w.Venue,
			Notice: w.Notice, NoticeNote: w.Notice.Label(),
		})
	}
	return out
}

func renderConsensus(w io.Writer, o consensusOutput) {
	fmt.Fprintf(w, "Claim: %s\n\n", o.Claim)
	fmt.Fprintf(w, "  Verdict:           %s\n", o.Verdict)
	fmt.Fprintf(w, "  Consensus score:   %+.2f  (-1 refute … +1 support)\n", o.ConsensusScore)
	fmt.Fprintf(w, "  Confidence:        %.0f%%\n", o.Confidence*100)
	fmt.Fprintf(w, "  Evidence strength: %s (apex: %s)\n", o.EvidenceStrength, o.ApexDesign)
	if o.NearUnanimous {
		fmt.Fprintf(w, "  Near-unanimous:    yes  (zero dissent; check whether contrary work was filtered out)\n")
	}
	fmt.Fprintf(w, "  Studies analyzed:  %d  (support %d / refute %d / mixed %d / inconclusive %d)\n",
		o.StudyCount, o.Supporting, o.Refuting, o.Mixed, o.Inconclusive)
	fmt.Fprintf(w, "  Total citations:   %d\n", o.TotalCitations)
	if o.RetractedExcluded > 0 {
		fmt.Fprintf(w, "  Retracted:         %d excluded from the score\n", o.RetractedExcluded)
	}
	if o.NoticesExcluded > 0 {
		fmt.Fprintf(w, "  Notices/replies:   %d excluded from the score\n", o.NoticesExcluded)
	}
	fmt.Fprintf(w, "  Stance method:     %s\n", o.Method)
	if o.RelevanceGate != "" {
		fmt.Fprintf(w, "  Relevance gate:    %s\n", o.RelevanceGate)
	}
	if len(o.TopSupporting) > 0 {
		fmt.Fprintln(w, "\n  Top supporting:")
		for _, b := range o.TopSupporting {
			fmt.Fprintf(w, "    • [%d, cites=%d, %s] %s\n", b.Year, b.CitedBy, b.Design, truncate(b.Title, 80))
		}
	}
	if len(o.TopRefuting) > 0 {
		fmt.Fprintln(w, "\n  Top refuting:")
		for _, b := range o.TopRefuting {
			fmt.Fprintf(w, "    • [%d, cites=%d, %s] %s\n", b.Year, b.CitedBy, b.Design, truncate(b.Title, 80))
		}
	}
	if o.Note != "" {
		fmt.Fprintf(w, "\n  Note: %s\n", o.Note)
	}
}
