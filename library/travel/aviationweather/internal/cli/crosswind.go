// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

type runwayWind struct {
	Runway      string  `json:"runway"`
	HeadingTrue float64 `json:"heading_true"`
	LengthFt    float64 `json:"length_ft,omitempty"`
	// HeadwindKt is null when the wind direction is variable or unreported:
	// the headwind share cannot be known, so none is invented.
	HeadwindKt *float64 `json:"headwind_kt"`
	// CrosswindKt is null when the wind is unreported. For variable wind it
	// is the full wind speed (worst case: all of it across the runway).
	CrosswindKt     *float64 `json:"crosswind_kt"`
	CrosswindFrom   string   `json:"crosswind_from,omitempty"`
	GustHeadwindKt  *float64 `json:"gust_headwind_kt,omitempty"`
	GustCrosswindKt *float64 `json:"gust_crosswind_kt,omitempty"`
	Tailwind        bool     `json:"tailwind"`
	ExceedsMax      bool     `json:"exceeds_max,omitempty"`
}

type crosswindResult struct {
	IcaoID   string `json:"icaoId"`
	Name     string `json:"name"`
	Wind     string `json:"wind"`
	Variable bool   `json:"variable_wind,omitempty"`
	// WindStatus is fixed, variable, calm or missing.
	WindStatus string `json:"wind_status"`
	MetarRaw   string `json:"metar_raw"`
	// BestRunway is set only for a known fixed wind direction with speed.
	BestRunway string `json:"best_runway,omitempty"`
	// BestRunwayNote explains why no runway is recommended.
	BestRunwayNote string       `json:"best_runway_note,omitempty"`
	MaxCrossKt     float64      `json:"max_crosswind_kt,omitempty"`
	Runways        []runwayWind `json:"runways"`
	HeadingNote    string       `json:"heading_note"`
	Notice         string       `json:"notice"`
}

func kt(v float64) *float64 { return &v }

// windComponents returns headwind (negative = tailwind) and crosswind
// magnitude plus the side the wind comes from.
func windComponents(windFrom, speed, heading float64) (float64, float64, string) {
	diff := (windFrom - heading) * math.Pi / 180
	head := speed * math.Cos(diff)
	cross := speed * math.Sin(diff)
	side := ""
	if math.Abs(cross) >= 0.5 {
		if cross > 0 {
			side = "right"
		} else {
			side = "left"
		}
	}
	return math.Round(head*10)/10 + 0, math.Round(math.Abs(cross)*10)/10 + 0, side
}

func runwayEndHeading(endID string, rw awcRunway, isSecond bool, magdec float64) (float64, bool) {
	if rw.Alignment.Valid && rw.Alignment.Value > 0 {
		h := rw.Alignment.Value
		if isSecond {
			h += 180
		}
		return math.Mod(h+360, 360), true
	}
	digits := strings.TrimRight(strings.ToUpper(endID), "LRCW")
	n, err := strconv.Atoi(digits)
	if err != nil || n < 1 || n > 36 {
		return 0, false
	}
	return math.Mod(float64(n*10)+magdec+360, 360), true
}

func computeCrosswind(ap awcAirport, m awcMetar, runwayFilter string, maxKt float64) crosswindResult {
	res := crosswindResult{
		IcaoID:      ap.IcaoID,
		Name:        strings.TrimSpace(ap.Name),
		Wind:        windText(m.Wdir, m.Wspd, m.Wgst),
		Variable:    m.Wdir.Variable,
		MetarRaw:    m.RawOb,
		MaxCrossKt:  maxKt,
		HeadingNote: "Runway headings are true, from AWC runway alignment (or runway number plus magnetic variation when alignment is missing); METAR wind is true.",
		Notice:      awcNotice,
		Runways:     []runwayWind{},
	}
	switch {
	case !m.Wspd.Valid || (!m.Wdir.Valid && !m.Wdir.Variable):
		res.WindStatus = "missing"
		res.BestRunwayNote = "the METAR reports no usable wind direction and speed; components are unknown"
	case m.Wspd.Value == 0 && !(m.Wgst.Valid && m.Wgst.Value > 0):
		res.WindStatus = "calm"
		res.BestRunwayNote = "calm wind; no runway is favored by wind"
	case m.Wdir.Variable:
		res.WindStatus = "variable"
		res.BestRunwayNote = "variable wind direction; crosswind shown as the worst case (full wind speed) and no runway is recommended"
	default:
		res.WindStatus = "fixed"
	}
	magdec := parseMagdec(ap.Magdec)
	filter := strings.ToUpper(strings.TrimSpace(runwayFilter))
	bestScore := math.Inf(-1)
	for _, rw := range ap.Runways {
		ends := strings.Split(rw.ID, "/")
		for i, end := range ends {
			end = strings.ToUpper(strings.TrimSpace(end))
			if end == "" || strings.HasPrefix(end, "H") {
				continue // helipads have no runway heading
			}
			if filter != "" && end != filter && strings.ToUpper(rw.ID) != filter {
				continue
			}
			heading, ok := runwayEndHeading(end, rw, i == 1, magdec)
			if !ok {
				continue
			}
			rwOut := runwayWind{Runway: end, HeadingTrue: math.Round(heading), LengthFt: runwayLengthFt(rw.Dimension)}
			gust := m.Wgst.Valid && m.Wgst.Value > 0
			switch res.WindStatus {
			case "missing":
				// Leave every component null.
			case "calm":
				rwOut.HeadwindKt, rwOut.CrosswindKt = kt(0), kt(0)
			case "variable":
				// Direction unknown: headwind unknown, crosswind worst case.
				rwOut.CrosswindKt = kt(m.Wspd.Value)
				if gust {
					rwOut.GustCrosswindKt = kt(m.Wgst.Value)
				}
			default:
				h, c, side := windComponents(m.Wdir.Degrees, m.Wspd.Value, heading)
				rwOut.HeadwindKt, rwOut.CrosswindKt, rwOut.CrosswindFrom = &h, &c, side
				if gust {
					gh, gc, _ := windComponents(m.Wdir.Degrees, m.Wgst.Value, heading)
					rwOut.GustHeadwindKt, rwOut.GustCrosswindKt = &gh, &gc
				}
			}
			rwOut.Tailwind = rwOut.HeadwindKt != nil && *rwOut.HeadwindKt < 0
			worstCross := -1.0
			if rwOut.CrosswindKt != nil {
				worstCross = *rwOut.CrosswindKt
			}
			if rwOut.GustCrosswindKt != nil && *rwOut.GustCrosswindKt > worstCross {
				worstCross = *rwOut.GustCrosswindKt
			}
			if maxKt > 0 && worstCross > maxKt {
				rwOut.ExceedsMax = true
			}
			if res.WindStatus == "fixed" && !rwOut.Tailwind {
				if score := *rwOut.HeadwindKt - 2*worstCross; score > bestScore {
					bestScore, res.BestRunway = score, end
				}
			}
			res.Runways = append(res.Runways, rwOut)
		}
	}
	if res.WindStatus == "fixed" && res.BestRunway == "" && len(res.Runways) > 0 {
		res.BestRunwayNote = "every runway end has a tailwind component"
	}
	return res
}

func newNovelCrosswindCmd(flags *rootFlags) *cobra.Command {
	var runway string
	var maxKt float64
	cmd := &cobra.Command{
		Use:   "crosswind [ICAO]",
		Short: "Headwind, crosswind and tailwind for every runway end from the current METAR, with gusts and a best-runway pick.",
		Long: "Headwind, crosswind and tailwind for every runway end from the current METAR, with gusts and a best-runway pick.\n\n" +
			"Joins the airport's runway headings with the latest METAR wind. A best runway is recommended only for a known, fixed wind direction. Variable wind shows the full speed as crosswind with headwind unknown (null); unreported wind leaves every component null (wind_status: missing). " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli crosswind KBFI
  aviationweather-pp-cli crosswind KSEA --max 15 --agent
  aviationweather-pp-cli crosswind KPDX --runway 10R`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KSEA"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) != 1 {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("exactly one airport ICAO identifier is required (e.g. KSEA)"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswind")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			// Runway data and the METAR are independent; fetch them together.
			var (
				airports         []awcAirport
				metars           []awcMetar
				errApt, errMetar error
				wg               sync.WaitGroup
			)
			wg.Add(2)
			go func() {
				defer wg.Done()
				errApt = awcGetJSON(ctx, c, "/airport", map[string]string{"ids": ids[0]}, &airports)
			}()
			go func() {
				defer wg.Done()
				errMetar = awcGetJSON(ctx, c, "/metar", map[string]string{"ids": ids[0]}, &metars)
			}()
			wg.Wait()
			if errApt != nil {
				return classifyAPIError(cmd.OutOrStdout(), errApt, flags)
			}
			if errMetar != nil {
				return classifyAPIError(cmd.OutOrStdout(), errMetar, flags)
			}
			if len(airports) == 0 {
				return notFoundErr(fmt.Errorf("airport %s not found", ids[0]))
			}
			if len(metars) == 0 {
				return notFoundErr(fmt.Errorf("no current METAR for %s; crosswind needs a reported wind", ids[0]))
			}
			latest := metars[0]
			for _, m := range metars[1:] {
				if m.ObsTime > latest.ObsTime {
					latest = m
				}
			}
			res := computeCrosswind(airports[0], latest, runway, maxKt)
			if runway != "" && len(res.Runways) == 0 {
				return awcInputErr(cmd, flags, fmt.Errorf("runway %q not found at %s", runway, ids[0]))
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().StringVar(&runway, "runway", "", "Only this runway end (e.g. 16L) or pair (e.g. 16L/34R)")
	cmd.Flags().Float64Var(&maxKt, "max", 0, "Personal crosswind limit in knots; runway ends above it are flagged exceeds_max")
	return cmd
}
