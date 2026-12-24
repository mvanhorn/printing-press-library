// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: observed minus predicted water level.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/client"

	"github.com/spf13/cobra"
)

type surgePoint struct {
	T         string  `json:"t"`
	Observed  float64 `json:"observed"`
	Predicted float64 `json:"predicted"`
	Residual  float64 `json:"residual"`
}

type surgeSummary struct {
	Points         int     `json:"points"`
	ObservedRows   int     `json:"observed_rows"`
	PredictedRows  int     `json:"predicted_rows"`
	MaxResidual    float64 `json:"max_residual"`
	MaxResidualAt  string  `json:"max_residual_at"`
	MinResidual    float64 `json:"min_residual"`
	MinResidualAt  string  `json:"min_residual_at"`
	MeanResidual   float64 `json:"mean_residual"`
	LatestResidual float64 `json:"latest_residual"`
	LatestAt       string  `json:"latest_at"`
	MaxObserved    float64 `json:"max_observed"`
	MaxObservedAt  string  `json:"max_observed_at"`
}

type surgeResult struct {
	Station  string       `json:"station"`
	Begin    string       `json:"begin"`
	End      string       `json:"end"`
	Datum    string       `json:"datum"`
	Units    string       `json:"units"`
	TimeZone string       `json:"time_zone"`
	Summary  surgeSummary `json:"summary"`
	Series   []surgePoint `json:"series,omitempty"`
}

// joinSurge aligns observed and predicted rows on timestamp.
func joinSurge(observed, predicted []noaaRow) ([]surgePoint, surgeSummary) {
	pred := make(map[string]float64, len(predicted))
	for _, r := range predicted {
		if v, ok := parseValue(r.V); ok {
			pred[r.T] = v
		}
	}
	sum := surgeSummary{ObservedRows: len(observed), PredictedRows: len(predicted)}
	points := []surgePoint{}
	total := 0.0
	for _, r := range observed {
		o, ok := parseValue(r.V)
		if !ok {
			continue
		}
		p, ok := pred[r.T]
		if !ok {
			continue
		}
		res := round3(o - p)
		pt := surgePoint{T: r.T, Observed: o, Predicted: p, Residual: res}
		if len(points) == 0 || res > sum.MaxResidual {
			sum.MaxResidual, sum.MaxResidualAt = res, r.T
		}
		if len(points) == 0 || res < sum.MinResidual {
			sum.MinResidual, sum.MinResidualAt = res, r.T
		}
		if len(points) == 0 || o > sum.MaxObserved {
			sum.MaxObserved, sum.MaxObservedAt = o, r.T
		}
		total += res
		points = append(points, pt)
	}
	sum.Points = len(points)
	if len(points) > 0 {
		sum.MeanResidual = round3(total / float64(len(points)))
		last := points[len(points)-1]
		sum.LatestResidual, sum.LatestAt = last.Residual, last.T
	}
	return points, sum
}

func newNovelSurgeCmd(flags *rootFlags) *cobra.Command {
	var begin, end, datum, units, timeZone string
	var withSeries bool

	cmd := &cobra.Command{
		Use:   "surge <station>",
		Short: "Observed minus predicted water level over any date range, with peak residual and when it happened.",
		Long: strings.Trim(`
Fetch observed 6-minute water levels and 6-minute tide predictions for the same
station and range, align them on timestamp, and return the residual
(observed - predicted) summary: max, min, mean and latest residual and when
each happened. Pass --series to also include every aligned 6-minute point.
Ranges longer than NOAA's 31-day limit are split automatically.

Use this command for an observed-minus-predicted series over a date range. Do
NOT use it for a one-shot "right now" snapshot; use 'conditions' instead.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli surge 9414290 --begin 2024-01-01 --end 2024-02-15 --agent
  noaa-tides-pp-cli surge 8518750 --begin 20121028 --end 20121031 --series`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "station=9414290;--begin=2024-01-01;--end=2024-01-02",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("<station> is required (e.g. 9414290)")))
			}
			if err := checkStationID(args[0]); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if begin == "" || end == "" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--begin and --end are required")))
			}
			b, err := normalizeRangeDate(begin)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--begin: %w", err)))
			}
			e, err := normalizeRangeDate(end)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--end: %w", err)))
			}
			startT, _, _ := client.ParseDatagetterDate(b)
			endT, endDateOnly, _ := client.ParseDatagetterDate(e)
			if endDateOnly {
				endT = endT.Add(24*time.Hour - time.Minute)
			}
			if endT.Before(startT) {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--end %q is before --begin %q", end, begin)))
			}
			if err := checkDatum(datum); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkUnits(units); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkTimeZone(timeZone); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "surge")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			base := func(product string) map[string]string {
				p := noaaParams(product, args[0])
				p["begin_date"], p["end_date"] = b, e
				p["datum"], p["units"], p["time_zone"] = datum, units, timeZone
				return p
			}
			obs, _, err := fetchRows(ctx, c, base("water_level"))
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			pp := base("predictions")
			pp["interval"] = "6"
			pred, _, err := fetchRows(ctx, c, pp)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			series, sum := joinSurge(obs, pred)
			res := surgeResult{Station: args[0], Begin: displayRangeDate(b), End: displayRangeDate(e), Datum: datum, Units: units, TimeZone: timeZone, Summary: sum}
			if withSeries {
				res.Series = series
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "Station %s %s -> %s (%s, %s): %d matched points\n", sanitizeTerminal(args[0]), b, e, datum, timeZone, sum.Points)
				if sum.Points > 0 {
					fmt.Fprintf(w, "  max residual %+.3f at %s\n  min residual %+.3f at %s\n  mean %+.3f, latest %+.3f at %s\n", sum.MaxResidual, sanitizeTerminal(sum.MaxResidualAt), sum.MinResidual, sanitizeTerminal(sum.MinResidualAt), sum.MeanResidual, sum.LatestResidual, sanitizeTerminal(sum.LatestAt))
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().StringVar(&begin, "begin", "", "Start date: YYYY-MM-DD, YYYYMMDD or 'YYYYMMDD HH:MM'")
	cmd.Flags().StringVar(&end, "end", "", "End date (inclusive): YYYY-MM-DD, YYYYMMDD or 'YYYYMMDD HH:MM'")
	cmd.Flags().StringVar(&datum, "datum", "MLLW", "Vertical datum (MLLW, MHHW, MSL, NAVD, STND)")
	cmd.Flags().StringVar(&units, "units", "english", "english (feet) or metric (meters)")
	cmd.Flags().StringVar(&timeZone, "time-zone", "gmt", "gmt (default: avoids duplicate local timestamps at DST changes), lst or lst_ldt")
	cmd.Flags().BoolVar(&withSeries, "series", false, "Also return every aligned 6-minute point (observed, predicted, residual); default is the summary only")
	return cmd
}

// normalizeRangeDate accepts YYYY-MM-DD in addition to NOAA's formats and
// returns a NOAA begin/end string.
func normalizeRangeDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		s = strings.ReplaceAll(s, "-", "")
	}
	if _, _, err := client.ParseDatagetterDate(s); err != nil {
		return "", err
	}
	return s, nil
}

// displayRangeDate renders a compact yyyyMMdd date as YYYY-MM-DD for output.
func displayRangeDate(s string) string {
	if len(s) == 8 {
		return s[:4] + "-" + s[4:6] + "-" + s[6:]
	}
	return s
}
