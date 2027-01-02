// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type sexGapEntry struct {
	Country string   `json:"country"`
	Name    string   `json:"name,omitempty"`
	Region  string   `json:"region,omitempty"`
	Year    int      `json:"year"`
	Male    float64  `json:"male"`
	Female  float64  `json:"female"`
	Gap     float64  `json:"male_minus_female"`
	Ratio   *float64 `json:"male_to_female_ratio"`

	// sortGap is the unrounded gap used for ordering, so display rounding
	// never reorders near-equal countries.
	sortGap float64
}

type sexGapResult struct {
	Indicator  string        `json:"indicator"`
	Region     string        `json:"region,omitempty"`
	SinceYear  int           `json:"since_year,omitempty"`
	Series     string        `json:"series,omitempty"`
	Countries  int           `json:"countries_with_both_sexes"`
	Results    []sexGapEntry `json:"results"`
	NoSexSplit []string      `json:"countries_without_sex_split,omitempty"`
	Note       string        `json:"note,omitempty"`
}

// computeSexGaps pairs SEX_MLE and SEX_FMLE rows per country at the latest
// year where both exist. rows must share one Dim2/Dim3 combination.
func computeSexGaps(rows []ghoFact) ([]sexGapEntry, []string) {
	type pair struct {
		male, female *float64
		region       string
	}
	byCountry := map[string]map[int]*pair{}
	hasAny := map[string]bool{}
	for _, r := range rows {
		hasAny[r.SpatialDim] = true
		if r.NumericValue == nil || (r.Dim1 != "SEX_MLE" && r.Dim1 != "SEX_FMLE") {
			continue
		}
		if byCountry[r.SpatialDim] == nil {
			byCountry[r.SpatialDim] = map[int]*pair{}
		}
		p := byCountry[r.SpatialDim][r.TimeDim]
		if p == nil {
			p = &pair{region: r.ParentLocationCode}
			byCountry[r.SpatialDim][r.TimeDim] = p
		}
		v := *r.NumericValue
		if r.Dim1 == "SEX_MLE" {
			p.male = &v
		} else {
			p.female = &v
		}
	}
	out := []sexGapEntry{}
	without := []string{}
	for country := range hasAny {
		bestYear := 0
		var best *pair
		for y, p := range byCountry[country] {
			if p.male != nil && p.female != nil && y > bestYear {
				bestYear, best = y, p
			}
		}
		if best == nil {
			without = append(without, country)
			continue
		}
		e := sexGapEntry{Country: country, Region: best.region, Year: bestYear, Male: *best.male, Female: *best.female, Gap: round2(*best.male - *best.female), sortGap: *best.male - *best.female}
		if *best.female != 0 {
			r := round2(*best.male / *best.female)
			e.Ratio = &r
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].sortGap) != math.Abs(out[j].sortGap) {
			return math.Abs(out[i].sortGap) > math.Abs(out[j].sortGap)
		}
		return out[i].Country < out[j].Country
	})
	sort.Strings(without)
	return out, without
}

func newNovelSexGapCmd(flags *rootFlags) *cobra.Command {
	var region string
	var top, since int

	cmd := &cobra.Command{
		Use:   "sex-gap <indicator>",
		Short: "Rank countries by the gap between male and female values on an indicator at their latest shared year.",
		Long: strings.Trim(`
For a sex-disaggregated indicator, pair each country's male and female values
at the latest year where both exist, then sort by the size of the gap
(male minus female). Countries that only publish a both-sexes figure are listed
separately instead of being dropped silently.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli sex-gap WHOSIS_000001 --region AFR --top 15
  who-gho-pp-cli sex-gap WHOSIS_000001 --top 10 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--region=AFR;--top=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sex-gap")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. sex-gap WHOSIS_000001"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			if top < 0 {
				return usageErr(fmt.Errorf("--top must be positive"))
			}
			regionCode, err := normalizeRegion(region)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			sinceFilter, sinceYear := sinceClause(since)
			filter := odataAnd("SpatialDimType eq 'COUNTRY'", condClause(regionCode != "", "ParentLocationCode eq "+odataQuote(regionCode)), sinceFilter)
			rows, err := fetchFacts(ctx, c, code, filter, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res := sexGapResult{Indicator: code, Region: regionCode, SinceYear: sinceYear, Results: []sexGapEntry{}}
			// Keep one Dim2/Dim3 combination (the most widely covered) so
			// male/female pairs compare like with like.
			sexRows := []ghoFact{}
			for _, r := range rows {
				if r.Dim1Type == "SEX" {
					sexRows = append(sexRows, r)
				}
			}
			if len(sexRows) == 0 {
				res.Note = "this indicator is not disaggregated by sex (Dim1 is not SEX); check with: who-gho-pp-cli describe " + code
				return printJSONFilteredOrNote(cmd, flags, res)
			}
			combo := map[string]map[string]bool{}
			for _, r := range sexRows {
				k := r.Dim2 + "/" + r.Dim3
				if combo[k] == nil {
					combo[k] = map[string]bool{}
				}
				combo[k][r.SpatialDim] = true
			}
			bestKey := ""
			for k, cs := range combo {
				if bestKey == "" || len(cs) > len(combo[bestKey]) || (len(cs) == len(combo[bestKey]) && k < bestKey) {
					bestKey = k
				}
			}
			kept := []ghoFact{}
			for _, r := range sexRows {
				if r.Dim2+"/"+r.Dim3 == bestKey {
					kept = append(kept, r)
				}
			}
			if strings.Trim(bestKey, "/") != "" {
				res.Series = strings.Trim(bestKey, "/")
			}
			entries, without := computeSexGaps(kept)
			names, err := fetchCountryNames(ctx, c)
			if err == nil {
				for i := range entries {
					entries[i].Name = names[entries[i].Country]
				}
			}
			res.Countries = len(entries)
			n := top
			if n == 0 {
				n = 10
			}
			if len(entries) > n {
				entries = entries[:n]
			}
			res.Results = entries
			res.NoSexSplit = without
			table := make([]map[string]any, 0, len(entries))
			for _, e := range entries {
				table = append(table, map[string]any{"country": e.Country, "name": e.Name, "year": e.Year, "male": e.Male, "female": e.Female, "gap": e.Gap})
			}
			return emitRows(cmd.OutOrStdout(), flags, res, table, res.Results)
		},
	}
	cmd.Flags().IntVar(&since, "since", 0, "Only consider years from this one on (default: the last 12 years; -1 = all years, slower)")
	cmd.Flags().StringVar(&region, "region", "", "Limit to one WHO region: AFR, AMR, SEAR, EUR, EMR, WPR")
	cmd.Flags().IntVar(&top, "top", 0, "Show the N countries with the largest gap (default 10)")
	return cmd
}

// printJSONFilteredOrNote prints a result whose only content may be a note.
func printJSONFilteredOrNote(cmd *cobra.Command, flags *rootFlags, v sexGapResult) error {
	if wantsHumanTable(cmd.OutOrStdout(), flags) {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), v.Note)
		return err
	}
	return printJSONFiltered(cmd.OutOrStdout(), v, flags)
}
