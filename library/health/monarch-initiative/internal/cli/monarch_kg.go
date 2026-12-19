// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the Monarch novel commands (differential,
// dossier, explain-match, gene-panel, crosswalk).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/internal/cliutil"
)

const (
	kgCausalGene    = "biolink:CausalGeneToDiseaseAssociation"
	kgCorrelatedGen = "biolink:CorrelatedGeneToDiseaseAssociation"
	kgDiseasePheno  = "biolink:DiseaseToPhenotypicFeatureAssociation"
	kgGenePheno     = "biolink:GeneToPhenotypicFeatureAssociation"
	kgMaxPageSize   = 500
)

// kgGetter is the subset of the generated client the novel commands use.
type kgGetter interface {
	Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error)
}

// kgAssoc is the slice of an association row the novel commands read.
type kgAssoc struct {
	Subject                 string   `json:"subject"`
	SubjectLabel            string   `json:"subject_label"`
	Object                  string   `json:"object"`
	ObjectLabel             string   `json:"object_label"`
	Predicate               string   `json:"predicate"`
	PrimaryKnowledgeSource  string   `json:"primary_knowledge_source"`
	FrequencyQualifier      string   `json:"frequency_qualifier"`
	FrequencyQualifierLabel string   `json:"frequency_qualifier_label"`
	Publications            []string `json:"publications"`
	Negated                 bool     `json:"negated"`
}

// kgExcluded reports whether an association asserts the feature is absent
// (negated, or the HPO Excluded frequency) so it must not count as present.
func kgExcluded(a kgAssoc) bool { return a.Negated || a.FrequencyQualifier == "HP:0040285" }

// kgPhenotypeSummary holds the merged label and strongest frequency qualifier
// for one positive phenotype association across knowledge sources.
type kgPhenotypeSummary struct {
	Label  string
	Freq   string
	FreqID string
}

// collectPositivePhenotypes filters out negated and Excluded-frequency rows,
// deduplicates phenotype CURIEs while retaining the strongest HPO frequency
// qualifier across sources, and returns the IDs sorted most frequent first.
func collectPositivePhenotypes(rows []kgAssoc, entityID string) ([]string, map[string]kgPhenotypeSummary) {
	terms := map[string]kgPhenotypeSummary{}
	order := make([]string, 0)
	for _, r := range rows {
		if kgExcluded(r) {
			continue
		}
		id, label := kgOtherSide(r, entityID)
		if !looksLikeCURIE(id) {
			continue
		}
		prev, ok := terms[id]
		if !ok {
			terms[id] = kgPhenotypeSummary{
				Label:  label,
				Freq:   r.FrequencyQualifierLabel,
				FreqID: r.FrequencyQualifier,
			}
			order = append(order, id)
			continue
		}
		if prev.Label == "" && label != "" {
			prev.Label = label
		}
		newRank := frequencyRank(r.FrequencyQualifier)
		oldRank := frequencyRank(prev.FreqID)
		if newRank < oldRank || (newRank == oldRank && prev.Freq == "" && r.FrequencyQualifierLabel != "") {
			prev.FreqID = r.FrequencyQualifier
			prev.Freq = r.FrequencyQualifierLabel
		}
		terms[id] = prev
	}
	sort.SliceStable(order, func(i, j int) bool {
		return frequencyRank(terms[order[i]].FreqID) < frequencyRank(terms[order[j]].FreqID)
	})
	return order, terms
}

type kgAssocPage struct {
	Total int       `json:"total"`
	Items []kgAssoc `json:"items"`
}

type kgEntity struct {
	ID          string   `json:"id"`
	Category    string   `json:"category"`
	Name        string   `json:"name"`
	Symbol      string   `json:"symbol"`
	Description string   `json:"description"`
	Synonym     []string `json:"synonym"`
	Xref        []string `json:"xref"`
	InTaxon     string   `json:"in_taxon_label"`
}

// scrub removes terminal control characters from remote strings before they
// reach a human-mode terminal line.
func scrub(s string) string {
	return strings.Map(func(r rune) rune {
		// Bidi overrides/isolates and line/paragraph separators can reorder
		// or break table output; ScrubTerminal handles C0/C1 controls.
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x2028 || r == 0x2029 || r == 0x200E || r == 0x200F {
			return -1
		}
		return r
	}, cliutil.ScrubTerminal(s))
}

// splitTerms turns positional args like "HP:1,HP:2 HP:3" into a deduped list.
func splitTerms(args []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, a := range args {
		for _, t := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
			t = strings.TrimSpace(t)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// curiePattern accepts prefix:local IDs and rejects characters that would
// change URL structure when the value lands in a path segment.
var curiePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]*:[^\s?#%/\\]+$`)

func looksLikeCURIE(s string) bool { return curiePattern.MatchString(s) }

func kgGetEntity(ctx context.Context, c kgGetter, id string) (kgEntity, error) {
	var e kgEntity
	data, err := c.Get(ctx, replacePathParam("/v3/api/entity/{id}", "id", id), nil)
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return e, fmt.Errorf("decoding entity %s: %w", id, err)
	}
	return e, nil
}

// kgResolve returns a CURIE for input. CURIEs pass through; free text is
// resolved with the autocomplete endpoint (first hit wins).
func kgResolve(ctx context.Context, c kgGetter, input string) (string, error) {
	input = strings.TrimSpace(input)
	if looksLikeCURIE(input) {
		return input, nil
	}
	data, err := c.Get(ctx, "/v3/api/autocomplete", map[string]string{"q": input})
	if err != nil {
		return "", err
	}
	var res struct {
		Items []kgEntity `json:"items"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return "", fmt.Errorf("decoding autocomplete results: %w", err)
	}
	if len(res.Items) == 0 {
		return "", notFoundErr(fmt.Errorf("no Monarch entity matches %q; try 'terms search --q %s'", input, input))
	}
	return res.Items[0].ID, nil
}

// kgAssocTable fetches up to max rows of the entity's association table for
// category. direct=true excludes rows inherited from descendant terms.
func kgAssocTable(ctx context.Context, c kgGetter, id, category string, max int, direct bool) (int, []kgAssoc, error) {
	path := replacePathParam(replacePathParam("/v3/api/entity/{id}/{category}", "id", id), "category", category)
	out := make([]kgAssoc, 0)
	total := 0
	for offset := 0; offset < max; {
		limit := max - offset
		if limit > kgMaxPageSize {
			limit = kgMaxPageSize
		}
		params := map[string]string{"limit": strconv.Itoa(limit), "offset": strconv.Itoa(offset)}
		if direct {
			params["direct"] = "true"
		}
		data, err := c.Get(ctx, path, params)
		if err != nil {
			return 0, nil, err
		}
		var page kgAssocPage
		if err := json.Unmarshal(data, &page); err != nil {
			return 0, nil, fmt.Errorf("decoding %s associations for %s: %w", category, id, err)
		}
		total = page.Total
		out = append(out, page.Items...)
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			break
		}
	}
	return total, out, nil
}

// kgOtherSide returns the CURIE and label on the far side of an association
// relative to id.
func kgOtherSide(a kgAssoc, id string) (string, string) {
	if a.Subject == id {
		return a.Object, a.ObjectLabel
	}
	return a.Subject, a.SubjectLabel
}

// frequencyRank orders HPO frequency qualifiers (lower = more frequent).
func frequencyRank(hp string) int {
	switch hp {
	case "HP:0040280": // Obligate (100%)
		return 0
	case "HP:0040281": // Very frequent (80-99%)
		return 1
	case "HP:0040282": // Frequent (30-79%)
		return 2
	case "HP:0040283": // Occasional (5-29%)
		return 3
	case "HP:0040284": // Very rare (1-4%)
		return 4
	case "HP:0040285": // Excluded (0%)
		return 6
	}
	return 5
}

var semsimGroups = []string{"Human Diseases", "Human Genes", "Mouse Genes", "Rat Genes", "Zebrafish Genes", "C. Elegans Genes"}

func normalizeSemsimGroup(g string) (string, error) {
	for _, v := range semsimGroups {
		if strings.EqualFold(strings.TrimSpace(g), v) {
			return v, nil
		}
	}
	return "", fmt.Errorf("invalid --group %q: must be one of %s", g, strings.Join(semsimGroups, ", "))
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		if k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// printRows renders simple human rows with every remote value scrubbed.
func printRows(w io.Writer, header []string, rows [][]string) {
	fmt.Fprintln(w, strings.Join(header, "\t"))
	for _, r := range rows {
		cells := make([]string, len(r))
		for i, v := range r {
			cells[i] = scrub(v)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
}
