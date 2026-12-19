// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

var postalCodeRe = regexp.MustCompile(`^[0-9]{5}$`)

type postcodeCommune struct {
	Code string `json:"code"`
	Nom  string `json:"nom"`
}

type postcodeCheckResult struct {
	PostalCode string            `json:"postal_code"`
	City       string            `json:"city"`
	Status     string            `json:"status"`
	Match      *postcodeCommune  `json:"match,omitempty"`
	Candidates []postcodeCommune `json:"candidates"`
}

// splitPostcodePair parses "69003,Lyon", "69003;Lyon", "69003<TAB>Lyon" or "69003 Lyon".
func splitPostcodePair(line string) (string, string, bool) {
	for _, sep := range []string{",", ";", "\t"} {
		if i := strings.Index(line, sep); i > 0 {
			return strings.TrimSpace(line[:i]), strings.Trim(strings.TrimSpace(line[i+1:]), `"`), true
		}
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	return fields[0], strings.Join(fields[1:], " "), true
}

// classifyPostcodePair compares a city name against the communes that a
// postal code serves, using accent/case/abbreviation-insensitive matching.
func classifyPostcodePair(cp, city string, communes []postcodeCommune) postcodeCheckResult {
	res := postcodeCheckResult{PostalCode: cp, City: city, Candidates: make([]postcodeCommune, 0, len(communes))}
	res.Candidates = append(res.Candidates, communes...)
	if len(communes) == 0 {
		res.Status = "unknown_cp"
		return res
	}
	want := normalizeGeoName(city)
	for _, c := range communes {
		if normalizeGeoName(c.Nom) == want {
			m := c
			res.Match = &m
			res.Status = "ok"
			return res
		}
	}
	res.Status = "mismatch"
	return res
}

func newNovelPostcodeCheckCmd(flags *rootFlags) *cobra.Command {
	var fromStdin bool
	cmd := &cobra.Command{
		Use:   "postcode-check [postal-code] [city]",
		Short: "Check whether a postal code and city name belong together, with candidate communes when they do not.",
		Long: strings.Trim(`
Validate postal code and commune name pairs. Postal codes and INSEE codes are
many-to-many in France, so each pair returns ok, mismatch (with the communes
that postal code actually serves) or unknown_cp. Names are compared without
accents, case, hyphens, and with St/Ste expanded. Each postal code is fetched
once per run, so batches stay cheap.

Use this command to check whether a postal code and city name belong together.
Do NOT use it to look up a commune from a name alone; use 'resolve' instead.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli postcode-check 69003 Lyon --agent
  geo-api-gouv-pp-cli postcode-check 42000 "St Etienne"
  printf '75001,Paris\n13001,Lyon\n' | geo-api-gouv-pp-cli postcode-check --stdin --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "postal-code=69003;city=Lyon"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "postcode-check")
			}
			type pair struct{ cp, city string }
			pairs := make([]pair, 0)
			if len(args) > 0 {
				if len(args) < 2 {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("both a postal code and a city name are required"))
				}
				pairs = append(pairs, pair{args[0], strings.Join(args[1:], " ")})
			}
			if fromStdin {
				lines, err := readStdinLines(cmd)
				if err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				for i, l := range lines {
					cp, city, ok := splitPostcodePair(l)
					if !ok {
						return usageErr(fmt.Errorf("stdin line %d: expected '<postal code>,<city>'", i+1))
					}
					pairs = append(pairs, pair{cp, city})
				}
			}
			if len(pairs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a postal code and city (or --stdin) are required"))
			}
			for _, p := range pairs {
				if !postalCodeRe.MatchString(p.cp) {
					return usageErr(fmt.Errorf("invalid postal code %q: expected 5 digits", p.cp))
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			cache := map[string][]postcodeCommune{}
			results := make([]postcodeCheckResult, 0, len(pairs))
			for _, p := range pairs {
				communes, ok := cache[p.cp]
				if !ok {
					data, err := c.Get(ctx, "/communes", map[string]string{"codePostal": p.cp, "fields": "nom,code"})
					if err != nil {
						return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("looking up postal code %s: %w", p.cp, err), flags)
					}
					communes = make([]postcodeCommune, 0)
					if err := json.Unmarshal(data, &communes); err != nil {
						return fmt.Errorf("parsing communes for %s: %w", p.cp, err)
					}
					cache[p.cp] = communes
				}
				results = append(results, classifyPostcodePair(p.cp, p.city, communes))
			}
			keep := []string{"postal_code", "city", "status", "match", "candidates"}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(results) == 1 && !fromStdin {
					return printJSONFilteredKeep(cmd.OutOrStdout(), results[0], flags, keep...)
				}
				return printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, keep...)
			}
			for _, r := range results {
				names := make([]string, 0, len(r.Candidates))
				for _, cand := range r.Candidates {
					names = append(names, cand.Nom+" ("+cand.Code+")")
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %s\t%s\t%s\n", r.PostalCode, r.City, r.Status, strings.Join(names, ", "))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read '<postal code>,<city>' pairs from stdin, one per line")
	return cmd
}
