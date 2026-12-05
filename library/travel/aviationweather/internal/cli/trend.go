// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type trendObs struct {
	Time         string   `json:"time"`
	Category     string   `json:"flight_category"`
	CeilingFt    *float64 `json:"ceiling_ft"`
	VisibilitySM *float64 `json:"visibility_sm"`
	Wind         string   `json:"wind"`
	SpreadC      *float64 `json:"temp_dewpoint_spread_c"`
	AltimHPa     *float64 `json:"altimeter_hpa"`
	MetarRaw     string   `json:"metar_raw"`
}

type trendResult struct {
	IcaoID            string     `json:"icaoId"`
	Name              string     `json:"name"`
	Hours             int        `json:"hours"`
	Observations      int        `json:"observations"`
	CategoryFrom      string     `json:"category_from"`
	CategoryNow       string     `json:"category_now"`
	CategoryDirection string     `json:"category_direction"`
	Transitions       []string   `json:"transitions"`
	CeilingDirection  string     `json:"ceiling_direction"`
	PressureHPaPerHr  *float64   `json:"pressure_tendency_hpa_per_hr"`
	PressureInHgPerHr *float64   `json:"pressure_tendency_inhg_per_hr"`
	SpreadNowC        *float64   `json:"temp_dewpoint_spread_now_c"`
	FogRisk           bool       `json:"fog_risk"`
	GustOnset         bool       `json:"gust_onset"`
	Series            []trendObs `json:"series"`
	Notice            string     `json:"notice"`
}

func direction(first, last float64, tolerance float64) string {
	switch {
	case last-first > tolerance:
		return "rising"
	case first-last > tolerance:
		return "falling"
	}
	return "steady"
}

func buildTrend(metars []awcMetar, hours int) trendResult {
	sort.SliceStable(metars, func(i, j int) bool { return metars[i].ObsTime < metars[j].ObsTime })
	res := trendResult{Hours: hours, Observations: len(metars), Transitions: []string{}, Series: []trendObs{}, Notice: awcNotice,
		CategoryDirection: "steady", CeilingDirection: "steady"}
	if len(metars) == 0 {
		return res
	}
	first, last := metars[0], metars[len(metars)-1]
	res.IcaoID, res.Name = last.IcaoID, last.Name
	prevCat := ""
	for _, m := range metars {
		cat := metarCategory(m)
		o := trendObs{
			Time: time.Unix(m.ObsTime, 0).UTC().Format(time.RFC3339), Category: cat,
			CeilingFt: optCeiling(m.Clouds, m.VertVis), VisibilitySM: optFloat(m.Visib),
			Wind: windText(m.Wdir, m.Wspd, m.Wgst), AltimHPa: optFloat(m.Altim), MetarRaw: m.RawOb,
		}
		if m.Temp.Valid && m.Dewp.Valid {
			s := math.Round((m.Temp.Value-m.Dewp.Value)*10)/10 + 0
			o.SpreadC = &s
		}
		if prevCat != "" && cat != prevCat {
			res.Transitions = append(res.Transitions, fmt.Sprintf("%s %s to %s", o.Time, prevCat, cat))
		}
		prevCat = cat
		res.Series = append(res.Series, o)
	}
	res.CategoryFrom, res.CategoryNow = metarCategory(first), metarCategory(last)
	if rf, rl := categoryRank(res.CategoryFrom), categoryRank(res.CategoryNow); rf < 4 && rl < 4 && rf != rl {
		if rl > rf {
			res.CategoryDirection = "improving"
		} else {
			res.CategoryDirection = "deteriorating"
		}
	}
	// Same category at both ends but changes in between: first-vs-last
	// would read "steady", which hides a VFR->IFR->VFR swing.
	if res.CategoryDirection == "steady" && len(res.Transitions) > 0 {
		res.CategoryDirection = "variable"
	}
	cf, okf := ceilingFt(first.Clouds, first.VertVis)
	cl, okl := ceilingFt(last.Clouds, last.VertVis)
	switch {
	case okf && okl:
		res.CeilingDirection = direction(cf, cl, 200)
	case okf && !okl:
		res.CeilingDirection = "rising" // ceiling broke up
	case !okf && okl:
		res.CeilingDirection = "falling" // ceiling formed
	}
	// A net fall can still be recovering: if the lowest ceiling came
	// mid-window and has risen since, report the recent direction.
	if res.CeilingDirection == "falling" && okl {
		lowest, lowIdx := math.Inf(1), -1
		for i, m := range metars[:len(metars)-1] {
			if c, ok := ceilingFt(m.Clouds, m.VertVis); ok && c < lowest {
				lowest, lowIdx = c, i
			}
		}
		if lowIdx > 0 && cl-lowest > 200 {
			res.CeilingDirection = "recovering"
		}
	}
	if dt := float64(last.ObsTime-first.ObsTime) / 3600; dt >= 0.5 && first.Altim.Valid && last.Altim.Valid {
		hpa := math.Round((last.Altim.Value-first.Altim.Value)/dt*100) / 100
		inhg := math.Round(hpa*0.02953*1000) / 1000
		res.PressureHPaPerHr, res.PressureInHgPerHr = &hpa, &inhg
	}
	n := len(res.Series)
	if s := res.Series[n-1].SpreadC; s != nil {
		res.SpreadNowC = s
		closing := n >= 2 && res.Series[0].SpreadC != nil && *s < *res.Series[0].SpreadC
		res.FogRisk = *s <= 3 && (closing || *s <= 1)
	}
	gustNow := last.Wgst.Valid && last.Wgst.Value > 0
	gustBefore := false
	for _, m := range metars[:len(metars)-1] {
		if m.Wgst.Valid && m.Wgst.Value > 0 {
			gustBefore = true
		}
	}
	res.GustOnset = gustNow && !gustBefore
	return res
}

func newNovelTrendCmd(flags *rootFlags) *cobra.Command {
	var hours int
	cmd := &cobra.Command{
		Use:   "trend [ICAO]",
		Short: "See how a station changed over the last hours: category transitions, pressure tendency and fog risk from a closing temperature/dewpoint spread.",
		Long: "See how a station changed over the last hours: category transitions, pressure tendency and fog risk from a closing temperature/dewpoint spread.\n\n" +
			"category_direction is improving, deteriorating, steady, or variable (same category at both ends with changes in between). " +
			"ceiling_direction is rising, falling, steady, or recovering (net fall, but up since a mid-window low). " +
			"Fog risk is flagged when the temperature/dewpoint spread is 1C or less, or 3C or less and closing over the window. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli trend KSEA
  aviationweather-pp-cli trend KPDX --hours 12 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KSEA"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) != 1 {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("exactly one station ICAO identifier is required (e.g. KSEA)"))
			}
			if hours < 1 || hours > 72 {
				return awcInputErr(cmd, flags, fmt.Errorf("--hours must be between 1 and 72"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trend")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var metars []awcMetar
			if err := awcGetJSON(ctx, c, "/metar", map[string]string{"ids": ids[0], "hours": fmt.Sprint(hours)}, &metars); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(metars) == 0 {
				return notFoundErr(fmt.Errorf("no METARs for %s in the last %d hours", ids[0], hours))
			}
			return flags.printJSON(cmd, buildTrend(metars, hours))
		},
	}
	cmd.Flags().IntVar(&hours, "hours", 6, "Hours of observations to analyze (1-72)")
	return cmd
}
