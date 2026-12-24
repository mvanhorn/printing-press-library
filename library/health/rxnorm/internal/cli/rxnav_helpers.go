// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written helpers shared by the RxNorm novel commands.

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/rxnorm/internal/client"
)

// rxnavMaxRate is NLM's published per-IP ceiling for RxNav (20 requests/second).
const rxnavMaxRate = 20.0

// approxLowScore is the approximateTerm score under which a match is reported as low confidence.
const approxLowScore = 7.5

// rxnavClient builds the generated client with an explicit 20 req/s ceiling when
// --rate-limit was left on auto, so fan-out commands never exceed NLM's terms.
func rxnavClient(flags *rootFlags) (*client.Client, error) {
	saved := flags.rateLimit
	if flags.rateLimit <= 0 || flags.rateLimit > rxnavMaxRate {
		flags.rateLimit = rxnavMaxRate
	}
	c, err := flags.newClient()
	flags.rateLimit = saved
	return c, err
}

func rxGet(ctx context.Context, c *client.Client, path string, params map[string]string, out any) error {
	raw, err := c.Get(ctx, path, params)
	if err != nil {
		return classifyAPIErrorOnly(err)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

// collectInputs merges positional args with lines from --file ("-" reads stdin).
// Blank lines and lines starting with '#' are skipped. Call only after dryRunOK.
func collectInputs(args []string, file string, stdin io.Reader) ([]string, error) {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if s := strings.TrimSpace(a); s != "" {
			out = append(out, s)
		}
	}
	if file == "" {
		return out, nil
	}
	var r io.Reader
	if file == "-" {
		r = stdin
	} else {
		// #nosec G304 -- --file is the caller's own input list, opened read-only.
		f, err := os.Open(filepath.Clean(file))
		if err != nil {
			return nil, usageErr(fmt.Errorf("--file: %w", err))
		}
		defer f.Close()
		r = f
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading --file: %w", err)
	}
	return out, nil
}

var ndcShape = regexp.MustCompile(`^\d{4,5}-?\d{3,4}-?\d{1,2}$`)

// looksLikeNDC reports whether s is shaped like an NDC (hyphenated 10-digit or 11 digits).
func looksLikeNDC(s string) bool {
	s = strings.TrimSpace(s)
	if !ndcShape.MatchString(s) {
		return false
	}
	digits := strings.ReplaceAll(s, "-", "")
	return len(digits) == 10 || len(digits) == 11
}

// normalizeNDC converts 4-4-2, 5-3-2, 5-4-1 hyphenated NDCs and 11-digit NDCs
// into the 11-digit 5-4-2 form RxNav uses. Unhyphenated 10-digit codes are
// ambiguous and rejected.
func normalizeNDC(s string) (string, error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, "-")
	for _, p := range parts {
		for _, r := range p {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("NDC %q contains non-digit characters", s)
			}
		}
	}
	switch len(parts) {
	case 1:
		switch len(s) {
		case 11:
			return s, nil
		case 10:
			return "", fmt.Errorf("NDC %q is 10 digits without hyphens and is ambiguous; use the hyphenated 4-4-2, 5-3-2 or 5-4-1 form", s)
		default:
			return "", fmt.Errorf("NDC %q must be 11 digits or hyphenated", s)
		}
	case 3:
		a, b, c := parts[0], parts[1], parts[2]
		switch {
		case len(a) == 5 && len(b) == 4 && len(c) == 2:
			return a + b + c, nil
		case len(a) == 4 && len(b) == 4 && len(c) == 2:
			return "0" + a + b + c, nil
		case len(a) == 5 && len(b) == 3 && len(c) == 2:
			return a + "0" + b + c, nil
		case len(a) == 5 && len(b) == 4 && len(c) == 1:
			return a + b + "0" + c, nil
		}
	}
	return "", fmt.Errorf("NDC %q is not in 4-4-2, 5-3-2, 5-4-1 or 11-digit form", s)
}

type conceptProps struct {
	RxCUI string `json:"rxcui"`
	Name  string `json:"name"`
	TTY   string `json:"tty"`
}

func fetchProperties(ctx context.Context, c *client.Client, rxcui string) (conceptProps, error) {
	var resp struct {
		Properties *conceptProps `json:"properties"`
	}
	if err := rxGet(ctx, c, "/rxcui/"+rxcui+"/properties.json", nil, &resp); err != nil {
		return conceptProps{}, err
	}
	if resp.Properties == nil {
		return conceptProps{RxCUI: rxcui}, nil
	}
	return *resp.Properties, nil
}

// resolveResult is one row of `resolve` output.
type resolveResult struct {
	Input      string  `json:"input"`
	RxCUI      string  `json:"rxcui,omitempty"`
	Name       string  `json:"name,omitempty"`
	TTY        string  `json:"tty,omitempty"`
	Method     string  `json:"method"`
	Confidence string  `json:"confidence"`
	Score      float64 `json:"score,omitempty"`
	Matched    string  `json:"matched_term,omitempty"`
	NDC11      string  `json:"ndc11,omitempty"`
	Note       string  `json:"note,omitempty"`
	Error      string  `json:"error,omitempty"`
}

func lookupExact(ctx context.Context, c *client.Client, name string) ([]string, error) {
	var resp struct {
		IDGroup struct {
			RxnormID []string `json:"rxnormId"`
		} `json:"idGroup"`
	}
	if err := rxGet(ctx, c, "/rxcui.json", map[string]string{"name": name, "search": "2"}, &resp); err != nil {
		return nil, err
	}
	return resp.IDGroup.RxnormID, nil
}

// resolveInput runs the exact -> approximate -> spelling cascade, or NDC routing.
func resolveInput(ctx context.Context, c *client.Client, input string, approx bool) resolveResult {
	res := resolveResult{Input: input, Method: "none", Confidence: "none"}
	if looksLikeNDC(input) {
		ndc, err := normalizeNDC(input)
		if err != nil {
			res.Error = err.Error()
			return res
		}
		res.NDC11 = ndc
		var resp struct {
			IDGroup struct {
				RxnormID []string `json:"rxnormId"`
			} `json:"idGroup"`
		}
		if err := rxGet(ctx, c, "/rxcui.json", map[string]string{"idtype": "NDC", "id": ndc}, &resp); err != nil {
			res.Error = err.Error()
			return res
		}
		if len(resp.IDGroup.RxnormID) > 0 {
			res.RxCUI, res.Method, res.Confidence = resp.IDGroup.RxnormID[0], "ndc", "high"
		} else {
			var st struct {
				NDCStatus struct {
					Status string `json:"status"`
					RxCUI  string `json:"rxcui"`
				} `json:"ndcStatus"`
			}
			if err := rxGet(ctx, c, "/ndcstatus.json", map[string]string{"ndc": ndc}, &st); err != nil {
				res.Error = "ndcstatus lookup failed: " + err.Error()
				return res
			} else if st.NDCStatus.RxCUI != "" {
				res.RxCUI, res.Method, res.Confidence = st.NDCStatus.RxCUI, "ndc-history", "medium"
				res.Note = "NDC status is " + st.NDCStatus.Status + "; RXCUI comes from NDC history"
			}
		}
	} else {
		ids, err := lookupExact(ctx, c, input)
		if err != nil {
			res.Error = err.Error()
			return res
		}
		if len(ids) > 0 {
			res.RxCUI, res.Method, res.Confidence = ids[0], "exact", "high"
			if len(ids) > 1 {
				res.Note = fmt.Sprintf("%d concepts share this name; first returned", len(ids))
			}
		} else if approx {
			var ap struct {
				ApproximateGroup struct {
					Candidate []struct {
						RxCUI  string `json:"rxcui"`
						Score  string `json:"score"`
						Rank   string `json:"rank"`
						Name   string `json:"name"`
						Source string `json:"source"`
					} `json:"candidate"`
				} `json:"approximateGroup"`
			}
			if err := rxGet(ctx, c, "/approximateTerm.json", map[string]string{"term": input, "maxEntries": "5", "option": "1"}, &ap); err != nil {
				res.Error = err.Error()
				return res
			}
			if len(ap.ApproximateGroup.Candidate) > 0 {
				best := ap.ApproximateGroup.Candidate[0]
				for _, cand := range ap.ApproximateGroup.Candidate {
					if cand.Rank != best.Rank {
						break
					}
					if cand.Source == "RXNORM" && cand.Name != "" {
						best = cand
						break
					}
				}
				res.RxCUI, res.Method, res.Matched = best.RxCUI, "approximate", best.Name
				if v, perr := strconv.ParseFloat(strings.TrimSpace(best.Score), 64); perr == nil {
					res.Score = v
				}
				res.Confidence = "medium"
				// Below ~7.5 RxNav's approximate scores are mostly noise (garbage
				// strings still score around 6-7 against unrelated atoms).
				if res.Score < approxLowScore {
					res.Confidence = "low"
				}
			} else {
				var sp struct {
					SuggestionGroup struct {
						SuggestionList struct {
							Suggestion []string `json:"suggestion"`
						} `json:"suggestionList"`
					} `json:"suggestionGroup"`
				}
				if err := rxGet(ctx, c, "/spellingsuggestions.json", map[string]string{"name": input}, &sp); err != nil {
					res.Error = "spelling suggestions lookup failed: " + err.Error()
					return res
				} else {
					for _, s := range sp.SuggestionGroup.SuggestionList.Suggestion {
						if ids, err := lookupExact(ctx, c, s); err == nil && len(ids) > 0 {
							res.RxCUI, res.Method, res.Confidence, res.Matched = ids[0], "spelling", "low", s
							break
						}
					}
				}
			}
		}
	}
	if res.RxCUI != "" {
		if p, err := fetchProperties(ctx, c, res.RxCUI); err == nil {
			res.Name, res.TTY = p.Name, p.TTY
			if res.Matched == "" && res.Method != "exact" {
				res.Matched = p.Name
			}
		} else {
			res.Note = "properties lookup failed: " + err.Error()
		}
	} else if res.Error == "" && res.Note == "" {
		res.Note = "no RxNorm match"
	}
	return res
}

// resolveDrugOrRxCUI treats a bare numeric input that is not NDC-shaped as an
// RXCUI and looks up its properties directly; anything else goes through the
// resolveInput name/NDC cascade.
func resolveDrugOrRxCUI(ctx context.Context, c *client.Client, input string) resolveResult {
	if !isAllDigits(input) || looksLikeNDC(input) {
		return resolveInput(ctx, c, input, true)
	}
	res := resolveResult{Input: input, Method: "none", Confidence: "none"}
	p, err := fetchProperties(ctx, c, input)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if p.Name == "" {
		res.Note = "RXCUI " + input + " has no active RxNorm properties; if it was retired, run 'rxnorm-pp-cli remap " + input + "'"
		return res
	}
	res.RxCUI, res.Name, res.TTY, res.Method, res.Confidence = p.RxCUI, p.Name, p.TTY, "rxcui", "high"
	return res
}

// drugClass is a deduplicated RxClass membership.
type drugClass struct {
	ClassID    string `json:"class_id"`
	ClassName  string `json:"class_name"`
	ClassType  string `json:"class_type"`
	RelaSource string `json:"rela_source"`
}

var defaultClassTypes = []string{"ATC1-4", "EPC", "MOA", "VA"}

func parseCSVSet(s string, def []string) map[string]bool {
	vals := def
	if strings.TrimSpace(s) != "" {
		vals = strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
	}
	m := map[string]bool{}
	for _, v := range vals {
		m[strings.ToUpper(strings.TrimSpace(v))] = true
	}
	return m
}

// fetchClasses returns the distinct classes for an RXCUI, filtered to the given class types.
// RxClass also reports classes reached through multi-ingredient products (for
// example amlodipine/atorvastatin puts atorvastatin under calcium channel
// blockers). Unless includeCombos is set, memberships whose RxClass minConcept
// is a different, multi-ingredient concept are dropped.
func fetchClasses(ctx context.Context, c *client.Client, rxcui string, types map[string]bool, includeCombos bool) ([]drugClass, error) {
	var resp struct {
		List struct {
			Info []struct {
				Min struct {
					RxCUI string `json:"rxcui"`
					Name  string `json:"name"`
					TTY   string `json:"tty"`
				} `json:"minConcept"`
				Item struct {
					ClassID   string `json:"classId"`
					ClassName string `json:"className"`
					ClassType string `json:"classType"`
				} `json:"rxclassMinConceptItem"`
				RelaSource string `json:"relaSource"`
			} `json:"rxclassDrugInfo"`
		} `json:"rxclassDrugInfoList"`
	}
	if err := rxGet(ctx, c, "/rxclass/class/byRxcui.json", map[string]string{"rxcui": rxcui}, &resp); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []drugClass{}
	for _, i := range resp.List.Info {
		if !includeCombos && i.Min.RxCUI != rxcui && (i.Min.TTY == "MIN" || strings.Contains(i.Min.Name, " / ")) {
			continue
		}
		if len(types) > 0 && !types["ALL"] && !types[strings.ToUpper(i.Item.ClassType)] {
			continue
		}
		key := i.Item.ClassType + "|" + i.Item.ClassID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, drugClass{i.Item.ClassID, i.Item.ClassName, i.Item.ClassType, i.RelaSource})
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].ClassType != out[b].ClassType {
			return out[a].ClassType < out[b].ClassType
		}
		return out[a].ClassID < out[b].ClassID
	})
	return out, nil
}

// allRowsFailed returns an API error when every row in a batch failed, so a
// total outage (network down, 429s) does not exit 0 with only per-row errors.
func allRowsFailed(errs []string) error {
	if len(errs) == 0 {
		return nil
	}
	for _, e := range errs {
		if e == "" {
			return nil
		}
	}
	return apiErr(fmt.Errorf("all %d lookups failed; first error: %s", len(errs), errs[0]))
}

type fetchFailure struct {
	Input string `json:"input"`
	Step  string `json:"step"`
	Error string `json:"error"`
}

// singleIngredient returns the ingredient RXCUI for a product with exactly one
// IN, or "" when the concept has zero or several ingredients.
func singleIngredient(ctx context.Context, c *client.Client, rxcui string) string {
	var rel struct {
		RelatedGroup struct {
			ConceptGroup []struct {
				ConceptProperties []conceptProps `json:"conceptProperties"`
			} `json:"conceptGroup"`
		} `json:"relatedGroup"`
	}
	if err := rxGet(ctx, c, "/rxcui/"+rxcui+"/related.json", map[string]string{"tty": "IN"}, &rel); err != nil {
		return ""
	}
	var ids []string
	for _, g := range rel.RelatedGroup.ConceptGroup {
		for _, p := range g.ConceptProperties {
			ids = append(ids, p.RxCUI)
		}
	}
	if len(ids) == 1 {
		return ids[0]
	}
	return ""
}
