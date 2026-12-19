// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.AddCommand(newFactsCmd(flags))
	})
}

// factRow is the trimmed shape facts returns.
type factRow struct {
	SpatialType string   `json:"spatial_type"`
	Spatial     string   `json:"spatial"`
	Region      string   `json:"region,omitempty"`
	Year        int      `json:"year"`
	Dim1        string   `json:"dim1,omitempty"`
	Dim2        string   `json:"dim2,omitempty"`
	Dim3        string   `json:"dim3,omitempty"`
	Value       string   `json:"value"`
	Numeric     *float64 `json:"numeric_value"`
	Low         *float64 `json:"low,omitempty"`
	High        *float64 `json:"high,omitempty"`
}

func newFactsCmd(flags *rootFlags) *cobra.Command {
	var country, region, spatialType, sex, dim1, dim2, dim3 string
	var year, from, to, limit int

	cmd := &cobra.Command{
		Use:   "facts <indicator>",
		Short: "Indicator data with friendly country, region, year and sex filters",
		Long: strings.Trim(`
Fetch one indicator's fact rows using friendly filters that compile to OData.
Country accepts ISO3 codes or WHO country names (comma-separated); region
limits to countries whose WHO region matches; --spatial-type selects
aggregate rows such as REGION, WORLDBANKINCOMEGROUP or GLOBAL.

Use this command for filtered raw rows. Use 'rank', 'compare' or 'country'
for reduced answers, and 'data' for raw OData query options.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli facts WHOSIS_000001 --country USA,JPN --from 2015 --sex both
  who-gho-pp-cli facts WHOSIS_000001 --spatial-type REGION --year 2021
  who-gho-pp-cli facts MDG_0000000007 --region EUR --year 2020 --csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--country=USA;--from=2018",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "facts")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. facts WHOSIS_000001"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			sexCode, err := normalizeSex(sex)
			if err != nil {
				return usageErr(err)
			}
			regionCode, err := normalizeRegion(region)
			if err != nil {
				return usageErr(err)
			}
			if year != 0 && (from != 0 || to != 0) {
				return usageErr(fmt.Errorf("use either --year or --from/--to, not both"))
			}
			if from != 0 && to != 0 && from > to {
				return usageErr(fmt.Errorf("--from %d is after --to %d", from, to))
			}
			if limit < 0 || limit > ghoMaxTop {
				return usageErr(fmt.Errorf("--limit must be between 0 and %d (the API maximum); use 0 for all rows", ghoMaxTop))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if err := probeSexFilter(ctx, c, code, sexCode); err != nil {
				var ue *cliError
				if errors.As(err, &ue) {
					return err
				}
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			clauses := []string{}
			if country != "" {
				codes, err := resolveCountries(ctx, c, splitList(country))
				if err != nil {
					return err
				}
				clauses = append(clauses, odataAnyEq("SpatialDim", codes))
			}
			if regionCode != "" {
				clauses = append(clauses, "ParentLocationCode eq "+odataQuote(regionCode))
			}
			if spatialType != "" {
				clauses = append(clauses, "SpatialDimType eq "+odataQuote(strings.ToUpper(spatialType)))
			}
			if year != 0 {
				clauses = append(clauses, "TimeDim eq "+strconv.Itoa(year))
			}
			if from != 0 {
				clauses = append(clauses, "TimeDim ge "+strconv.Itoa(from))
			}
			if to != 0 {
				clauses = append(clauses, "TimeDim le "+strconv.Itoa(to))
			}
			if sexCode != "" {
				clauses = append(clauses, "Dim1 eq "+odataQuote(sexCode))
			}
			for _, d := range []struct{ field, val string }{{"Dim1", dim1}, {"Dim2", dim2}, {"Dim3", dim3}} {
				if d.val != "" {
					clauses = append(clauses, d.field+" eq "+odataQuote(d.val))
				}
			}
			rows, err := fetchFacts(ctx, c, code, odataAnd(clauses...), limit)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if limit > 0 && len(rows) == limit {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: returned exactly --limit %d rows; results may be truncated (use --limit 0 for all rows)\n", limit)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].SpatialDim != rows[j].SpatialDim {
					return rows[i].SpatialDim < rows[j].SpatialDim
				}
				if rows[i].TimeDim != rows[j].TimeDim {
					return rows[i].TimeDim < rows[j].TimeDim
				}
				return rows[i].seriesKey() < rows[j].seriesKey()
			})
			out := make([]factRow, 0, len(rows))
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				out = append(out, factRow{
					SpatialType: r.SpatialDimType, Spatial: r.SpatialDim, Region: r.ParentLocationCode,
					Year: r.TimeDim, Dim1: r.Dim1, Dim2: r.Dim2, Dim3: r.Dim3,
					Value: r.Value, Numeric: r.NumericValue, Low: r.Low, High: r.High,
				})
				table = append(table, map[string]any{
					"spatial": r.SpatialDim, "year": r.TimeDim, "series": r.seriesKey(), "value": r.Value,
				})
			}
			return emitRows(cmd.OutOrStdout(), flags, out, table, out)
		},
	}
	cmd.Flags().StringVar(&country, "country", "", "Countries as ISO3 codes or WHO names, comma-separated (e.g. USA,JPN or \"Japan\")")
	cmd.Flags().StringVar(&region, "region", "", "WHO region code of the countries to include: AFR, AMR, SEAR, EUR, EMR, WPR")
	cmd.Flags().StringVar(&spatialType, "spatial-type", "", "Row geography type: COUNTRY, REGION, WORLDBANKINCOMEGROUP, GLOBAL")
	cmd.Flags().IntVar(&year, "year", 0, "Single year to return (e.g. 2021)")
	cmd.Flags().IntVar(&from, "from", 0, "First year of a range (inclusive)")
	cmd.Flags().IntVar(&to, "to", 0, "Last year of a range (inclusive)")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex filter: both, male or female (only for sex-disaggregated indicators)")
	cmd.Flags().StringVar(&dim1, "dim1", "", "Exact Dim1 code to match (see 'describe' for values)")
	cmd.Flags().StringVar(&dim2, "dim2", "", "Exact Dim2 code to match, e.g. AGEGROUP_YEARS15-19")
	cmd.Flags().StringVar(&dim3, "dim3", "", "Exact Dim3 code to match")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum rows to fetch, 1-1000 (0 = all rows)")
	return cmd
}
