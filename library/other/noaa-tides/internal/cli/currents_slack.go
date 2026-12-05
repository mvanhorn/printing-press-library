// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: slack-water windows from current predictions.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type slackWindow struct {
	Start       string  `json:"start"`
	End         string  `json:"end"`
	DurationMin int     `json:"duration_minutes"`
	Next        string  `json:"next,omitempty"`
	NextPeak    float64 `json:"next_peak,omitempty"`
	NextPeakAt  string  `json:"next_peak_at,omitempty"`
	Event       bool    `json:"event_only,omitempty"`
}

type slackResult struct {
	Station  string        `json:"station"`
	MaxSpeed float64       `json:"max_speed"`
	Units    string        `json:"units"`
	TimeZone string        `json:"time_zone"`
	Begin    string        `json:"begin"`
	Days     int           `json:"days"`
	Method   string        `json:"method"`
	Samples  int           `json:"samples"`
	Windows  []slackWindow `json:"windows"`
	Note     string        `json:"note,omitempty"`
}

// computeSlackWindows finds intervals where |Velocity_Major| <= maxSpeed,
// including sign changes between two samples that both exceed maxSpeed, and
// labels the flood (positive) or ebb (negative) phase that follows each one.
func computeSlackWindows(rows []currentRow, maxSpeed float64) []slackWindow {
	type pt struct {
		t time.Time
		v float64
	}
	pts := make([]pt, 0, len(rows))
	for _, r := range rows {
		t, err := parseNoaaTime(r.Time)
		if err != nil {
			continue
		}
		pts = append(pts, pt{t, r.velocityValue})
	}
	windows := []slackWindow{}
	i := 0
	// nextPeak scans the phase that starts at from and stops at the next slow
	// sample or the next sign change, so the reported peak always belongs to
	// the flood or ebb the window says comes next.
	nextPeak := func(from int) (float64, time.Time) {
		peak, peakAt := 0.0, pts[from].t
		positive := pts[from].v > 0
		for k := from; k < len(pts) && math.Abs(pts[k].v) > maxSpeed && (pts[k].v > 0) == positive; k++ {
			if math.Abs(pts[k].v) > math.Abs(peak) {
				peak, peakAt = pts[k].v, pts[k].t
			}
		}
		return peak, peakAt
	}
	for i < len(pts) {
		if math.Abs(pts[i].v) > maxSpeed {
			// Consecutive samples can both exceed maxSpeed yet straddle
			// zero: the current passed through the slack band between
			// them. Interpolate that short window instead of dropping it.
			if i+1 < len(pts) && math.Abs(pts[i+1].v) > maxSpeed && (pts[i].v > 0) != (pts[i+1].v > 0) {
				a, b := pts[i], pts[i+1]
				startT := crossing(a.t, a.v, b.t, b.v, math.Copysign(maxSpeed, a.v))
				endT := crossing(a.t, a.v, b.t, b.v, math.Copysign(maxSpeed, b.v))
				win := slackWindow{Start: startT.Format(noaaTimeLayout), End: endT.Format(noaaTimeLayout), DurationMin: int(endT.Sub(startT).Minutes())}
				win.Next = "flood"
				if b.v < 0 {
					win.Next = "ebb"
				}
				peak, peakAt := nextPeak(i + 1)
				win.NextPeak = round2(peak)
				win.NextPeakAt = peakAt.Format(noaaTimeLayout)
				windows = append(windows, win)
			}
			i++
			continue
		}
		startT := pts[i].t
		if i > 0 {
			prev := pts[i-1]
			edge := maxSpeed
			if prev.v < 0 {
				edge = -maxSpeed
			}
			startT = crossing(prev.t, prev.v, pts[i].t, pts[i].v, edge)
		}
		j := i
		for j+1 < len(pts) && math.Abs(pts[j+1].v) <= maxSpeed {
			j++
		}
		win := slackWindow{Start: startT.Format(noaaTimeLayout)}
		endT := pts[j].t
		if j+1 < len(pts) {
			nxt := pts[j+1]
			edge := maxSpeed
			if nxt.v < 0 {
				edge = -maxSpeed
			}
			endT = crossing(pts[j].t, pts[j].v, nxt.t, nxt.v, edge)
			win.Next = "flood"
			if nxt.v < 0 {
				win.Next = "ebb"
			}
			peak, peakAt := nextPeak(j + 1)
			win.NextPeak = round2(peak)
			win.NextPeakAt = peakAt.Format(noaaTimeLayout)
		}
		win.End = endT.Format(noaaTimeLayout)
		win.DurationMin = int(endT.Sub(startT).Minutes())
		windows = append(windows, win)
		i = j + 1
	}
	return windows
}

// slackEvents converts max_slack event rows (subordinate stations) into
// zero-width slack entries labeled with the following phase.
func slackEvents(rows []currentRow) []slackWindow {
	out := []slackWindow{}
	for i, r := range rows {
		if !strings.EqualFold(r.Type, "slack") {
			continue
		}
		w := slackWindow{Start: r.Time, End: r.Time, Event: true}
		for k := i + 1; k < len(rows); k++ {
			if t := strings.ToLower(rows[k].Type); t == "flood" || t == "ebb" {
				w.Next = t
				w.NextPeak = round2(rows[k].velocityValue)
				w.NextPeakAt = rows[k].Time
				break
			}
		}
		out = append(out, w)
	}
	return out
}

func newNovelCurrentsSlackCmd(flags *rootFlags) *cobra.Command {
	var maxSpeed float64
	var begin, units, timeZone string
	var days, bin int

	cmd := &cobra.Command{
		Use:   "slack <station>",
		Short: "Find slack-water windows at a current station and what flood or ebb follows.",
		Long: strings.Trim(`
Fetch 6-minute tidal current predictions for a current station and return each
window where the predicted speed stays at or under --max-speed, with
interpolated start and end, duration, and the flood or ebb that follows with
its peak speed (knots, or cm/s with --units metric; flood positive, ebb negative).

Subordinate current stations only publish max/slack events; for those the
command returns the slack instants (event_only=true).

--begin today/tomorrow use this machine's calendar date. Durations are
computed on station clock times, so a window that spans a daylight-saving
change can be off by an hour; pass --time-zone gmt to avoid that.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli currents slack SFB1201 --max-speed 0.5 --days 3 --agent
  noaa-tides-pp-cli currents slack ACT0091 --begin 2025-01-01 --days 2`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "station=SFB1201;--max-speed=0.5;--days=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("<station> is required (e.g. SFB1201)")))
			}
			if err := checkStationID(args[0]); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if maxSpeed <= 0 || math.IsNaN(maxSpeed) || math.IsInf(maxSpeed, 0) {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--max-speed must be greater than 0")))
			}
			if days < 1 || days > 31 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--days must be between 1 and 31")))
			}
			if cmd.Flags().Changed("bin") && bin < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--bin must be at least 1")))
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
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "currents slack")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			b, e := dayRange(start, days)
			params := noaaParams("currents_predictions", args[0])
			params["begin_date"], params["end_date"] = b, e
			params["interval"] = "6"
			params["units"], params["time_zone"] = units, timeZone
			if bin > 0 {
				params["bin"] = strconv.Itoa(bin)
			}
			rows, _, err := fetchCurrentRows(ctx, c, params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			speedUnits := "knots"
			if units == "metric" {
				speedUnits = "cm/s"
			}
			res := slackResult{Station: args[0], MaxSpeed: maxSpeed, Units: speedUnits, TimeZone: timeZone,
				Begin: start.Format("2006-01-02"), Days: days, Samples: len(rows)}
			eventRows := len(rows) > 0 && rows[0].Type != ""
			if eventRows {
				res.Method = "max_slack_events"
				res.Windows = slackEvents(rows)
				res.Note = "subordinate station: NOAA publishes only max/slack events, so slack times are instants"
			} else {
				res.Method = "6_minute_predictions"
				res.Windows = computeSlackWindows(rows, maxSpeed)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "Station %s: %d slack window(s) at or under %.2f %s (%s)\n", sanitizeTerminal(args[0]), len(res.Windows), maxSpeed, res.Units, timeZone)
				for _, win := range res.Windows {
					if win.Next != "" {
						fmt.Fprintf(w, "  %s -> %s  %3d min  then %s (peak %.2f %s at %s)\n", sanitizeTerminal(win.Start), sanitizeTerminal(win.End), win.DurationMin, sanitizeTerminal(win.Next), win.NextPeak, res.Units, sanitizeTerminal(win.NextPeakAt))
					} else {
						fmt.Fprintf(w, "  %s -> %s  %3d min\n", sanitizeTerminal(win.Start), sanitizeTerminal(win.End), win.DurationMin)
					}
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().Float64Var(&maxSpeed, "max-speed", 0.5, "Speed (knots, or cm/s with --units metric) at or under which water counts as slack")
	cmd.Flags().StringVar(&begin, "begin", "today", "First day: today, tomorrow, YYYY-MM-DD or YYYYMMDD")
	cmd.Flags().IntVar(&days, "days", 2, "Number of days to scan (1-31)")
	cmd.Flags().IntVar(&bin, "bin", 0, "Depth bin (see 'stations bins <id>'); default is the station's primary bin")
	cmd.Flags().StringVar(&units, "units", "english", "english (knots) or metric (cm/s)")
	cmd.Flags().StringVar(&timeZone, "time-zone", "lst_ldt", "gmt, lst or lst_ldt (local standard/daylight)")
	return cmd
}
