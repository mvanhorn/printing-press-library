// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type roadSectionView struct {
	ID                 string   `json:"id"`
	Description        string   `json:"description"`
	ConditionNow       string   `json:"condition_now"`
	RoadConditionNow   string   `json:"road_condition_now,omitempty"`
	RoadTemperatureNow *float64 `json:"road_temperature_now"`
	WorstCondition     string   `json:"worst_condition_next_12h"`
	WorstConditionAt   string   `json:"worst_condition_at,omitempty"`
}

type roadIncident struct {
	Type         string `json:"type"`
	SituationID  string `json:"situation_id"`
	Title        string `json:"title"`
	Municipality string `json:"municipality,omitempty"`
	Start        string `json:"start,omitempty"`
	End          string `json:"end,omitempty"`
}

type roadView struct {
	Road          int               `json:"road"`
	Sections      []roadSectionView `json:"sections"`
	Announcements []roadIncident    `json:"announcements"`
	Roadworks     []roadIncident    `json:"roadworks"`
	Cameras       []nearCamera      `json:"cameras"`
	FetchFailures []fetchFailure    `json:"fetch_failures,omitempty"`
}

// Severity order of overallRoadCondition values in forecast sections.
var roadConditionRank = map[string]int{
	"NORMAL_CONDITION":                0,
	"POOR_CONDITION":                  1,
	"EXTREMELY_POOR_CONDITION":        2,
	"CONDITION_COULD_NOT_BE_RESOLVED": -1,
}

func newNovelRoadCmd(flags *rootFlags) *cobra.Command {
	var flagCameras int
	var flagCameraKm float64

	cmd := &cobra.Command{
		Use:   "road [number]",
		Short: "Forecast road condition, active announcements and roadworks, and cameras along one numbered road.",
		Long: `Road conditions for one Finnish road number: forecast road condition per section
(now and worst within 12h), active traffic announcements and roadworks on that road,
and weathercams within reach of the road's forecast sections.

Use this command for one numbered road end to end.
Do NOT use it for conditions around one point; use 'road-weather near' instead.
For combined rail and road incidents around a place, use 'disruptions'.`,
		Example: `  digitraffic-fi-pp-cli road 4
  digitraffic-fi-pp-cli road 1 --cameras 5 --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "number=4;--cameras=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "road")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("road number is required, e.g. 4"))
			}
			arg := strings.ToUpper(strings.TrimSpace(args[0]))
			if strings.HasPrefix(arg, "E") {
				// E-routes span several national roads with other numbers
				// (E18 is roads 1 and 7), so ask for the national road.
				return usageErr(fmt.Errorf("%q is a European route; pass the Finnish national road number instead (for example E18 is roads 1 and 7, E75 is road 4)", args[0]))
			}
			road, err := strconv.Atoi(arg)
			if err != nil || road <= 0 {
				return usageErr(fmt.Errorf("road number must be a positive integer, got %q", args[0]))
			}
			if flagCameras < 0 {
				return usageErr(fmt.Errorf("--cameras must be zero or more"))
			}
			if flagCameraKm <= 0 {
				return usageErr(fmt.Errorf("--camera-km must be greater than 0"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			view := roadView{Road: road, Sections: []roadSectionView{}, Announcements: []roadIncident{}, Roadworks: []roadIncident{}, Cameras: []nearCamera{}}

			var sections struct {
				Features []struct {
					Geometry   geoJSONGeometry `json:"geometry"`
					Properties struct {
						ID                string `json:"id"`
						Description       string `json:"description"`
						RoadNumber        int    `json:"roadNumber"`
						RoadSectionNumber int    `json:"roadSectionNumber"`
					} `json:"properties"`
				} `json:"features"`
			}
			if err := dtGet(ctx, c, dtRoadBase+"/api/weather/v2/forecast-sections-simple", nil, &sections); err != nil {
				return classifyAPIErrorOnly(fmt.Errorf("fetching forecast sections: %w", err))
			}
			type secMeta struct {
				desc   string
				num    int
				points [][2]float64 // [lon,lat], parsed once for camera matching
			}
			onRoad := map[string]secMeta{}
			for _, f := range sections.Features {
				if f.Properties.RoadNumber == road {
					onRoad[f.Properties.ID] = secMeta{f.Properties.Description, f.Properties.RoadSectionNumber, flattenCoords(f.Geometry.Coordinates)}
				}
			}

			var forecasts struct {
				ForecastSections []struct {
					ID        string `json:"id"`
					Forecasts []struct {
						ForecastName         string   `json:"forecastName"`
						Time                 string   `json:"time"`
						OverallRoadCondition string   `json:"overallRoadCondition"`
						RoadCondition        string   `json:"roadCondition"`
						RoadTemperature      *float64 `json:"roadTemperature"`
					} `json:"forecasts"`
				} `json:"forecastSections"`
			}
			order := map[string]int{}
			if len(onRoad) > 0 {
				if err := dtGet(ctx, c, dtRoadBase+"/api/weather/v2/forecast-sections-simple/forecasts", nil, &forecasts); err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "forecast-sections forecasts", Error: err.Error()})
					// Keep the section list even without conditions.
					for id, m := range onRoad {
						order[id] = m.num
						view.Sections = append(view.Sections, roadSectionView{ID: id, Description: m.desc})
					}
				}
			}
			for _, fs := range forecasts.ForecastSections {
				m, ok := onRoad[fs.ID]
				if !ok {
					continue
				}
				sv := roadSectionView{ID: fs.ID, Description: m.desc}
				worst := -2
				for _, fc := range fs.Forecasts {
					if fc.ForecastName == "0h" {
						sv.ConditionNow = fc.OverallRoadCondition
						sv.RoadConditionNow = fc.RoadCondition
						sv.RoadTemperatureNow = fc.RoadTemperature
					}
					if r, ok := roadConditionRank[fc.OverallRoadCondition]; ok && r > worst {
						worst = r
						sv.WorstCondition = fc.OverallRoadCondition
						sv.WorstConditionAt = fc.Time
					}
				}
				order[fs.ID] = m.num
				view.Sections = append(view.Sections, sv)
			}
			sort.SliceStable(view.Sections, func(i, j int) bool { return order[view.Sections[i].ID] < order[view.Sections[j].ID] })

			for _, kind := range []struct{ path, label string }{
				{"/api/traffic-message/v2/traffic-announcements", "announcement"},
				{"/api/traffic-message/v2/roadworks", "roadwork"},
			} {
				var coll trafficCollection
				if err := dtGet(ctx, c, dtRoadBase+kind.path, nil, &coll); err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: kind.label + "s", Error: err.Error()})
					continue
				}
				for _, f := range coll.Features {
					if !slices.Contains(f.roads(), road) {
						continue
					}
					a := f.first()
					if !inActiveWindow(a.TimeAndDuration.StartTime, a.TimeAndDuration.EndTime, time.Now()) {
						continue // planned or already-ended work is not active
					}
					inc := roadIncident{Type: kind.label, SituationID: f.Properties.SituationID, Title: strings.TrimSpace(a.Title), Municipality: f.municipality(), Start: a.TimeAndDuration.StartTime, End: a.TimeAndDuration.EndTime}
					if kind.label == "announcement" {
						view.Announcements = append(view.Announcements, inc)
					} else {
						view.Roadworks = append(view.Roadworks, inc)
					}
				}
			}

			if flagCameras > 0 && len(onRoad) > 0 {
				var cams struct {
					Features []pointFeature `json:"features"`
				}
				if err := dtGet(ctx, c, dtRoadBase+"/api/weathercam/v1/stations", nil, &cams); err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "weathercam stations", Error: err.Error()})
				} else {
					type camHit struct {
						f   pointFeature
						d   float64
						lat float64
						lon float64
					}
					var hits []camHit
					for _, f := range cams.Features {
						if f.Properties.CollectionStatus != "" && f.Properties.CollectionStatus != "GATHERING" {
							continue
						}
						lat, lon, ok := f.latLon()
						if !ok {
							continue
						}
						best := -1.0
						for _, m := range onRoad {
							for _, pt := range m.points {
								if d := haversineKm(lat, lon, pt[1], pt[0]); best < 0 || d < best {
									best = d
								}
							}
						}
						if best >= 0 && best <= flagCameraKm {
							hits = append(hits, camHit{f, best, lat, lon})
						}
					}
					sort.Slice(hits, func(i, j int) bool { return hits[i].d < hits[j].d })
					for _, h := range boundedTake(hits, flagCameras) {
						view.Cameras = append(view.Cameras, cameraFrom(h.f, h.d, h.lat, h.lon))
					}
				}
			}
			if len(view.Sections) == 0 && len(view.Announcements) == 0 && len(view.Roadworks) == 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "no forecast sections or traffic messages found for road %d\n", road)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; see fetch_failures\n", len(view.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, roadKeepFields...)
		},
	}
	cmd.Flags().IntVar(&flagCameras, "cameras", 5, "Maximum weathercams to list along the road (0 to skip)")
	cmd.Flags().Float64Var(&flagCameraKm, "camera-km", 1.0, "Maximum distance in km from the road's forecast sections for a camera to count")
	return cmd
}
