// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: windows when predicted water is below/above a height.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type tideWindow struct {
	Start       string  `json:"start"`
	End         string  `json:"end"`
	DurationMin int     `json:"duration_minutes"`
	Extreme     float64 `json:"extreme"`
	ExtremeAt   string  `json:"extreme_at"`
	OpenStart   bool    `json:"open_start,omitempty"`
	OpenEnd     bool    `json:"open_end,omitempty"`
}

type tideWindowResult struct {
	Station   string       `json:"station"`
	Condition string       `json:"condition"`
	Threshold float64      `json:"threshold"`
	Datum     string       `json:"datum"`
	Units     string       `json:"units"`
	TimeZone  string       `json:"time_zone"`
	Begin     string       `json:"begin"`
	Days      int          `json:"days"`
	Samples   int          `json:"samples"`
	Windows   []tideWindow `json:"windows"`
}

// computeThresholdWindows finds contiguous intervals where the series is
// below (or above) threshold, interpolating crossing times between samples.
func computeThresholdWindows(rows []noaaRow, threshold float64, below bool) []tideWindow {
	in := func(v float64) bool {
		if below {
			return v < threshold
		}
		return v > threshold
	}
	better := func(a, b float64) bool {
		if below {
			return a < b
		}
		return a > b
	}
	type pt struct {
		t time.Time
		v float64
	}
	pts := make([]pt, 0, len(rows))
	for _, r := range rows {
		t, err := parseNoaaTime(r.T)
		v, ok := parseValue(r.V)
		if err != nil || !ok {
			continue
		}
		pts = append(pts, pt{t, v})
	}
	windows := []tideWindow{}
	var cur *tideWindow
	var startT time.Time
	for i, p := range pts {
		if in(p.v) {
			if cur == nil {
				cur = &tideWindow{Extreme: p.v, ExtremeAt: p.t.Format(noaaTimeLayout)}
				if i == 0 {
					startT = p.t
					cur.OpenStart = true
				} else {
					startT = crossing(pts[i-1].t, pts[i-1].v, p.t, p.v, threshold)
				}
			}
			if better(p.v, cur.Extreme) {
				cur.Extreme = p.v
				cur.ExtremeAt = p.t.Format(noaaTimeLayout)
			}
			continue
		}
		if cur != nil {
			endT := crossing(pts[i-1].t, pts[i-1].v, p.t, p.v, threshold)
			cur.Start = startT.Format(noaaTimeLayout)
			cur.End = endT.Format(noaaTimeLayout)
			cur.DurationMin = int(endT.Sub(startT).Minutes())
			cur.Extreme = round3(cur.Extreme)
			windows = append(windows, *cur)
			cur = nil
		}
	}
	if cur != nil && len(pts) > 0 {
		endT := pts[len(pts)-1].t
		cur.Start = startT.Format(noaaTimeLayout)
		cur.End = endT.Format(noaaTimeLayout)
		cur.DurationMin = int(endT.Sub(startT).Minutes())
		cur.Extreme = round3(cur.Extreme)
		cur.OpenEnd = true
		windows = append(windows, *cur)
	}
	return windows
}

func newNovelTidesWindowCmd(flags *rootFlags) *cobra.Command {
	var below, above float64
	var begin, datum, units, timeZone string
	var days int

	cmd := &cobra.Command{
		Use:   "window <station>",
		Short: "List the time windows when predicted water is below (or above) a height, with start, end, duration and extreme.",
		Long: strings.Trim(`
Fetch 6-minute tide predictions for a station and return every contiguous
window where the predicted level is below --below (or above --above), with
interpolated start and end times, duration, and the lowest (or highest) value.

Use this command to find time intervals when predicted water is below/above a
height. Do NOT use it for the next high/low at a place; use 'tides near' instead.

Subordinate stations only publish high/low predictions; for those, pick the
reference station shown by 'stations tidepredoffsets <id>'.

--begin today/tomorrow use this machine's calendar date. Durations are
computed on station clock times, so a window that spans a daylight-saving
change can be off by an hour; pass --time-zone gmt to avoid that.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli tides window 9415020 --below 0 --days 7 --agent
  noaa-tides-pp-cli tides window 9414290 --above 6.5 --begin 2025-01-01 --days 14`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "station=9414290;--below=1;--days=2",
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
			hasBelow, hasAbove := cmd.Flags().Changed("below"), cmd.Flags().Changed("above")
			if hasBelow == hasAbove {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("set exactly one of --below or --above")))
			}
			if days < 1 || days > 366 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--days must be between 1 and 366")))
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
			start, err := resolveStartDate(begin, time.Now())
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			threshold := below
			if hasAbove {
				threshold = above
			}
			if math.IsNaN(threshold) || math.IsInf(threshold, 0) {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("threshold must be a finite number")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tides window")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			b, e := dayRange(start, days)
			params := noaaParams("predictions", args[0])
			params["begin_date"], params["end_date"] = b, e
			params["interval"] = "6"
			params["datum"], params["units"], params["time_zone"] = datum, units, timeZone
			rows, _, err := fetchRows(ctx, c, params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			cond := "below"
			if hasAbove {
				cond = "above"
			}
			res := tideWindowResult{
				Station: args[0], Condition: cond, Threshold: threshold, Datum: datum, Units: units,
				TimeZone: timeZone, Begin: start.Format("2006-01-02"), Days: days, Samples: len(rows),
				Windows: computeThresholdWindows(rows, threshold, !hasAbove),
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "Station %s: %d window(s) %s %.2f (%s, %s)\n", sanitizeTerminal(args[0]), len(res.Windows), cond, threshold, datum, timeZone)
				for _, win := range res.Windows {
					fmt.Fprintf(w, "  %s -> %s  %3dh%02dm  extreme %.2f at %s\n", win.Start, win.End, win.DurationMin/60, win.DurationMin%60, win.Extreme, win.ExtremeAt)
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().Float64Var(&below, "below", 0, "Report windows where predicted water is below this height")
	cmd.Flags().Float64Var(&above, "above", 0, "Report windows where predicted water is above this height")
	cmd.Flags().StringVar(&begin, "begin", "today", "First day: today, tomorrow, YYYY-MM-DD or YYYYMMDD")
	cmd.Flags().IntVar(&days, "days", 7, "Number of days to scan (1-366)")
	cmd.Flags().StringVar(&datum, "datum", "MLLW", "Vertical datum for the threshold (MLLW, MHHW, MSL, NAVD, STND)")
	cmd.Flags().StringVar(&units, "units", "english", "english (feet) or metric (meters)")
	cmd.Flags().StringVar(&timeZone, "time-zone", "lst_ldt", "gmt, lst or lst_ldt (local standard/daylight)")
	return cmd
}
