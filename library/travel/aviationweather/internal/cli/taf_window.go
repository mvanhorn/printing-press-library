// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type awcTafPeriod struct {
	TimeFrom    int64      `json:"timeFrom"`
	TimeTo      int64      `json:"timeTo"`
	TimeBec     *int64     `json:"timeBec"`
	FcstChange  *string    `json:"fcstChange"`
	Probability flexFloat  `json:"probability"`
	Wdir        windDir    `json:"wdir"`
	Wspd        flexFloat  `json:"wspd"`
	Wgst        flexFloat  `json:"wgst"`
	Visib       flexFloat  `json:"visib"`
	VertVis     flexFloat  `json:"vertVis"`
	WxString    *string    `json:"wxString"`
	Clouds      []awcCloud `json:"clouds"`
}

type awcTaf struct {
	IcaoID    string         `json:"icaoId"`
	Name      string         `json:"name"`
	IssueTime string         `json:"issueTime"`
	RawTAF    string         `json:"rawTAF"`
	Fcsts     []awcTafPeriod `json:"fcsts"`
}

type tafGroupView struct {
	Change       string   `json:"change"`
	Probability  *float64 `json:"probability,omitempty"`
	From         string   `json:"from"`
	To           string   `json:"to"`
	Category     string   `json:"flight_category"`
	CeilingFt    *float64 `json:"ceiling_ft"`
	VisibilitySM *float64 `json:"visibility_sm"`
	Wind         string   `json:"wind,omitempty"`
	WindKt       *float64 `json:"wind_kt,omitempty"`
	GustKt       *float64 `json:"gust_kt,omitempty"`
	Weather      string   `json:"weather,omitempty"`
}

// tafEnvelope reports each element's own extreme across the overlapping
// groups, with the group that drives it. The worst category, lowest ceiling,
// lowest visibility and strongest wind can each come from a different group.
type tafEnvelope struct {
	Category       string   `json:"flight_category"`
	CategoryFrom   string   `json:"flight_category_from,omitempty"`
	CeilingFt      *float64 `json:"lowest_ceiling_ft"`
	CeilingFrom    string   `json:"lowest_ceiling_from,omitempty"`
	VisibilitySM   *float64 `json:"lowest_visibility_sm"`
	VisibilityFrom string   `json:"lowest_visibility_from,omitempty"`
	WindKt         *float64 `json:"strongest_wind_kt"`
	WindFrom       string   `json:"strongest_wind_from,omitempty"`
	GustKt         *float64 `json:"strongest_gust_kt"`
	GustFrom       string   `json:"strongest_gust_from,omitempty"`
	Weather        []string `json:"weather"`
}

func groupLabel(g tafGroupView) string {
	return fmt.Sprintf("%s %s to %s", g.Change, g.From, g.To)
}

// add folds one group into the envelope, keeping each element's extreme.
func (e *tafEnvelope) add(g tafGroupView) {
	label := groupLabel(g)
	if g.Category != "" && (e.Category == "" || categoryRank(g.Category) < categoryRank(e.Category)) {
		e.Category, e.CategoryFrom = g.Category, label
	}
	if g.CeilingFt != nil && (e.CeilingFt == nil || *g.CeilingFt < *e.CeilingFt) {
		v := *g.CeilingFt
		e.CeilingFt, e.CeilingFrom = &v, label
	}
	if g.VisibilitySM != nil && (e.VisibilitySM == nil || *g.VisibilitySM < *e.VisibilitySM) {
		v := *g.VisibilitySM
		e.VisibilitySM, e.VisibilityFrom = &v, label
	}
	if g.WindKt != nil && (e.WindKt == nil || *g.WindKt > *e.WindKt) {
		v := *g.WindKt
		e.WindKt, e.WindFrom = &v, label
	}
	if g.GustKt != nil && (e.GustKt == nil || *g.GustKt > *e.GustKt) {
		v := *g.GustKt
		e.GustKt, e.GustFrom = &v, label
	}
	if w := strings.TrimSpace(g.Weather); w != "" {
		for _, seen := range e.Weather {
			if seen == w {
				return
			}
		}
		e.Weather = append(e.Weather, w)
	}
}

type tafWindowResult struct {
	IcaoID     string         `json:"icaoId"`
	Name       string         `json:"name"`
	WindowFrom string         `json:"window_from"`
	WindowTo   string         `json:"window_to"`
	Prevailing *tafEnvelope   `json:"prevailing"`
	WorstCase  *tafEnvelope   `json:"worst_case"`
	Groups     []tafGroupView `json:"groups"`
	TafRaw     string         `json:"taf_raw"`
	IssueTime  string         `json:"issue_time"`
	Note       string         `json:"note,omitempty"`
	Notice     string         `json:"notice"`
}

func tafGroupFrom(p awcTafPeriod) tafGroupView {
	change := "BASE"
	if p.FcstChange != nil && *p.FcstChange != "" {
		change = strings.ToUpper(*p.FcstChange)
	}
	ceil, hasCeil := ceilingFt(p.Clouds, p.VertVis)
	g := tafGroupView{
		Change:       change,
		Probability:  optFloat(p.Probability),
		From:         time.Unix(p.TimeFrom, 0).UTC().Format(time.RFC3339),
		To:           time.Unix(p.TimeTo, 0).UTC().Format(time.RFC3339),
		Category:     flightCategory(ceil, hasCeil, p.Visib.Value, p.Visib.Valid),
		CeilingFt:    optCeiling(p.Clouds, p.VertVis),
		VisibilitySM: optFloat(p.Visib),
		Wind:         windText(p.Wdir, p.Wspd, p.Wgst),
		WindKt:       optFloat(p.Wspd),
		GustKt:       optFloat(p.Wgst),
	}
	if g.Category == "" && (len(p.Clouds) > 0 || p.Visib.Valid) {
		g.Category = "VFR"
	}
	if p.WxString != nil {
		g.Weather = *p.WxString
	}
	return g
}

// buildTafWindow resolves TAF change groups overlapping [from, to].
// Prevailing folds base/FM/BECMG groups; worst case also folds TEMPO/PROB.
// Each element (category, ceiling, visibility, wind, gust) keeps its own
// extreme, so a low-visibility TEMPO is not hidden by a lower-ceiling group.
func buildTafWindow(t awcTaf, from, to time.Time) tafWindowResult {
	res := tafWindowResult{
		IcaoID: t.IcaoID, Name: t.Name, TafRaw: t.RawTAF, IssueTime: t.IssueTime,
		WindowFrom: from.UTC().Format(time.RFC3339), WindowTo: to.UTC().Format(time.RFC3339),
		Groups: []tafGroupView{}, Notice: awcNotice,
	}
	for _, p := range t.Fcsts {
		start := p.TimeFrom
		if p.TimeBec != nil && *p.TimeBec > 0 && *p.TimeBec < start {
			start = *p.TimeBec
		}
		if p.TimeTo <= from.Unix() || start >= to.Unix() {
			continue
		}
		g := tafGroupFrom(p)
		res.Groups = append(res.Groups, g)
		temporary := g.Change == "TEMPO" || strings.HasPrefix(g.Change, "PROB")
		if !temporary {
			if res.Prevailing == nil {
				res.Prevailing = &tafEnvelope{Weather: []string{}}
			}
			res.Prevailing.add(g)
		}
		if res.WorstCase == nil {
			res.WorstCase = &tafEnvelope{Weather: []string{}}
		}
		res.WorstCase.add(g)
	}
	if len(res.Groups) == 0 {
		res.Note = "the requested window is outside this TAF's validity period"
	}
	return res
}

func newNovelTafWindowCmd(flags *rootFlags) *cobra.Command {
	var eta, pad time.Duration
	var fromStr, toStr string
	cmd := &cobra.Command{
		Use:   "taf-window [ICAO]",
		Short: "See prevailing and worst-case forecast wind, visibility, ceiling and flight category for your arrival window.",
		Long: "See prevailing and worst-case forecast wind, visibility, ceiling and flight category for your arrival window.\n\n" +
			"Use this command for one airport's forecast conditions at a specific arrival/departure window. Do NOT use this command for a multi-airport preflight package; use 'brief' instead. " +
			"Prevailing conditions come from base, FM and BECMG groups; the worst case also counts TEMPO and PROB groups. Each element is reported at its own extreme with the group that drives it: worst flight category, lowest ceiling, lowest visibility, strongest wind and strongest gust. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli taf-window KPDX --eta 3h --pad 1h
  aviationweather-pp-cli taf-window KSEA --from 2026-12-05T20:00:00Z --to 2026-12-05T22:00:00Z --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KSEA"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) != 1 {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("exactly one airport ICAO identifier is required (e.g. KPDX)"))
			}
			now := time.Now().UTC()
			from, to := now.Add(eta-pad), now.Add(eta+pad)
			if fromStr != "" || toStr != "" {
				if cmd.Flags().Changed("eta") || cmd.Flags().Changed("pad") {
					return awcInputErr(cmd, flags, fmt.Errorf("use either --eta/--pad or --from/--to, not both"))
				}
				if fromStr == "" || toStr == "" {
					return awcInputErr(cmd, flags, fmt.Errorf("--from and --to must be used together (RFC3339, e.g. 2026-12-05T20:00:00Z)"))
				}
				var err error
				if from, err = time.Parse(time.RFC3339, fromStr); err != nil {
					return awcInputErr(cmd, flags, fmt.Errorf("--from: %w", err))
				}
				if to, err = time.Parse(time.RFC3339, toStr); err != nil {
					return awcInputErr(cmd, flags, fmt.Errorf("--to: %w", err))
				}
			}
			if !to.After(from) {
				return awcInputErr(cmd, flags, fmt.Errorf("window end must be after window start"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "taf-window")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var tafs []awcTaf
			if err := awcGetJSON(ctx, c, "/taf", map[string]string{"ids": ids[0]}, &tafs); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(tafs) == 0 {
				return notFoundErr(fmt.Errorf("no current TAF for %s (many smaller airports do not issue TAFs)", ids[0]))
			}
			return flags.printJSON(cmd, buildTafWindow(tafs[0], from, to))
		},
	}
	cmd.Flags().DurationVar(&eta, "eta", 0, "Time from now to the center of the window (e.g. 3h, 90m)")
	cmd.Flags().DurationVar(&pad, "pad", time.Hour, "Half-width of the window around --eta")
	cmd.Flags().StringVar(&fromStr, "from", "", "Window start, RFC3339 UTC (use with --to instead of --eta)")
	cmd.Flags().StringVar(&toStr, "to", "", "Window end, RFC3339 UTC")
	return cmd
}
