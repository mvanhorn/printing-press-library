// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type benchmarkPeer struct {
	Kind    string   `json:"kind"`
	Code    string   `json:"code"`
	Year    int      `json:"year,omitempty"`
	Value   *float64 `json:"value"`
	Delta   *float64 `json:"country_minus_peer"`
	Display string   `json:"display,omitempty"`
}

type benchmarkResult struct {
	Indicator string          `json:"indicator"`
	Series    string          `json:"series"`
	Country   string          `json:"country"`
	Year      int             `json:"year,omitempty"`
	Value     *float64        `json:"value"`
	Display   string          `json:"display,omitempty"`
	Peers     []benchmarkPeer `json:"peers"`
	Note      string          `json:"note,omitempty"`
}

// buildBenchmark compares the country's latest row with same-year aggregates.
func buildBenchmark(country ghoFact, aggregates []ghoFact) []benchmarkPeer {
	peers := []benchmarkPeer{}
	for _, a := range aggregates {
		if a.TimeDim != country.TimeDim || a.NumericValue == nil {
			continue
		}
		kind := ""
		switch a.SpatialDimType {
		case "REGION":
			if a.SpatialDim != country.ParentLocationCode {
				continue
			}
			kind = "who_region"
		case "GLOBAL":
			kind = "global"
		case "WORLDBANKINCOMEGROUP":
			kind = "income_group"
		default:
			continue
		}
		v := *a.NumericValue
		d := round2(*country.NumericValue - v)
		peers = append(peers, benchmarkPeer{Kind: kind, Code: a.SpatialDim, Year: a.TimeDim, Value: &v, Delta: &d, Display: a.Value})
	}
	order := map[string]int{"who_region": 0, "global": 1, "income_group": 2}
	sort.SliceStable(peers, func(i, j int) bool {
		if order[peers[i].Kind] != order[peers[j].Kind] {
			return order[peers[i].Kind] < order[peers[j].Kind]
		}
		return peers[i].Code < peers[j].Code
	})
	return peers
}

func newNovelBenchmarkCmd(flags *rootFlags) *cobra.Command {
	var country, sex string

	cmd := &cobra.Command{
		Use:   "benchmark <indicator>",
		Short: "Compare a country's latest value with its WHO region, the global figure and every World Bank income group for the same year.",
		Long: strings.Trim(`
Place one country against WHO's own aggregate rows for the same year: its WHO
region, the global figure, and each World Bank income group (the GHO API does
not say which income group a country belongs to, so all are listed). Deltas
are country minus peer.

Use this command to place one country against its WHO region, the World Bank income groups and global figures.
Do NOT use this command to order all countries; use 'rank' instead.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli benchmark WHOSIS_000001 --country BRA
  who-gho-pp-cli benchmark MDG_0000000007 --country "Nigeria" --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--country=BRA",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "benchmark")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. benchmark WHOSIS_000001 --country BRA"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			if strings.TrimSpace(country) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--country is required (ISO3 code or WHO name)"))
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
			resolved, err := resolveCountries(ctx, c, []string{country})
			if err != nil {
				return err
			}
			iso := resolved[0]
			filter := "(SpatialDim eq " + odataQuote(iso) + " or SpatialDimType eq 'REGION' or SpatialDimType eq 'GLOBAL' or SpatialDimType eq 'WORLDBANKINCOMEGROUP')"
			rows, err := fetchFacts(ctx, c, code, filter, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if err := checkSexFilter(rows, sexCode, code); err != nil {
				return err
			}
			rows, sel := selectSeries(rows, sexCode)
			countryRows := []ghoFact{}
			aggregates := []ghoFact{}
			for _, r := range rows {
				if r.SpatialDim == iso && r.SpatialDimType == "COUNTRY" {
					countryRows = append(countryRows, r)
				} else if r.SpatialDimType != "COUNTRY" {
					aggregates = append(aggregates, r)
				}
			}
			latest, ok := latestPerSpatial(countryRows)[iso]
			if !ok {
				empty := benchmarkResult{
					Indicator: code, Series: sel.Series, Country: iso, Peers: []benchmarkPeer{},
					Note: fmt.Sprintf("no numeric %s data for %s in series %s; check coverage with: who-gho-pp-cli describe %s --country %s", code, iso, sel.Series, code, iso),
				}
				if wantsHumanTable(cmd.OutOrStdout(), flags) {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), empty.Note)
					return err
				}
				return printJSONFiltered(cmd.OutOrStdout(), empty, flags)
			}
			res := benchmarkResult{
				Indicator: code, Series: sel.Series, Country: iso, Year: latest.TimeDim,
				Value: latest.NumericValue, Display: latest.Value, Peers: buildBenchmark(latest, aggregates),
			}
			if len(res.Peers) == 0 {
				res.Note = fmt.Sprintf("no aggregate rows published for %d in this series", latest.TimeDim)
			}
			table := []map[string]any{{"kind": "country", "code": iso, "year": res.Year, "value": floatOrNil(res.Value), "delta": nil}}
			for _, p := range res.Peers {
				table = append(table, map[string]any{"kind": p.Kind, "code": p.Code, "year": p.Year, "value": floatOrNil(p.Value), "delta": floatOrNil(p.Delta)})
			}
			export := append([]benchmarkPeer{{Kind: "country", Code: iso, Year: res.Year, Value: res.Value, Display: res.Display}}, res.Peers...)
			return emitRows(cmd.OutOrStdout(), flags, res, table, export)
		},
	}
	cmd.Flags().StringVar(&country, "country", "", "Country to benchmark: ISO3 code or WHO name (required)")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex series: both, male or female (default both when available)")
	return cmd
}
