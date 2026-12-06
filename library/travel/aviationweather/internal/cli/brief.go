// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

type briefAirport struct {
	IcaoID       string   `json:"icaoId"`
	Name         string   `json:"name"`
	Category     string   `json:"flight_category"`
	CeilingFt    *float64 `json:"ceiling_ft"`
	VisibilitySM *float64 `json:"visibility_sm"`
	Wind         string   `json:"wind,omitempty"`
	ReportTime   string   `json:"report_time,omitempty"`
	MetarRaw     string   `json:"metar_raw"`
	TafRaw       string   `json:"taf_raw,omitempty"`
	TafWorstNext string   `json:"taf_worst_next_6h,omitempty"`
}

type briefPirep struct {
	DistanceNM  float64 `json:"distance_from_route_nm"`
	Time        string  `json:"time"`
	Aircraft    string  `json:"aircraft,omitempty"`
	FlightLevel *int    `json:"flight_level,omitempty"`
	Turbulence  string  `json:"turbulence,omitempty"`
	Icing       string  `json:"icing,omitempty"`
	Weather     string  `json:"weather,omitempty"`
	Raw         string  `json:"raw"`
}

type briefHazard struct {
	Source    string `json:"source"`
	Hazard    string `json:"hazard"`
	Detail    string `json:"detail,omitempty"`
	ValidFrom string `json:"valid_from,omitempty"`
	ValidTo   string `json:"valid_to,omitempty"`
	BaseFt    string `json:"base,omitempty"`
	TopFt     string `json:"top,omitempty"`
	Raw       string `json:"raw,omitempty"`
	// GeometryUnknown is set when the advisory has no usable polygon; it is
	// kept rather than dropped so a real hazard is never silently filtered out.
	GeometryUnknown bool `json:"geometry_unknown,omitempty"`
}

type briefFetchFailure struct {
	Product string `json:"product"`
	Error   string `json:"error"`
}

type briefResult struct {
	Route         []string            `json:"route"`
	CorridorNM    float64             `json:"corridor_nm"`
	GeneratedAt   string              `json:"generated_at"`
	WorstCategory string              `json:"worst_category,omitempty"`
	Airports      []briefAirport      `json:"airports"`
	Pireps        []briefPirep        `json:"pireps"`
	Hazards       []briefHazard       `json:"hazards"`
	FetchFailures []briefFetchFailure `json:"fetch_failures,omitempty"`
	Notice        string              `json:"notice"`
}

type awcPirep struct {
	ObsTime  int64     `json:"obsTime"`
	AcType   string    `json:"acType"`
	Lat      flexFloat `json:"lat"`
	Lon      flexFloat `json:"lon"`
	FltLvl   flexFloat `json:"fltLvl"`
	WxString *string   `json:"wxString"`
	TbInt1   string    `json:"tbInt1"`
	TbType1  string    `json:"tbType1"`
	IcgInt1  string    `json:"icgInt1"`
	IcgType1 string    `json:"icgType1"`
	RawOb    string    `json:"rawOb"`
}

type awcAdvisory struct {
	Hazard        string          `json:"hazard"`
	Qualifier     string          `json:"qualifier"`
	Severity      json.RawMessage `json:"severity"`
	Product       string          `json:"product"`
	ForecastHour  *int            `json:"forecastHour"`
	ValidTimeFrom int64           `json:"validTimeFrom"`
	ValidTimeTo   int64           `json:"validTimeTo"`
	ExpireTime    int64           `json:"expireTime"`
	Base          json.RawMessage `json:"base"`
	Top           json.RawMessage `json:"top"`
	Coords        awcPolygons     `json:"coords"`
	RawSigmet     string          `json:"rawSigmet"`
	RawText       string          `json:"rawText"`
	Cwsu          string          `json:"cwsu"`
}

func rawScalar(r json.RawMessage) string {
	s := strings.Trim(strings.TrimSpace(string(r)), `"`)
	if s == "null" {
		return ""
	}
	return s
}

func unixRFC(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

// filterHazards keeps currently valid advisories whose polygon touches the
// route corridor. For G-AIRMETs only the earliest forecast hour is kept.
func filterHazards(source string, advs []awcAdvisory, samples [][2]float64, corridorNM float64, now time.Time) []briefHazard {
	minHour := math.MaxInt32
	if source == "gairmet" {
		for _, a := range advs {
			if a.ForecastHour != nil && *a.ForecastHour < minHour {
				minHour = *a.ForecastHour
			}
		}
	}
	out := []briefHazard{}
	for _, a := range advs {
		if source == "gairmet" && a.ForecastHour != nil && *a.ForecastHour != minHour {
			continue
		}
		end := a.ValidTimeTo
		if end == 0 {
			end = a.ExpireTime
		}
		if end > 0 && end < now.Unix() {
			continue
		}
		geomUnknown := len(a.Coords) == 0
		if !geomUnknown && !a.Coords.touchesRoute(samples, corridorNM) {
			continue
		}
		detail := a.Qualifier
		if source == "gairmet" {
			detail = strings.TrimSpace(a.Product + " " + rawScalar(a.Severity))
		}
		raw := a.RawSigmet
		if raw == "" {
			raw = a.RawText
		}
		out = append(out, briefHazard{
			Source: source, Hazard: a.Hazard, Detail: detail,
			ValidFrom: unixRFC(a.ValidTimeFrom), ValidTo: unixRFC(end),
			BaseFt: rawScalar(a.Base), TopFt: rawScalar(a.Top), Raw: truncateText(raw, 600),
			GeometryUnknown: geomUnknown,
		})
	}
	return out
}

// wmoHeaderRe matches a leaked WMO bulletin header such as
// "000 UBWA90 KWBC 051325 WA 051325 " ahead of the actual PIREP text.
var wmoHeaderRe = regexp.MustCompile(`^(?:\d{3}\s+)?[A-Z]{4}\d{2}\s+[A-Z]{4}\s+\d{6}(?:\s+[A-Z]{2,4}\s+\d{6})?\s+`)

func stripWMOHeader(raw string) string {
	return wmoHeaderRe.ReplaceAllString(strings.TrimSpace(raw), "")
}

func filterPireps(reps []awcPirep, samples [][2]float64, corridorNM float64) []briefPirep {
	out := []briefPirep{}
	for _, p := range reps {
		if !p.Lat.Valid || !p.Lon.Valid {
			continue
		}
		d := minDistanceToRouteNM(p.Lat.Value, p.Lon.Value, samples)
		if d > corridorNM {
			continue
		}
		bp := briefPirep{DistanceNM: math.Round(d*10) / 10, Time: unixRFC(p.ObsTime), Aircraft: p.AcType, Raw: stripWMOHeader(p.RawOb)}
		if p.FltLvl.Valid {
			fl := int(p.FltLvl.Value)
			bp.FlightLevel = &fl
		}
		bp.Turbulence = strings.TrimSpace(p.TbInt1 + " " + p.TbType1)
		bp.Icing = strings.TrimSpace(p.IcgInt1 + " " + p.IcgType1)
		if p.WxString != nil {
			bp.Weather = *p.WxString
		}
		out = append(out, bp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func newNovelBriefCmd(flags *rootFlags) *cobra.Command {
	var corridor float64
	var pirepAge int
	cmd := &cobra.Command{
		Use:   "brief [ICAO...]",
		Short: "Get METAR, TAF, nearby pilot reports and the SIGMETs, G-AIRMETs and center advisories that touch your route in one call.",
		Long: "Get METAR, TAF, nearby pilot reports and the SIGMETs, G-AIRMETs and center advisories that touch your route in one call.\n\n" +
			"List airports in route order (departure first). Use this command for a full preflight package across a departure/destination (and optional alternate) set. " +
			"Do NOT use this command for a single airport's forecast at a specific ETA; use 'taf-window' instead. " +
			"Makes six paced API calls; a product that fails is listed under fetch_failures instead of failing the brief. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli brief KSEA KPDX
  aviationweather-pp-cli brief KBFI KPDX KEUG --corridor 40 --agent
  aviationweather-pp-cli brief KSEA KPDX --agent --select airports,hazards`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "airport=KSEA;airport=KPDX"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) == 0 {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("at least one airport ICAO identifier is required (e.g. KSEA KPDX)"))
			}
			if len(ids) > 10 {
				return awcInputErr(cmd, flags, fmt.Errorf("brief accepts at most 10 airports"))
			}
			if corridor < 1 || corridor > 200 {
				return awcInputErr(cmd, flags, fmt.Errorf("--corridor must be between 1 and 200 NM"))
			}
			if pirepAge < 1 || pirepAge > 24 {
				return awcInputErr(cmd, flags, fmt.Errorf("--pirep-age must be between 1 and 24 hours"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "brief")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			now := time.Now().UTC()
			res := briefResult{Route: ids, CorridorNM: corridor, GeneratedAt: now.Format(time.RFC3339),
				Airports: []briefAirport{}, Pireps: []briefPirep{}, Hazards: []briefHazard{}, Notice: awcNotice}
			fail := func(product string, err error) {
				res.FetchFailures = append(res.FetchFailures, briefFetchFailure{Product: product, Error: err.Error()})
			}
			idList := strings.Join(ids, ",")

			// METARs are required: they place the route on the map.
			var metars []awcMetar
			if err := awcGetJSON(ctx, c, "/metar", map[string]string{"ids": idList}, &metars); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			latest := map[string]awcMetar{}
			for _, m := range metars {
				if prev, ok := latest[m.IcaoID]; !ok || m.ObsTime > prev.ObsTime {
					latest[m.IcaoID] = m
				}
			}
			var pts [][2]float64
			for _, id := range ids {
				if m, ok := latest[id]; ok && m.Lat.Valid && m.Lon.Valid {
					pts = append(pts, [2]float64{m.Lat.Value, m.Lon.Value})
				}
			}
			if len(pts) == 0 {
				return notFoundErr(fmt.Errorf("no current METARs for %s; cannot locate the route", idList))
			}
			samples := routeSamples(pts, 10)
			minLat, minLon, maxLat, maxLon := 90.0, 180.0, -90.0, -180.0
			for _, p := range pts {
				minLat, maxLat = math.Min(minLat, p[0]), math.Max(maxLat, p[0])
				minLon, maxLon = math.Min(minLon, p[1]), math.Max(maxLon, p[1])
			}
			pad := corridor / 60
			lonPad := pad / math.Max(0.05, math.Cos((minLat+maxLat)/2*math.Pi/180))

			// The remaining products are independent. Fetch them concurrently so
			// slow upstream queries overlap; the client's limiter still paces
			// requests under AWC's 100 requests/minute cap.
			var (
				tafs                  []awcTaf
				reps                  []awcPirep
				sigmets, gairmets     []awcAdvisory
				cwas                  []awcAdvisory
				errTaf, errPirep      error
				errSigmet, errGairmet error
				errCwa                error
				wg                    sync.WaitGroup
			)
			run := func(f func()) {
				wg.Add(1)
				go func() { defer wg.Done(); f() }()
			}
			run(func() { errTaf = awcGetJSON(ctx, c, "/taf", map[string]string{"ids": idList}, &tafs) })
			run(func() {
				errPirep = awcGetJSON(ctx, c, "/pirep", map[string]string{
					"bbox": formatBBox(minLat-pad, minLon-lonPad, maxLat+pad, maxLon+lonPad),
					"age":  fmt.Sprint(pirepAge),
				}, &reps)
			})
			run(func() { errSigmet = awcGetJSON(ctx, c, "/sigmet", nil, &sigmets) })
			run(func() { errGairmet = awcGetJSON(ctx, c, "/gairmet", nil, &gairmets) })
			run(func() { errCwa = awcGetJSON(ctx, c, "/cwa", nil, &cwas) })
			wg.Wait()

			if errTaf != nil {
				fail("taf", errTaf)
			}
			tafByID := map[string]awcTaf{}
			for _, t := range tafs {
				tafByID[t.IcaoID] = t
			}
			worst := 5
			for _, id := range ids {
				m, ok := latest[id]
				ba := briefAirport{IcaoID: id}
				if ok {
					cat := metarCategory(m)
					ba.Name, ba.Category, ba.ReportTime, ba.MetarRaw = m.Name, cat, m.ReportTime, m.RawOb
					ba.CeilingFt, ba.VisibilitySM = optCeiling(m.Clouds, m.VertVis), optFloat(m.Visib)
					ba.Wind = windText(m.Wdir, m.Wspd, m.Wgst)
					if r := categoryRank(cat); r < worst {
						worst, res.WorstCategory = r, cat
					}
				} else {
					fail("metar:"+id, fmt.Errorf("no current METAR for %s", id))
				}
				if t, ok := tafByID[id]; ok {
					ba.TafRaw = t.RawTAF
					w := buildTafWindow(t, now, now.Add(6*time.Hour))
					if w.WorstCase != nil {
						ba.TafWorstNext = w.WorstCase.Category
					}
				}
				res.Airports = append(res.Airports, ba)
			}
			if errPirep != nil {
				fail("pirep", errPirep)
			}
			res.Pireps = filterPireps(reps, samples, corridor)
			for _, src := range []struct {
				name string
				advs []awcAdvisory
				err  error
			}{{"sigmet", sigmets, errSigmet}, {"gairmet", gairmets, errGairmet}, {"cwa", cwas, errCwa}} {
				if src.err != nil {
					fail(src.name, src.err)
					continue
				}
				res.Hazards = append(res.Hazards, filterHazards(src.name, src.advs, samples, corridor, now)...)
			}
			if n := len(res.FetchFailures); n > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d product fetch(es) failed; see fetch_failures in the output\n", n)
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().Float64Var(&corridor, "corridor", 25, "Half-width in NM of the route corridor for PIREPs and advisories (1-200)")
	cmd.Flags().IntVar(&pirepAge, "pirep-age", 2, "Hours of pilot reports to include (1-24)")
	return cmd
}
