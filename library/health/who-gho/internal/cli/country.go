// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// defaultProfileIndicators is the snapshot used when --indicators is omitted:
// life expectancy, healthy life expectancy, under-five mortality, maternal mortality.
var defaultProfileIndicators = []string{"WHOSIS_000001", "WHOSIS_000002", "MDG_0000000007", "MDG_0000000026"}

type profileEntry struct {
	Indicator string   `json:"indicator"`
	Name      string   `json:"name,omitempty"`
	Series    string   `json:"series,omitempty"`
	Year      int      `json:"year,omitempty"`
	Value     *float64 `json:"value"`
	Low       *float64 `json:"low,omitempty"`
	High      *float64 `json:"high,omitempty"`
	Display   string   `json:"display,omitempty"`
	Note      string   `json:"note,omitempty"`
}

type fetchFailure struct {
	Indicator string `json:"indicator"`
	Error     string `json:"error"`
}

type profileResult struct {
	Country       string         `json:"country"`
	Name          string         `json:"name,omitempty"`
	Region        string         `json:"region,omitempty"`
	Indicators    []profileEntry `json:"indicators"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelCountryCmd(flags *rootFlags) *cobra.Command {
	var indicators, sex string

	cmd := &cobra.Command{
		Use:   "country <country>",
		Short: "See one country's latest value, year and uncertainty interval across several indicators at once.",
		Long: strings.Trim(`
Build a health snapshot for one country: for each indicator, the latest year
with data, its value and the Low/High uncertainty interval. Without
--indicators it reports life expectancy, healthy life expectancy, under-five
mortality and maternal mortality.

Use this command for one country across several indicators.
Do NOT use this command to compare several countries; use 'compare' instead.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli country KEN
  who-gho-pp-cli country "Brazil" --indicators WHOSIS_000001,MDG_0000000007 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "country=KEN;--indicators=WHOSIS_000001,MDG_0000000007",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "country")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("country is required: an ISO3 code (KEN) or WHO name (\"Kenya\")"))
			}
			codes := splitList(indicators)
			if len(codes) == 0 {
				codes = defaultProfileIndicators
			}
			for _, code := range codes {
				if err := validateIndicatorCode(code); err != nil {
					return usageErr(err)
				}
			}
			sexCode, err := normalizeSex(sex)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			resolved, err := resolveCountries(ctx, c, []string{strings.Join(args, " ")})
			if err != nil {
				return err
			}
			iso := resolved[0]
			res := profileResult{Country: iso, Indicators: []profileEntry{}}
			if names, err := fetchCountryNames(ctx, c); err == nil {
				res.Name = names[iso]
			}
			indNames, err := fetchIndicatorNames(ctx, c, codes)
			if err != nil {
				indNames = map[string]string{}
			}
			for _, code := range codes {
				rows, err := fetchFacts(ctx, c, code, "SpatialDim eq "+odataQuote(iso), 0)
				if err != nil {
					res.FetchFailures = append(res.FetchFailures, fetchFailure{Indicator: code, Error: err.Error()})
					continue
				}
				if checkSexFilter(rows, sexCode, code) != nil {
					rows, sel := selectSeries(rows, "")
					entry := profileEntry{Indicator: code, Name: indNames[code], Series: sel.Series}
					fillProfileEntry(&entry, rows, iso, &res)
					entry.Note = strings.TrimPrefix(entry.Note+"; not disaggregated by sex, --sex ignored", "; ")
					res.Indicators = append(res.Indicators, entry)
					continue
				}
				rows, sel := selectSeries(rows, sexCode)
				entry := profileEntry{Indicator: code, Name: indNames[code], Series: sel.Series}
				fillProfileEntry(&entry, rows, iso, &res)
				res.Indicators = append(res.Indicators, entry)
			}
			if len(res.FetchFailures) > 0 {
				fmt.Fprintf(os.Stderr, "warning: %d of %d indicator fetches failed; see fetch_failures\n", len(res.FetchFailures), len(codes))
			}
			if len(res.FetchFailures) == len(codes) {
				return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("all %d indicator fetches failed for %s: %s", len(codes), iso, res.FetchFailures[0].Error), flags)
			}
			table := make([]map[string]any, 0, len(res.Indicators))
			for _, e := range res.Indicators {
				table = append(table, map[string]any{"indicator": e.Indicator, "name": e.Name, "year": e.Year, "value": e.Display, "note": e.Note})
			}
			return emitRows(cmd.OutOrStdout(), flags, res, table, res.Indicators)
		},
	}
	cmd.Flags().StringVar(&indicators, "indicators", "", "Indicator codes, comma-separated (default: life expectancy, HALE, under-five and maternal mortality)")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex series: both, male or female (default both when available)")
	return cmd
}

// fillProfileEntry sets the latest value for iso, or a no-data note.
func fillProfileEntry(entry *profileEntry, rows []ghoFact, iso string, res *profileResult) {
	latest, ok := latestPerSpatial(rows)[iso]
	if !ok {
		entry.Note = "no numeric data for this country"
		return
	}
	entry.Year, entry.Value, entry.Low, entry.High, entry.Display = latest.TimeDim, latest.NumericValue, latest.Low, latest.High, latest.Value
	if res.Region == "" {
		res.Region = latest.ParentLocationCode
	}
}
