// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the OLS novel commands (resolve, lineage,
// xrefs, map, is-a, common-ancestor).

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ols/internal/client"
)

// olsGetter is the subset of the generated client the novel commands use.
type olsGetter interface {
	Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error)
}

var _ olsGetter = (*client.Client)(nil)

// olsTerm is the subset of an OLS v1 term document the novel commands read.
type olsTerm struct {
	IRI                string          `json:"iri"`
	Label              string          `json:"label"`
	OboID              string          `json:"obo_id"`
	ShortForm          string          `json:"short_form"`
	OntologyName       string          `json:"ontology_name"`
	OntologyPrefix     string          `json:"ontology_prefix"`
	Description        []string        `json:"description"`
	Synonyms           []string        `json:"synonyms"`
	IsObsolete         bool            `json:"is_obsolete"`
	IsDefiningOntology bool            `json:"is_defining_ontology"`
	TermReplacedBy     json.RawMessage `json:"term_replaced_by"`
	OboXref            []olsOboXref    `json:"obo_xref"`
	Annotation         map[string]any  `json:"annotation"`
}

type olsOboXref struct {
	Database string `json:"database"`
	ID       string `json:"id"`
	URL      string `json:"url"`
}

// termSummary is the compact JSON shape the novel commands emit for a term.
type termSummary struct {
	OboID    string `json:"obo_id,omitempty"`
	Label    string `json:"label,omitempty"`
	IRI      string `json:"iri,omitempty"`
	Ontology string `json:"ontology,omitempty"`
}

func summarize(t olsTerm) termSummary {
	return termSummary{OboID: t.OboID, Label: t.Label, IRI: t.IRI, Ontology: t.OntologyName}
}

var curiePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*:[A-Za-z0-9_.-]+$`)

// classifyTermInput reports whether an input is an IRI, a CURIE, or a label.
func classifyTermInput(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case strings.Contains(s, "://"):
		return "iri"
	case curiePattern.MatchString(s):
		return "curie"
	default:
		return "label"
	}
}

func decodeEmbeddedTerms(raw json.RawMessage) ([]olsTerm, int, error) {
	var env struct {
		Embedded struct {
			Terms []olsTerm `json:"terms"`
		} `json:"_embedded"`
		Page struct {
			TotalPages int `json:"totalPages"`
		} `json:"page"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, 0, fmt.Errorf("decoding OLS terms: %w", err)
	}
	return env.Embedded.Terms, env.Page.TotalPages, nil
}

// pickDefining prefers the term from its defining ontology, then a preferred
// ontology, then the first hit.
func pickDefining(terms []olsTerm, preferOntology string) (olsTerm, bool) {
	if len(terms) == 0 {
		return olsTerm{}, false
	}
	if preferOntology != "" {
		for _, t := range terms {
			if strings.EqualFold(t.OntologyName, preferOntology) {
				return t, true
			}
		}
	}
	for _, t := range terms {
		if t.IsDefiningOntology {
			return t, true
		}
	}
	return terms[0], true
}

// lookupTerm resolves a CURIE, IRI, or exact label to one OLS term. The
// ontology argument is optional; when set, it scopes the lookup.
func lookupTerm(ctx context.Context, c olsGetter, input, ontology string) (olsTerm, bool, error) {
	input = strings.TrimSpace(input)
	switch classifyTermInput(input) {
	case "iri":
		return lookupByParam(ctx, c, "iri", input, ontology)
	case "curie":
		t, ok, err := lookupByParam(ctx, c, "obo_id", input, ontology)
		if err != nil || ok {
			return t, ok, err
		}
		// Some ontologies use non-OBO CURIEs; fall back to short form.
		return lookupByParam(ctx, c, "short_form", strings.Replace(input, ":", "_", 1), ontology)
	default:
		return lookupByLabel(ctx, c, input, ontology)
	}
}

func lookupByParam(ctx context.Context, c olsGetter, key, value, ontology string) (olsTerm, bool, error) {
	params := map[string]string{key: value}
	if ontology != "" {
		raw, err := c.Get(ctx, replacePathParam("/ontologies/{onto}/terms", "onto", ontology), params)
		if err != nil {
			return olsTerm{}, false, err
		}
		terms, _, err := decodeEmbeddedTerms(raw)
		if err != nil {
			return olsTerm{}, false, err
		}
		t, ok := pickDefining(terms, ontology)
		return t, ok, nil
	}
	raw, err := c.Get(ctx, "/terms/findByIdAndIsDefiningOntology", params)
	if err != nil {
		return olsTerm{}, false, err
	}
	terms, _, err := decodeEmbeddedTerms(raw)
	if err != nil {
		return olsTerm{}, false, err
	}
	if t, ok := pickDefining(terms, ""); ok {
		return t, true, nil
	}
	// Not defined anywhere OLS knows about; accept any importing ontology.
	raw, err = c.Get(ctx, "/terms", params)
	if err != nil {
		return olsTerm{}, false, err
	}
	terms, _, err = decodeEmbeddedTerms(raw)
	if err != nil {
		return olsTerm{}, false, err
	}
	t, ok := pickDefining(terms, "")
	return t, ok, nil
}

type olsSearchDoc struct {
	IRI            string `json:"iri"`
	Label          string `json:"label"`
	OboID          string `json:"obo_id"`
	OntologyName   string `json:"ontology_name"`
	OntologyPrefix string `json:"ontology_prefix"`
}

func searchExact(ctx context.Context, c olsGetter, text, ontology, fields string) ([]olsSearchDoc, error) {
	params := map[string]string{"q": text, "exact": "true", "type": "class", "rows": "10", "isDefiningOntology": "true"}
	if ontology != "" {
		params["ontology"] = ontology
		// local=true keeps terms defined in this ontology and drops imports
		// (an HP term inside MONDO, say).
		params["local"] = "true"
	}
	if fields != "" {
		params["queryFields"] = fields
	}
	raw, err := c.Get(ctx, "/search", params)
	if err != nil {
		return nil, err
	}
	var env struct {
		Response struct {
			Docs []olsSearchDoc `json:"docs"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decoding OLS search: %w", err)
	}
	return env.Response.Docs, nil
}

func lookupByLabel(ctx context.Context, c olsGetter, label, ontology string) (olsTerm, bool, error) {
	docs, err := searchExact(ctx, c, label, ontology, "label")
	if err != nil {
		return olsTerm{}, false, err
	}
	for _, d := range docs {
		if strings.EqualFold(d.Label, label) {
			return lookupByParam(ctx, c, "iri", d.IRI, d.OntologyName)
		}
	}
	return olsTerm{}, false, nil
}

// replacementRef normalizes term_replaced_by (IRI, CURIE, or short form; a
// string or a list) to a lookup input.
func replacementRef(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return normalizeTermRef(s)
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return normalizeTermRef(list[0])
	}
	return ""
}

var shortFormPattern = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*)_([0-9A-Za-z]+)$`)

func normalizeTermRef(s string) string {
	s = strings.TrimSpace(s)
	if m := shortFormPattern.FindStringSubmatch(s); m != nil {
		return m[1] + ":" + m[2]
	}
	return s
}

// hierarchy holds a parent walk from one or more starting terms.
type hierarchy struct {
	nodes   map[string]olsTerm
	parents map[string][]string
}

// maxWalkNodes bounds the parent walk so a deep ontology cannot fan out into
// hundreds of requests.
const maxWalkNodes = 300

// walkParents walks parent edges upward from start, fetching each node's
// direct parents. hierarchical switches to hierarchicalParents (part_of etc.).
func walkParents(ctx context.Context, c olsGetter, ontology string, start olsTerm, hierarchical bool, h *hierarchy) error {
	if h.nodes == nil {
		h.nodes = map[string]olsTerm{}
		h.parents = map[string][]string{}
	}
	endpoint := "parents"
	if hierarchical {
		endpoint = "hierarchicalParents"
	}
	queue := []olsTerm{start}
	h.nodes[start.IRI] = start
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if _, done := h.parents[cur.IRI]; done {
			continue
		}
		if len(h.parents) >= maxWalkNodes {
			return fmt.Errorf("hierarchy walk stopped after %d terms", maxWalkNodes)
		}
		path := replacePathParam(replacePathParam("/ontologies/{onto}/terms/{iri}/"+endpoint, "onto", ontology), "iri", cur.IRI)
		parents, err := fetchAllTerms(ctx, c, path)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(parents))
		for _, p := range parents {
			ids = append(ids, p.IRI)
			if _, seen := h.nodes[p.IRI]; !seen {
				h.nodes[p.IRI] = p
				queue = append(queue, p)
			}
		}
		sort.Strings(ids)
		h.parents[cur.IRI] = ids
	}
	return nil
}

func fetchAllTerms(ctx context.Context, c olsGetter, path string) ([]olsTerm, error) {
	var all []olsTerm
	for page := 0; page < 50; page++ {
		raw, err := c.Get(ctx, path, map[string]string{"size": "500", "page": fmt.Sprint(page)})
		if err != nil {
			return nil, err
		}
		terms, totalPages, err := decodeEmbeddedTerms(raw)
		if err != nil {
			return nil, err
		}
		all = append(all, terms...)
		if page+1 >= totalPages {
			break
		}
	}
	return all, nil
}

// ancestorsOf returns every ancestor IRI of iri in the walked hierarchy.
func (h *hierarchy) ancestorsOf(iri string) map[string]bool {
	out := map[string]bool{}
	stack := append([]string(nil), h.parents[iri]...)
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if out[n] {
			continue
		}
		out[n] = true
		stack = append(stack, h.parents[n]...)
	}
	return out
}

// pathsToRoots enumerates term-to-root paths (term first), capped at limit.
func (h *hierarchy) pathsToRoots(iri string, limit int) [][]string {
	var out [][]string
	var walk func(n string, acc []string)
	walk = func(n string, acc []string) {
		if len(out) >= limit {
			return
		}
		for _, seen := range acc {
			if seen == n {
				return // cycle guard
			}
		}
		acc = append(acc, n)
		ps := h.parents[n]
		if len(ps) == 0 {
			out = append(out, append([]string(nil), acc...))
			return
		}
		for _, p := range ps {
			walk(p, acc)
		}
	}
	walk(iri, nil)
	return out
}

// shortestPathTo returns the shortest term-to-target parent path, or nil.
func (h *hierarchy) shortestPathTo(from, target string) []string {
	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == target {
			var path []string
			for cur := n; cur != ""; cur = prev[cur] {
				path = append([]string{cur}, path...)
			}
			return path
		}
		for _, p := range h.parents[n] {
			if _, seen := prev[p]; !seen {
				prev[p] = n
				queue = append(queue, p)
			}
		}
	}
	return nil
}

func (h *hierarchy) summaries(iris []string) []termSummary {
	out := make([]termSummary, 0, len(iris))
	for _, iri := range iris {
		out = append(out, summarize(h.nodes[iri]))
	}
	return out
}

// readTermInputs collects term inputs from args, then --file (or "-" for stdin).
func readTermInputs(args []string, file string, stdin io.Reader) ([]string, error) {
	inputs := append([]string(nil), args...)
	if file == "" {
		return inputs, nil
	}
	var r io.Reader = stdin
	if file != "-" {
		f, err := os.Open(file) // #nosec G304 -- reads the path the user passed to --file
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		inputs = append(inputs, line)
	}
	return inputs, sc.Err()
}

// partialResultError marks a non-zero exit from a command that already
// printed every row (a failed lookup, or an is-a check that did not match).
// The wrapped error keeps its exit code, and Execute still ships --deliver
// output for it, since the rows were written.
type partialResultError struct{ err error }

func (e *partialResultError) Error() string { return e.err.Error() }
func (e *partialResultError) Unwrap() error { return e.err }

func partialResultErr(err error) error { return printedResultErr(apiErr(err)) }

func printedResultErr(err error) error { return &partialResultError{err: err} }

func isPartialResult(err error) bool {
	var p *partialResultError
	return As(err, &p)
}

// resultKeepFields are the row keys --agent/--compact must keep on the novel
// commands' list outputs; the generic compactor would otherwise drop them.
var resultKeepFields = []string{
	"input", "kind", "found", "obo_id", "label", "iri", "ontology", "definition",
	"is_obsolete", "replaced_by", "source", "target", "method", "via", "error",
	"definition_error", "replaced_by_error",
}

// pickDefinition chooses the definition from an OLS v2 class document.
// v1 term JSON mixes rdfs:comment into description[], often first, and the v2
// "definition" list mixes it in too. A reified entry (one carrying a value and
// axioms) is the curated definition; otherwise the document's own
// definitionProperty list, which OLS orders by preference (IAO_0000115 before
// rdfs:comment), picks which annotation to read.
func pickDefinition(v2 json.RawMessage) string {
	var doc map[string]json.RawMessage
	if json.Unmarshal(v2, &doc) != nil {
		return ""
	}
	var items []json.RawMessage
	if json.Unmarshal(doc["definition"], &items) != nil {
		items = []json.RawMessage{doc["definition"]}
	}
	for _, it := range items {
		if v := reifiedValue(it); v != "" {
			return v
		}
	}
	for _, prop := range rawStrings(doc["definitionProperty"]) {
		if prop == "definition" {
			continue
		}
		if v := firstAnnotationValue(doc[prop]); v != "" {
			return v
		}
	}
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

// reifiedValue returns the value of a reified annotation object, or "".
func reifiedValue(raw json.RawMessage) string {
	var obj struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Value
	}
	return ""
}

// firstAnnotationValue reads an annotation that may be a string, a reified
// object, or a list of either.
func firstAnnotationValue(raw json.RawMessage) string {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		list = []json.RawMessage{raw}
	}
	for _, it := range list {
		if v := reifiedValue(it); v != "" {
			return v
		}
		var s string
		if json.Unmarshal(it, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

func rawStrings(raw json.RawMessage) []string {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(raw, &many)
	return many
}

// termDefinition fetches the term's definition via the OLS v2 class endpoint.
// It never falls back to the v1 description: that array mixes rdfs:comment
// text in before the definition, so a comment could be shown as a definition.
// A failed v2 request is returned so callers can report it.
func termDefinition(ctx context.Context, c olsGetter, t olsTerm) (string, error) {
	path := replacePathParam(replacePathParam("/v2/ontologies/{onto}/classes/{iri}", "onto", t.OntologyName), "iri", t.IRI)
	raw, err := c.Get(ctx, path, nil)
	if err != nil {
		return "", fmt.Errorf("definition lookup failed: %w", err)
	}
	return pickDefinition(raw), nil
}
