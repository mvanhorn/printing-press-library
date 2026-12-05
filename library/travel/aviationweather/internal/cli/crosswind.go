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
	Runway          string   `json:"runway"`
	HeadingTrue     float64  `json:"heading_true"`
	LengthFt        float64  `json:"length_ft,omitempty"`
	HeadwindKt      float64  `json:"headwind_kt"`
	CrosswindKt     float64  `json:"crosswind_kt"`
	CrosswindFrom   string   `json:"crosswind_from,omitempty"`
	GustHeadwindKt  *float64 `json:"gust_headwind_kt,omitempty"`
	GustCrosswindKt *float64 `json:"gust_crosswind_kt,omitempty"`
	Tailwind        bool     `json:"tailwind"`
	ExceedsMax      bool     `json:"exceeds_max,omitempty"`
}

type crosswindResult struct {
	IcaoID      string       `json:"icaoId"`
	Name        string       `json:"name"`
	Wind        string       `json:"wind"`
	Variable    bool         `json:"variable_wind,omitempty"`
	MetarRaw    string       `json:"metar_raw"`
	BestRunway  string       `json:"best_runway,omitempty"`
	MaxCrossKt  float64      `json:"max_crosswind_kt,omitempty"`
	Runways     []runwayWind `json:"runways"`
	HeadingNote string       `json:"heading_note"`
	Notice      string       `json:"notice"`
}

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
			spd := 0.0
			if m.Wspd.Valid {
				spd = m.Wspd.Value
			}
			switch {
			case m.Wdir.Variable:
				// Variable wind: assume the worst case, all of it across the runway.
				rwOut.CrosswindKt = spd
				if m.Wgst.Valid && m.Wgst.Value > 0 {
					g := m.Wgst.Value
					rwOut.GustCrosswindKt = &g
				}
			case m.Wdir.Valid:
				rwOut.HeadwindKt, rwOut.CrosswindKt, rwOut.CrosswindFrom = windComponents(m.Wdir.Degrees, spd, heading)
				if m.Wgst.Valid && m.Wgst.Value > 0 {
					gh, gc, _ := windComponents(m.Wdir.Degrees, m.Wgst.Value, heading)
					rwOut.GustHeadwindKt, rwOut.GustCrosswindKt = &gh, &gc
				}
			}
			rwOut.Tailwind = rwOut.HeadwindKt < 0
			worstCross := rwOut.CrosswindKt
			if rwOut.GustCrosswindKt != nil && *rwOut.GustCrosswindKt > worstCross {
				worstCross = *rwOut.GustCrosswindKt
			}
			if maxKt > 0 && worstCross > maxKt {
				rwOut.ExceedsMax = true
			}
			score := rwOut.HeadwindKt - 2*worstCross
			if spd > 0 && !rwOut.Tailwind && score > bestScore {
				bestScore, res.BestRunway = score, end
			}
			res.Runways = append(res.Runways, rwOut)
		}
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
			"Joins the airport's runway headings with the latest METAR wind. Variable wind is treated as a full crosswind. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli crosswind KBFI
  aviationweather-pp-cli crosswind KSEA --max 15 --agent
  aviationweather-pp-cli crosswind KPDX --runway 10R`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KSEA"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswind")
			}
			ids := normalizeIDs(args)
			if len(ids) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one airport ICAO identifier is required (e.g. KSEA)"))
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
				return usageErr(fmt.Errorf("runway %q not found at %s", runway, ids[0]))
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().StringVar(&runway, "runway", "", "Only this runway end (e.g. 16L) or pair (e.g. 16L/34R)")
	cmd.Flags().Float64Var(&maxKt, "max", 0, "Personal crosswind limit in knots; runway ends above it are flagged exceeds_max")
	return cmd
}
