// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/alphafold-db/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/alphafold-db/internal/config"
)

// afPrediction is the subset of an AlphaFold DB /prediction record the
// hand-written commands read. Pointer fields keep "missing" distinct from 0.
type afPrediction struct {
	ModelEntityID          string   `json:"modelEntityId"`
	EntryID                string   `json:"entryId"`
	UniprotAccession       string   `json:"uniprotAccession"`
	UniprotID              string   `json:"uniprotId"`
	UniprotDescription     string   `json:"uniprotDescription"`
	Gene                   string   `json:"gene"`
	OrganismScientificName string   `json:"organismScientificName"`
	TaxID                  *int     `json:"taxId"`
	ToolUsed               string   `json:"toolUsed"`
	IsComplex              bool     `json:"isComplex"`
	IsReviewed             *bool    `json:"isReviewed"`
	GlobalMetricValue      *float64 `json:"globalMetricValue"`
	FractionVeryLow        *float64 `json:"fractionPlddtVeryLow"`
	FractionLow            *float64 `json:"fractionPlddtLow"`
	FractionConfident      *float64 `json:"fractionPlddtConfident"`
	FractionVeryHigh       *float64 `json:"fractionPlddtVeryHigh"`
	LatestVersion          *int     `json:"latestVersion"`
	AllVersions            []int    `json:"allVersions"`
	UniprotStart           *int     `json:"uniprotStart"`
	UniprotEnd             *int     `json:"uniprotEnd"`
	ModelCreatedDate       string   `json:"modelCreatedDate"`
	CifURL                 string   `json:"cifUrl"`
	BcifURL                string   `json:"bcifUrl"`
	PdbURL                 string   `json:"pdbUrl"`
	PaeImageURL            string   `json:"paeImageUrl"`
	PaeDocURL              string   `json:"paeDocUrl"`
	PlddtDocURL            string   `json:"plddtDocUrl"`
	MsaURL                 string   `json:"msaUrl"`
	AMAnnotationsURL       string   `json:"amAnnotationsUrl"`
	AMAnnotationsHg19URL   string   `json:"amAnnotationsHg19Url"`
	AMAnnotationsHg38URL   string   `json:"amAnnotationsHg38Url"`
}

func (p afPrediction) id() string {
	if p.ModelEntityID != "" {
		return p.ModelEntityID
	}
	return p.EntryID
}

// accessionPattern accepts UniProt accessions (6 or 10 chars) and AlphaFold
// model IDs such as AF-P00520-F1 or AF-Q5VSL9-2-F1.
var accessionPattern = regexp.MustCompile(`^(?i:[A-Z0-9][A-Z0-9-]{3,40})$`)

func normalizeQualifier(raw string) (string, error) {
	q := strings.TrimSpace(raw)
	if q == "" {
		return "", errors.New("accession is required")
	}
	if !accessionPattern.MatchString(q) {
		return "", fmt.Errorf("%q is not a UniProt accession or AlphaFold model ID (examples: P00519, AF-P00519-F1)", raw)
	}
	return strings.ToUpper(q), nil
}

// fetchPredictions calls /prediction/{qualifier}. A 404 or empty result is
// returned as (nil, nil) so callers can report "no model" distinctly from
// transport failures.
func fetchPredictions(ctx context.Context, c *client.Client, qualifier string) ([]afPrediction, error) {
	data, err := c.Get(ctx, "/prediction/"+qualifier, nil)
	if err != nil {
		var apiErr *client.APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusBadRequest) {
			return nil, nil
		}
		return nil, err
	}
	var preds []afPrediction
	if err := json.Unmarshal(data, &preds); err != nil {
		var single afPrediction
		if err2 := json.Unmarshal(data, &single); err2 == nil && single.id() != "" {
			return []afPrediction{single}, nil
		}
		return nil, fmt.Errorf("parsing /prediction/%s response: %w", qualifier, err)
	}
	return preds, nil
}

// canonicalPrediction picks the canonical model for a qualifier: an exact
// model-ID match, else AF-<acc>-F1, else the first non-complex record.
func canonicalPrediction(preds []afPrediction, qualifier string) (afPrediction, bool) {
	if len(preds) == 0 {
		return afPrediction{}, false
	}
	q := strings.ToUpper(qualifier)
	for _, p := range preds {
		if strings.EqualFold(p.id(), q) {
			return p, true
		}
	}
	want := "AF-" + q + "-F1"
	for _, p := range preds {
		if strings.EqualFold(p.id(), want) {
			return p, true
		}
	}
	for _, p := range preds {
		if !p.IsComplex {
			return p, true
		}
	}
	return preds[0], true
}

// selectModel returns the canonical model, or the model whose ID matches
// modelID when --model was given.
func selectModel(preds []afPrediction, qualifier, modelID string) (afPrediction, error) {
	if modelID != "" {
		for _, p := range preds {
			if strings.EqualFold(p.id(), modelID) {
				return p, nil
			}
		}
		ids := make([]string, 0, len(preds))
		for _, p := range preds {
			ids = append(ids, p.id())
		}
		return afPrediction{}, notFoundErr(fmt.Errorf("model %q not found for %s; available: %s", modelID, qualifier, strings.Join(ids, ", ")))
	}
	p, ok := canonicalPrediction(preds, qualifier)
	if !ok {
		return afPrediction{}, notFoundErr(fmt.Errorf("no AlphaFold model found for %s", qualifier))
	}
	return p, nil
}

// lookupModel resolves a qualifier to one model, mapping a missing model to
// a typed not-found error.
func lookupModel(ctx context.Context, flags *rootFlags, qualifier, modelID string) (afPrediction, error) {
	c, err := flags.newClient()
	if err != nil {
		return afPrediction{}, err
	}
	preds, err := fetchPredictions(ctx, c, qualifier)
	if err != nil {
		return afPrediction{}, classifyAPIErrorOnly(err)
	}
	if len(preds) == 0 {
		return afPrediction{}, notFoundErr(fmt.Errorf("no AlphaFold model found for %s", qualifier))
	}
	return selectModel(preds, qualifier, modelID)
}

// fileUserAgent is sent on static /files/ downloads. The AlphaFold file host
// rejects some default client User-Agents with 403.
func fileUserAgent() string {
	return "alphafold-db-pp-cli/" + version
}

// fetchFile downloads one static AlphaFold file (confidence JSON, PAE JSON,
// AlphaMissense CSV, model files) with a descriptive User-Agent.
const maxFileBytes = 512 << 20

// filesOrigin returns the scheme://host that serves /files/ for the configured
// API base URL, so ALPHAFOLD_DB_BASE_URL (and test mocks) cover file fetches too.
func filesOrigin(baseURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid base URL %q", baseURL)
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}

// resolveFileURL validates that rawURL is an AlphaFold DB file URL and points
// it at the configured origin.
func resolveFileURL(rawURL, baseURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != "alphafold.ebi.ac.uk" || u.User != nil {
		return "", fmt.Errorf("refusing to fetch non-AlphaFold URL %q", rawURL)
	}
	origin, err := filesOrigin(baseURL)
	if err != nil {
		return "", err
	}
	u.Scheme, u.Host = origin.Scheme, origin.Host
	return u.String(), nil
}

// pinRedirectsToOrigin keeps every redirect hop on the file URL's own
// scheme://host. The shared policy only rejects private addresses and HTTPS
// downgrades, so without this a public redirect could hand back another
// host's bytes as AlphaFold model data.
func pinRedirectsToOrigin(hc *http.Client, target string) {
	origin, err := url.Parse(target)
	if err != nil {
		return
	}
	shared := hc.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !strings.EqualFold(req.URL.Scheme, origin.Scheme) || !strings.EqualFold(req.URL.Host, origin.Host) {
			return fmt.Errorf("refusing redirect off the AlphaFold file origin to %s://%s", req.URL.Scheme, req.URL.Host)
		}
		if shared != nil {
			return shared(req, via)
		}
		return nil
	}
}

// pp:client-call
func fetchFile(ctx context.Context, flags *rootFlags, rawURL string) ([]byte, error) {
	if rawURL == "" {
		return nil, notFoundErr(errors.New("this model does not publish that file"))
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return nil, configErr(err)
	}
	flags.applyTLSFlags(cfg)
	target, err := resolveFileURL(rawURL, cfg.BaseURL)
	if err != nil {
		return nil, usageErr(err)
	}
	hc, err := client.NewPlainHTTPClient(flags.timeout, cfg)
	if err != nil {
		return nil, configErr(err)
	}
	pinRedirectsToOrigin(hc, target)
	ctx, cancel := boundCtx(ctx, flags)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fileUserAgent())
	req.Header.Set("Accept", "*/*")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", target, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, notFoundErr(fmt.Errorf("GET %s: HTTP 404 (file not published for this model version)", target))
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, rateLimitErr(fmt.Errorf("GET %s: HTTP 429 rate limited", target))
	case resp.StatusCode >= 400:
		return nil, apiErr(fmt.Errorf("GET %s: HTTP %d", target, resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", target, err)
	}
	if len(body) > maxFileBytes {
		return nil, apiErr(fmt.Errorf("%s is larger than %d MB; download it directly", target, maxFileBytes>>20))
	}
	return body, nil
}

// residueConfidence is the per-residue pLDDT file shape.
type residueConfidence struct {
	ResidueNumber      []int     `json:"residueNumber"`
	ConfidenceScore    []float64 `json:"confidenceScore"`
	ConfidenceCategory []string  `json:"confidenceCategory"`
}

func parseResidueConfidence(data []byte) (residueConfidence, error) {
	var rc residueConfidence
	if err := json.Unmarshal(data, &rc); err != nil {
		return rc, fmt.Errorf("parsing per-residue confidence file: %w", err)
	}
	if len(rc.ResidueNumber) != len(rc.ConfidenceScore) {
		return rc, fmt.Errorf("per-residue confidence file is inconsistent: %d residues, %d scores", len(rc.ResidueNumber), len(rc.ConfidenceScore))
	}
	return rc, nil
}

func (rc residueConfidence) scoreMap() map[int]float64 {
	m := make(map[int]float64, len(rc.ResidueNumber))
	for i, r := range rc.ResidueNumber {
		m[r] = rc.ConfidenceScore[i]
	}
	return m
}

// amRow is one AlphaMissense substitution.
type amRow struct {
	Variant       string  `json:"variant"`
	Position      int     `json:"position"`
	Reference     string  `json:"reference"`
	Alternate     string  `json:"alternate"`
	Pathogenicity float64 `json:"am_pathogenicity"`
	Class         string  `json:"am_class"`
}

var variantPattern = regexp.MustCompile(`^([A-Z])([0-9]+)([A-Z])$`)

// parseAlphaMissenseCSV parses the per-model aa-substitutions CSV
// (protein_variant,am_pathogenicity,am_class).
func parseAlphaMissenseCSV(data []byte) ([]amRow, error) {
	r := csv.NewReader(bufio.NewReader(strings.NewReader(string(data))))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("reading AlphaMissense header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	vi, ok1 := col["protein_variant"]
	pi, ok2 := col["am_pathogenicity"]
	ci, ok3 := col["am_class"]
	if !ok1 || !ok2 || !ok3 {
		return nil, fmt.Errorf("unexpected AlphaMissense header %v", header)
	}
	rows := make([]amRow, 0, 4096)
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading AlphaMissense CSV: %w", err)
		}
		if len(rec) <= vi || len(rec) <= pi || len(rec) <= ci {
			continue
		}
		m := variantPattern.FindStringSubmatch(strings.TrimSpace(rec[vi]))
		if m == nil {
			continue
		}
		pos, _ := strconv.Atoi(m[2])
		score, err := strconv.ParseFloat(strings.TrimSpace(rec[pi]), 64)
		if err != nil {
			continue
		}
		rows = append(rows, amRow{Variant: m[0], Position: pos, Reference: m[1], Alternate: m[3], Pathogenicity: score, Class: amClassName(strings.TrimSpace(rec[ci]))})
	}
	return rows, nil
}

// amClassName expands the CSV's abbreviated classes.
func amClassName(c string) string {
	switch strings.ToLower(c) {
	case "lben", "likely_benign":
		return "likely_benign"
	case "lpath", "likely_pathogenic":
		return "likely_pathogenic"
	case "amb", "ambiguous":
		return "ambiguous"
	}
	return c
}

func roundTo(v float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if v < 0 {
		return float64(int64(v*p-0.5)) / p
	}
	return float64(int64(v*p+0.5)) / p
}

func sortedInts(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
