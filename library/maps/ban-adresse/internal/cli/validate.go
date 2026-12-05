// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type validateResult struct {
	Query    string    `json:"query"`
	Verdict  string    `json:"verdict"`
	Reasons  []string  `json:"reasons"`
	Best     *banMatch `json:"best"`
	RunnerUp *banMatch `json:"runner_up"`
	Gap      *float64  `json:"score_gap"`
}

// banTypeRank orders BAN result types from most to least precise.
var banTypeRank = map[string]int{"housenumber": 4, "street": 3, "locality": 2, "municipality": 1}

// computeVerdict applies the score, gap and precision rules to the top two matches.
func computeVerdict(features []banFeature, minScore, minGap float64, want string) (string, []string, *float64) {
	reasons := make([]string, 0)
	if len(features) == 0 {
		return "not_found", append(reasons, "no BAN match for this query"), nil
	}
	best := features[0].Properties
	var gap *float64
	if len(features) > 1 {
		g := best.Score - features[1].Properties.Score
		gap = &g
	}
	verdict := "ok"
	if best.Score < minScore {
		verdict = "low_score"
		reasons = append(reasons, fmt.Sprintf("top score %.3f is below --min-score %.2f", best.Score, minScore))
	}
	if gap != nil && *gap < minGap {
		if verdict == "ok" {
			verdict = "ambiguous"
		}
		reasons = append(reasons, fmt.Sprintf("runner-up %q is within %.3f of the top match (--min-gap %.2f)", features[1].Properties.Label, *gap, minGap))
	}
	if want != "" && banTypeRank[best.Type] < banTypeRank[want] {
		if verdict == "ok" {
			verdict = "imprecise"
		}
		reasons = append(reasons, fmt.Sprintf("matched a %s, wanted %s precision", best.Type, want))
	}
	return verdict, reasons, gap
}

func newNovelValidateCmd(flags *rootFlags) *cobra.Command {
	var want, postcode, citycode string
	var minScore, minGap float64
	var strict bool

	cmd := &cobra.Command{
		Use:   "validate [address]",
		Short: "Get an ok, ambiguous, low_score, imprecise or not_found verdict for one French address instead of a raw score.",
		Long: strings.Trim(`
Geocode one French address against the Base Adresse Nationale and turn the
match into a verdict: ok, ambiguous (runner-up too close), low_score,
imprecise (matched a street or commune when you wanted a house number), or
not_found. Exits 0 for every verdict; add --strict to exit 1 when the verdict
is not ok.

Use this command to check one address. Do NOT use this command for a CSV file; use 'triage' instead.`, "\n"),
		Example: strings.Trim(`
  ban-adresse-pp-cli validate "8 boulevard du Port 44380 Pornichet" --want housenumber --json
  ban-adresse-pp-cli validate "rue de la gare" --min-gap 0.15
  ban-adresse-pp-cli validate "20 avenue de Segur" --postcode 75007 --strict`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "address=8 boulevard du Port 44380 Pornichet;--want=housenumber",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := requireFiniteFlags(map[string]float64{"min-score": minScore, "min-gap": minGap}); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "validate")
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			if q == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an address argument is required, e.g. validate \"8 bd du port 44380 Pornichet\""))
			}
			if want != "" {
				if _, ok := banTypeRank[want]; !ok {
					return usageErr(fmt.Errorf("--want must be one of housenumber, street, locality, municipality (got %q)", want))
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			features, err := banSearch(cmd.Context(), c, q, 2, map[string]string{"postcode": postcode, "citycode": citycode})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			verdict, reasons, gap := computeVerdict(features, minScore, minGap, want)
			res := validateResult{Query: q, Verdict: verdict, Reasons: reasons, Gap: gap}
			if len(features) > 0 {
				m := features[0].match()
				res.Best = &m
			}
			if len(features) > 1 {
				m := features[1].match()
				res.RunnerUp = &m
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), res, flags); err != nil {
					return err
				}
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "verdict: %s\n", verdict)
				if res.Best != nil {
					fmt.Fprintf(w, "best:    %s (score %.3f, %s, citycode %s, %.6f,%.6f)\n", res.Best.Label, res.Best.Score, res.Best.Type, res.Best.Citycode, res.Best.Lat, res.Best.Lon)
				}
				if res.RunnerUp != nil {
					fmt.Fprintf(w, "runner-up: %s (score %.3f)\n", res.RunnerUp.Label, res.RunnerUp.Score)
				}
				for _, r := range reasons {
					fmt.Fprintf(w, "  - %s\n", r)
				}
			}
			if strict && verdict != "ok" {
				return &cliError{code: 1, err: fmt.Errorf("verdict %s", verdict)}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&want, "want", "", "Required precision: housenumber, street, locality or municipality")
	cmd.Flags().Float64Var(&minScore, "min-score", 0.7, "Minimum acceptable score for the top match (0-1)")
	cmd.Flags().Float64Var(&minGap, "min-gap", 0.1, "Minimum score gap between the top match and the runner-up")
	cmd.Flags().StringVar(&postcode, "postcode", "", "Restrict the search to a postal code, e.g. 44380")
	cmd.Flags().StringVar(&citycode, "citycode", "", "Restrict the search to an INSEE commune code, e.g. 44132")
	cmd.Flags().BoolVar(&strict, "strict", false, "Exit 1 when the verdict is not ok")
	return cmd
}
