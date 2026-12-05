// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: predicted highs against flood thresholds.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type floodThreshold struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type floodHigh struct {
	T         string  `json:"t"`
	Predicted float64 `json:"predicted"`
	Level     string  `json:"level"`
	Margin    float64 `json:"margin_to_lowest_threshold"`
}

type floodOutlookResult struct {
	Station    string           `json:"station"`
	Datum      string           `json:"datum"`
	Units      string           `json:"units"`
	TimeZone   string           `json:"time_zone"`
	Begin      string           `json:"begin"`
	Days       int              `json:"days"`
	Within     float64          `json:"within"`
	Thresholds []floodThreshold `json:"thresholds"`
	Highs      []floodHigh      `json:"highs"`
	Note       string           `json:"note,omitempty"`
}

// floodThresholdsFrom extracts non-null thresholds from floodlevels.json.
// NOAA publishes these in feet above station datum (STND).
func floodThresholdsFrom(raw []byte) ([]floodThreshold, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("decoding flood levels: %w", err)
	}
	var out []floodThreshold
	for _, key := range []string{"action", "nws_minor", "nws_moderate", "nws_major", "nos_minor", "nos_moderate", "nos_major"} {
		if v, ok := rawNumber(m[key]); ok {
			out = append(out, floodThreshold{Name: key, Value: v})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out, nil
}

// classifyHighs labels each predicted high with the highest threshold it
// reaches, keeping highs within `within` of the lowest threshold.
func classifyHighs(rows []noaaRow, thresholds []floodThreshold, within float64) []floodHigh {
	out := []floodHigh{}
	if len(thresholds) == 0 {
		return out
	}
	lowest := thresholds[0].Value
	for _, r := range rows {
		if r.Type != "H" {
			continue
		}
		v, ok := parseValue(r.V)
		if !ok {
			continue
		}
		level := ""
		for _, th := range thresholds {
			if v >= th.Value {
				level = th.Name
			}
		}
		margin := round3(v - lowest)
		if level == "" {
			if margin < -within {
				continue
			}
			level = "near"
		}
		out = append(out, floodHigh{T: r.T, Predicted: v, Level: level, Margin: margin})
	}
	return out
}

func newNovelFloodOutlookCmd(flags *rootFlags) *cobra.Command {
	var begin, timeZone string
	var days int
	var within float64

	cmd := &cobra.Command{
		Use:   "outlook <station>",
		Short: "Upcoming predicted highs compared against the station's minor, moderate and major flood thresholds.",
		Long: strings.Trim(`
Read the station's NWS/NOS flood thresholds from the NOAA Metadata API and
compare them with predicted high tides (station datum STND, feet). Returns
every predicted high that reaches a threshold, plus highs within --within feet
of the lowest one (level "near").

Use this command to check upcoming highs against flood thresholds. Do NOT use
it for generic below/above windows; use 'tides window' instead. Predictions do
not include weather-driven surge; pair with 'conditions' for the live residual.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli flood outlook 9414290 --days 14 --agent
  noaa-tides-pp-cli flood outlook 8443970 --begin 2025-01-01 --days 30 --within 0.5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "station=9414290;--days=7",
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
			if days < 1 || days > 366 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--days must be between 1 and 366")))
			}
			if within < 0 || math.IsNaN(within) || math.IsInf(within, 0) {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--within must be >= 0")))
			}
			if err := checkTimeZone(timeZone); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			start, err := resolveStartDate(begin, time.Now())
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "flood outlook")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(ctx, "/mdapi/prod/webapi/stations/"+args[0]+"/floodlevels.json", map[string]string{"units": "english"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			thresholds, err := floodThresholdsFrom(raw)
			if err != nil {
				return err
			}
			res := floodOutlookResult{Station: args[0], Datum: "STND", Units: "english", TimeZone: timeZone,
				Begin: start.Format("2006-01-02"), Days: days, Within: within, Thresholds: thresholds, Highs: []floodHigh{}}
			if len(thresholds) == 0 {
				res.Note = "NOAA publishes no flood thresholds for this station"
				if wantsHumanTable(cmd.OutOrStdout(), flags) {
					fmt.Fprintf(cmd.OutOrStdout(), "Station %s: %s\n", sanitizeTerminal(args[0]), res.Note)
					return nil
				}
				return flags.printJSON(cmd, res)
			}
			b, e := dayRange(start, days)
			p := noaaParams("predictions", args[0])
			p["begin_date"], p["end_date"] = b, e
			p["interval"] = "hilo"
			p["datum"], p["units"], p["time_zone"] = "STND", "english", timeZone
			rows, _, err := fetchRows(ctx, c, p)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res.Highs = classifyHighs(rows, thresholds, within)
			if len(res.Highs) == 0 {
				res.Note = fmt.Sprintf("no predicted highs reach or come within %.2f ft of the lowest threshold", within)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "Station %s thresholds (ft STND):", sanitizeTerminal(args[0]))
				for _, th := range thresholds {
					fmt.Fprintf(w, " %s=%.2f", th.Name, th.Value)
				}
				fmt.Fprintln(w)
				for _, h := range res.Highs {
					fmt.Fprintf(w, "  %s  %.2f ft  %-12s %+.2f vs lowest\n", sanitizeTerminal(h.T), h.Predicted, h.Level, h.Margin)
				}
				if res.Note != "" {
					fmt.Fprintln(w, "  "+res.Note)
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().StringVar(&begin, "begin", "today", "First day: today, tomorrow, YYYY-MM-DD or YYYYMMDD")
	cmd.Flags().IntVar(&days, "days", 14, "Number of days of predicted highs (1-366)")
	cmd.Flags().Float64Var(&within, "within", 1.0, "Also list highs within this many feet of the lowest threshold")
	cmd.Flags().StringVar(&timeZone, "time-zone", "lst_ldt", "gmt, lst or lst_ldt")
	return cmd
}
