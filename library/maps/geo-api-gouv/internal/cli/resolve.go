// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type geoNamedRef struct {
	Code string `json:"code"`
	Nom  string `json:"nom"`
}

type resolveCandidate struct {
	Nom          string       `json:"nom"`
	Code         string       `json:"code"`
	CodesPostaux []string     `json:"codesPostaux,omitempty"`
	Population   int64        `json:"population"`
	Exact        bool         `json:"exact"`
	Epci         *geoNamedRef `json:"epci,omitempty"`
	Departement  *geoNamedRef `json:"departement,omitempty"`
	Region       *geoNamedRef `json:"region,omitempty"`
}

type resolveResult struct {
	Query        string             `json:"query"`
	Match        *resolveCandidate  `json:"match"`
	Ambiguous    bool               `json:"ambiguous"`
	ExactMatches int                `json:"exact_matches"`
	Candidates   []resolveCandidate `json:"candidates"`
	Note         string             `json:"note,omitempty"`
}

// rankResolveCandidates puts normalized exact-name matches first, then
// orders by population so the largest homonym leads.
func rankResolveCandidates(query string, cands []resolveCandidate) []resolveCandidate {
	q := normalizeGeoName(query)
	for i := range cands {
		cands[i].Exact = normalizeGeoName(cands[i].Nom) == q
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Exact != cands[j].Exact {
			return cands[i].Exact
		}
		return cands[i].Population > cands[j].Population
	})
	return cands
}

func buildResolveResult(query string, cands []resolveCandidate, keep int) resolveResult {
	cands = rankResolveCandidates(query, cands)
	res := resolveResult{Query: query, Candidates: make([]resolveCandidate, 0)}
	for _, c := range cands {
		if c.Exact {
			res.ExactMatches++
		}
	}
	if len(cands) > 0 {
		best := cands[0]
		res.Match = &best
	}
	res.Ambiguous = res.ExactMatches > 1
	if res.ExactMatches == 0 && len(cands) > 0 {
		res.Note = "no exact name match; match is the most populous fuzzy candidate"
	}
	if len(cands) > keep {
		cands = cands[:keep]
	}
	res.Candidates = append(res.Candidates, cands...)
	return res
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var dept string
	var limit int
	var fromStdin bool
	cmd := &cobra.Command{
		Use:   "resolve [name...]",
		Short: "Turn a free-text French commune name into its INSEE code, postal codes and EPCI/département/région",
		Long: strings.Trim(`
Resolve commune names to INSEE codes with exact-first ranking. API Géo's name
search is fuzzy ("Paris" returns "Parisot" first); resolve asks for population
boosting, prefers accent- and case-insensitive exact matches, and sets
ambiguous=true when several communes share the name.

Use this command to turn a free-text commune name into its INSEE code and hierarchy.
Do NOT use it to check whether a postal code and city pair match; use 'postcode-check' instead.
Do NOT use it for INSEE codes you already have; use 'audit-codes' instead.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli resolve Saint-Denis --agent
  geo-api-gouv-pp-cli resolve "St Etienne" --dept 42
  printf 'Paris\nLyon\n' | geo-api-gouv-pp-cli resolve --stdin --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "name=Saint-Denis"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			names := append([]string{}, args...)
			if fromStdin {
				lines, err := readStdinLines(cmd)
				if err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				names = append(names, lines...)
			}
			if len(names) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a commune name argument (or --stdin) is required"))
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			if err := normalizeScopeFlags(&dept, nil); err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			results := make([]resolveResult, 0, len(names))
			for _, name := range names {
				params := map[string]string{
					"nom":    expandSaintAbbrev(name),
					"boost":  "population",
					"fields": "nom,code,codesPostaux,population,epci,departement,region",
					"limit":  strconv.Itoa(20),
				}
				if dept != "" {
					params["codeDepartement"] = dept
				}
				data, err := c.Get(ctx, "/communes", params)
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("resolving %q: %w", name, err), flags)
				}
				cands := make([]resolveCandidate, 0)
				if err := json.Unmarshal(data, &cands); err != nil {
					return fmt.Errorf("parsing communes for %q: %w", name, err)
				}
				results = append(results, buildResolveResult(name, cands, limit))
			}
			if len(results) == 1 && !fromStdin {
				res := results[0]
				if res.Match == nil {
					if !wantsHumanTable(cmd.OutOrStdout(), flags) {
						_ = printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "query", "match", "ambiguous", "exact_matches", "candidates", "note")
					}
					return notFoundErr(fmt.Errorf("no commune matches %q", res.Query))
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "query", "match", "ambiguous", "exact_matches", "candidates", "note")
				}
				printResolveHuman(cmd, res)
				return nil
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, "query", "match", "ambiguous", "exact_matches", "candidates", "note")
			}
			for _, r := range results {
				printResolveHuman(cmd, r)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dept, "dept", "", "Restrict matches to a département code (e.g. 93, 2A, 974)")
	cmd.Flags().IntVar(&limit, "limit", 5, "Maximum candidates to list per name")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read one commune name per line from stdin")
	return cmd
}

func printResolveHuman(cmd *cobra.Command, r resolveResult) {
	w := cmd.OutOrStdout()
	if r.Match == nil {
		fmt.Fprintf(w, "%s: no match\n", r.Query)
		return
	}
	flag := ""
	if r.Ambiguous {
		flag = fmt.Sprintf("  (ambiguous: %d communes share this name)", r.ExactMatches)
	}
	fmt.Fprintf(w, "%s -> %s %s%s\n", r.Query, r.Match.Code, r.Match.Nom, flag)
	for _, c := range r.Candidates {
		dep := ""
		if c.Departement != nil {
			dep = c.Departement.Nom
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\tpop %d\tCP %s\n", c.Code, c.Nom, dep, c.Population, strings.Join(c.CodesPostaux, ","))
	}
}
