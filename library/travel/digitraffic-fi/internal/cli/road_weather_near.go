// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// Road weather sensors worth showing by default (Finnish sensor names from
// the Digitraffic weather station feed).
var roadWeatherKeySensors = map[string]string{
	"ILMA":               "air_temperature",
	"TIE_1":              "road_temperature",
	"KELI_1":             "road_condition",
	"KESKITUULI":         "wind_speed",
	"MAKSIMITUULI":       "wind_gust",
	"TUULENSUUNTA":       "wind_direction",
	"ILMAN_KOSTEUS":      "humidity",
	"SADE":               "precipitation",
	"SADE_INTENSITEETTI": "precipitation_intensity",
	"NÄKYVYYS_KM":        "visibility_km",
	"KITKA1_LUKU":        "friction",
	"VAROITUS_1":         "road_warning",
}

type sensorReading struct {
	Key         string  `json:"key"`
	Sensor      string  `json:"sensor"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit,omitempty"`
	Description string  `json:"description,omitempty"`
	MeasuredAt  string  `json:"measured_at,omitempty"`
}

type nearWeatherStation struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	DistanceKm float64         `json:"distance_km"`
	Lat        float64         `json:"lat"`
	Lon        float64         `json:"lon"`
	UpdatedAt  string          `json:"updated_at,omitempty"`
	Readings   []sensorReading `json:"readings"`
}

type nearCamera struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	DistanceKm float64  `json:"distance_km"`
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	Images     []string `json:"images"`
}

type roadWeatherNearView struct {
	Place         geoPoint             `json:"place"`
	Stations      []nearWeatherStation `json:"weather_stations"`
	Cameras       []nearCamera         `json:"cameras"`
	FetchFailures []fetchFailure       `json:"fetch_failures,omitempty"`
}

type stationDataResp struct {
	DataUpdatedTime string `json:"dataUpdatedTime"`
	SensorValues    []struct {
		Name                     string  `json:"name"`
		Value                    float64 `json:"value"`
		Unit                     string  `json:"unit"`
		MeasuredTime             string  `json:"measuredTime"`
		SensorValueDescriptionEn string  `json:"sensorValueDescriptionEn"`
	} `json:"sensorValues"`
}

func newNovelRoadWeatherNearCmd(flags *rootFlags) *cobra.Command {
	var flagN int
	var flagAllSensors bool

	cmd := &cobra.Command{
		Use:   "near [place]",
		Short: "Air and road temperature, road condition, wind, and the nearest camera images around a point or station name.",
		Long: `Nearest road weather stations and weathercams to a point ("61.4978,23.7610")
or a rail station name/code (resolved to its coordinates).

Use this command for conditions around a point or town.
Do NOT use it for a whole road; use 'road' instead.`,
		Example: `  digitraffic-fi-pp-cli road-weather near 61.4978,23.7610 --n 3
  digitraffic-fi-pp-cli road-weather near Oulu --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "place=60.17,24.94;--n=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "road-weather near")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a place is required: \"lat,lon\" or a rail station name"))
			}
			if flagN < 1 || flagN > 20 {
				return usageErr(fmt.Errorf("--n must be between 1 and 20"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			place, _, err := resolvePlace(ctx, c, strings.Join(args, " "))
			if err != nil {
				return err
			}
			view := roadWeatherNearView{Place: place, Stations: []nearWeatherStation{}, Cameras: []nearCamera{}}

			var ws struct {
				Features []pointFeature `json:"features"`
			}
			if err := dtGet(ctx, c, dtRoadBase+"/api/weather/v2/stations", nil, &ws); err != nil {
				return classifyAPIErrorOnly(fmt.Errorf("fetching road weather stations: %w", err))
			}
			type cand struct {
				f   pointFeature
				d   float64
				lat float64
				lon float64
			}
			var cands []cand
			for _, f := range ws.Features {
				if f.Properties.CollectionStatus != "" && f.Properties.CollectionStatus != "GATHERING" {
					continue
				}
				lat, lon, ok := f.latLon()
				if !ok {
					continue
				}
				cands = append(cands, cand{f, haversineKm(place.Lat, place.Lon, lat, lon), lat, lon})
			}
			sort.Slice(cands, func(i, j int) bool { return cands[i].d < cands[j].d })
			for _, cd := range boundedTake(cands, flagN) {
				st := nearWeatherStation{ID: cd.f.idString(), Name: cd.f.Properties.Name, DistanceKm: round1(cd.d), Lat: cd.lat, Lon: cd.lon, Readings: []sensorReading{}}
				var data stationDataResp
				if err := dtGet(ctx, c, dtRoadBase+"/api/weather/v2/stations/"+st.ID+"/data", nil, &data); err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "weather station " + st.ID, Error: err.Error()})
				} else {
					st.UpdatedAt = data.DataUpdatedTime
					for _, sv := range data.SensorValues {
						key, known := roadWeatherKeySensors[sv.Name]
						if !known && !flagAllSensors {
							continue
						}
						if key == "" {
							key = strings.ToLower(sv.Name)
						}
						st.Readings = append(st.Readings, sensorReading{Key: key, Sensor: sv.Name, Value: sv.Value, Unit: cleanUnit(sv.Unit), Description: sv.SensorValueDescriptionEn, MeasuredAt: sv.MeasuredTime})
					}
				}
				view.Stations = append(view.Stations, st)
			}

			var cams struct {
				Features []pointFeature `json:"features"`
			}
			if err := dtGet(ctx, c, dtRoadBase+"/api/weathercam/v1/stations", nil, &cams); err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "weathercam stations", Error: err.Error()})
			} else {
				var camCands []cand
				for _, f := range cams.Features {
					if f.Properties.CollectionStatus != "" && f.Properties.CollectionStatus != "GATHERING" {
						continue
					}
					lat, lon, ok := f.latLon()
					if !ok {
						continue
					}
					camCands = append(camCands, cand{f, haversineKm(place.Lat, place.Lon, lat, lon), lat, lon})
				}
				sort.Slice(camCands, func(i, j int) bool { return camCands[i].d < camCands[j].d })
				for _, cd := range boundedTake(camCands, flagN) {
					view.Cameras = append(view.Cameras, cameraFrom(cd.f, cd.d, cd.lat, cd.lon))
				}
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; see fetch_failures\n", len(view.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, roadWeatherNearKeepFields...)
		},
	}
	cmd.Flags().IntVar(&flagN, "n", 3, "Number of nearest weather stations and cameras to return (1-20)")
	cmd.Flags().BoolVar(&flagAllSensors, "all-sensors", false, "Include every sensor reading, not just the key road weather values")
	return cmd
}

func cameraFrom(f pointFeature, d, lat, lon float64) nearCamera {
	cam := nearCamera{ID: f.idString(), Name: f.Properties.Name, DistanceKm: round1(d), Lat: lat, Lon: lon, Images: []string{}}
	for _, p := range f.Properties.Presets {
		if p.InCollection {
			cam.Images = append(cam.Images, weathercamImageURL(p.ID))
		}
	}
	return cam
}
