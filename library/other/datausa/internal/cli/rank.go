// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type rankRow struct {
	Rank     int      `json:"rank"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Value    float64  `json:"value"`
	TopCoded bool     `json:"top_coded,omitempty"`
	Filter   *float64 `json:"filter_value,omitempty"`
}

type rankView struct {
	Measure        string    `json:"measure"`
	Level          string    `json:"level"`
	Within         *placeRef `json:"within,omitempty"`
	Year           int       `json:"year"`
	Order          string    `json:"order"`
	MinFilter      string    `json:"min_filter,omitempty"`
	RowsConsidered int       `json:"rows_considered"`
	TopCodedRows   int       `json:"top_coded_rows,omitempty"`
	Note           string    `json:"note,omitempty"`
	Rows           []rankRow `json:"rows"`
	Cube           string    `json:"cube"`
}

type thresholdFilter struct {
	Measure headlineMeasure
	Op      string
	Value   float64
}

func parseThreshold(s string) (thresholdFilter, error) {
	for _, op := range []string{">=", "<=", ">", "<"} {
		if i := strings.Index(s, op); i > 0 {
			m, err := lookupHeadline(s[:i])
			if err != nil {
				return thresholdFilter{}, err
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(s[i+len(op):]), 64)
			if err != nil {
				return thresholdFilter{}, fmt.Errorf("--min %q: value after %s must be a number", s, op)
			}
			return thresholdFilter{Measure: m, Op: op, Value: v}, nil
		}
	}
	return thresholdFilter{}, fmt.Errorf("--min %q must look like <measure>><number>, e.g. income>60000", s)
}

func (t thresholdFilter) keep(v float64) bool {
	switch t.Op {
	case ">=":
		return v >= t.Value
	case "<=":
		return v <= t.Value
	case ">":
		return v > t.Value
	default:
		return v < t.Value
	}
}

func newNovelRankCmd(flags *rootFlags) *cobra.Command {
	var flagMeasure string
	var flagLevel string
	var flagWithin string
	var flagTop int
	var flagMin string
	var flagOrder string

	cmd := &cobra.Command{
		Use:   "rank",
		Short: "Rank the counties or places inside a state by a headline measure",
		Long: strings.Trim(`
Rank geographies (counties, places, congressional districts or states) by a
headline measure for the latest ACS 5-year year, optionally only those inside
one state, and optionally keep only rows that pass a threshold on a second
measure from another cube (joined on geo ID).

Use this command to rank or screen many geographies by a measure. Do NOT use it for arbitrary custom cube queries; use 'data' instead.`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli rank --measure population --level county --within Texas --top 10 --agent
  datausa-pp-cli rank --measure income --level place --within Washington --top 5
  datausa-pp-cli rank --measure property-value --level county --within California --min "income>100000" --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := lookupHeadline(flagMeasure)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			level, err := lookupGeoLevel(flagLevel)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			if flagTop < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--top must be at least 1")))
			}
			order := strings.ToLower(flagOrder)
			if order != "desc" && order != "asc" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--order must be desc or asc")))
			}
			var filter *thresholdFilter
			if strings.TrimSpace(flagMin) != "" {
				f, err := parseThreshold(flagMin)
				if err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(err))
				}
				filter = &f
			}
			if filter != nil && flagWithin == "" && level.Name != "State" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--min needs --within <state> at --level %s to keep the scan bounded", strings.ToLower(level.Name))))
			}
			if flagWithin != "" && level.StateCut == "" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--within works with --level place, county or congressional-district, not %s", level.Name)))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rank")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			view := rankView{Measure: m.Key, Level: level.Name, Order: order, MinFilter: flagMin, Cube: m.Cube, Rows: []rankRow{}}
			cut := ""
			if flagWithin != "" {
				st, err := resolvePlace(ctx, c, flagWithin, "state")
				if err != nil {
					return err
				}
				view.Within = &st
				cut = level.StateCut + ":" + st.ID
			}
			params := map[string]string{
				"cube":       m.Cube,
				"drilldowns": level.Name + ",Year",
				"measures":   m.Measure,
				"time":       "Year.latest",
				"sort":       m.Measure + "." + order,
			}
			if cut != "" {
				params["include"] = cut
			}
			// A server-side limit would cut ties at the ACS top-code arbitrarily,
			// so top-coded measures fetch the whole bounded cut and sort locally.
			bounded := cut != "" || level.Name == "State"
			if filter == nil && !(m.TopCode > 0 && bounded) {
				params["limit"] = strconv.Itoa(flagTop)
			}
			resp, err := queryData(ctx, c, params)
			if err != nil {
				return err
			}
			var filterVals map[string]float64
			if filter != nil {
				fp := map[string]string{
					"cube":       filter.Measure.Cube,
					"drilldowns": level.Name,
					"measures":   filter.Measure.Measure,
					"time":       "Year.latest",
				}
				if len(resp.Data) > 0 {
					if y := intOf(resp.Data[0]["Year"]); y > 0 {
						fp["time"] = "Year.eq." + strconv.Itoa(y)
					}
				}
				if cut != "" {
					fp["include"] = cut
				}
				fresp, err := queryData(ctx, c, fp)
				if err != nil {
					return fmt.Errorf("fetching --min measure %s: %w", filter.Measure.Key, err)
				}
				filterVals = map[string]float64{}
				for _, row := range fresp.Data {
					if v, ok := numberOf(row[filter.Measure.Measure]); ok {
						filterVals[fmt.Sprint(row[level.Name+" ID"])] = v
					}
				}
			}
			var rows []rankRow
			for _, row := range resp.Data {
				v, ok := numberOf(row[m.Measure])
				if !ok {
					continue
				}
				view.RowsConsidered++
				if view.Year == 0 {
					view.Year = intOf(row["Year"])
				}
				r := rankRow{ID: fmt.Sprint(row[level.Name+" ID"]), Name: fmt.Sprint(row[level.Name]), Value: round(v, 4)}
				if m.TopCode > 0 && v >= m.TopCode {
					r.TopCoded = true
					view.TopCodedRows++
				}
				if filter != nil {
					fv, ok := filterVals[r.ID]
					if !ok || !filter.keep(fv) {
						continue
					}
					fvr := round(fv, 4)
					r.Filter = &fvr
				}
				rows = append(rows, r)
			}
			// Ties (common at the ACS top-code, e.g. 250001) break by name so
			// output is deterministic.
			sort.SliceStable(rows, func(a, b int) bool {
				if rows[a].Value != rows[b].Value {
					if order == "asc" {
						return rows[a].Value < rows[b].Value
					}
					return rows[a].Value > rows[b].Value
				}
				return rows[a].Name < rows[b].Name
			})
			if len(rows) > flagTop {
				rows = rows[:flagTop]
			}
			for i := range rows {
				rows[i].Rank = i + 1
			}
			if rows != nil {
				view.Rows = rows
			}
			// With a server-side limit, Tesseract ranks the whole cut and
			// returns only the top rows; report the full cut size from its
			// page block so --top 10 does not read as "10 rows compared".
			if filter == nil && resp.Page != nil && resp.Page.Total > view.RowsConsidered {
				view.RowsConsidered = resp.Page.Total
			}
			if view.TopCodedRows > 0 {
				view.Note = fmt.Sprintf("%d values sit at the ACS top-code (%s+); they are capped, not exact, and ties are ordered by name", view.TopCodedRows, formatNumber(m.TopCode-1))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				t := [][]string{}
				for _, r := range view.Rows {
					line := []string{strconv.Itoa(r.Rank), r.Name, formatNumber(r.Value)}
					if r.Filter != nil {
						line = append(line, formatNumber(*r.Filter))
					}
					t = append(t, line)
				}
				headers := []string{"RANK", strings.ToUpper(level.Name), strings.ToUpper(m.Key)}
				if filter != nil {
					headers = append(headers, strings.ToUpper(filter.Measure.Key))
				}
				if err := flags.printTable(cmd, headers, t); err != nil {
					return err
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), terminalText(cmd.ErrOrStderr(), view.Note))
				}
				return nil
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&flagMeasure, "measure", "population", "Measure to rank by: population, median_household_income, median_property_value or wage_gini")
	cmd.Flags().StringVar(&flagLevel, "level", "county", "Geography level to rank: county, place, congressional-district or state")
	cmd.Flags().StringVar(&flagWithin, "within", "", "Only rank geographies inside this state (name or GEOID, e.g. Texas or 04000US48)")
	cmd.Flags().IntVar(&flagTop, "top", 10, "Number of rows to return")
	cmd.Flags().StringVar(&flagMin, "min", "", "Keep only rows passing a threshold on another measure, e.g. income>60000 or population>=100000")
	cmd.Flags().StringVar(&flagOrder, "order", "desc", "Sort order: desc (largest first) or asc")
	return cmd
}
