// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type trainStop struct {
	Station      string `json:"station"`
	StationName  string `json:"station_name"`
	Type         string `json:"type"`
	Scheduled    string `json:"scheduled"`
	Estimate     string `json:"estimate,omitempty"`
	Actual       string `json:"actual,omitempty"`
	DelayMinutes *int   `json:"delay_minutes"`
	Track        string `json:"track,omitempty"`
	Cancelled    bool   `json:"cancelled"`
}

type trainCause struct {
	Station  string `json:"station"`
	Code     string `json:"code"`
	Reason   string `json:"reason"`
	Detailed string `json:"detailed,omitempty"`
}

type trainComposition struct {
	Cars        int      `json:"cars"`
	Locomotives []string `json:"locomotives"`
	LengthM     int      `json:"length_m"`
	MaxSpeedKmh int      `json:"max_speed_kmh"`
	Services    []string `json:"services"`
}

type trainPosition struct {
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	SpeedKmh  float64 `json:"speed_kmh"`
	Timestamp string  `json:"timestamp"`
}

type trainStatus struct {
	Train               string            `json:"train"`
	TrainNumber         int               `json:"train_number"`
	DepartureDate       string            `json:"departure_date"`
	Operator            string            `json:"operator"`
	Origin              string            `json:"origin"`
	Destination         string            `json:"destination"`
	Cancelled           bool              `json:"cancelled"`
	RunningCurrently    bool              `json:"running_currently"`
	CurrentDelayMinutes *int              `json:"current_delay_minutes"`
	LastStation         *trainStop        `json:"last_station"`
	NextStop            *trainStop        `json:"next_stop"`
	Stops               []trainStop       `json:"stops"`
	Causes              []trainCause      `json:"causes"`
	Composition         *trainComposition `json:"composition"`
	Position            *trainPosition    `json:"position"`
	FetchFailures       []fetchFailure    `json:"fetch_failures,omitempty"`
}

type compositionResp struct {
	JourneySections []struct {
		TotalLength  int `json:"totalLength"`
		MaximumSpeed int `json:"maximumSpeed"`
		Locomotives  []struct {
			LocomotiveType string `json:"locomotiveType"`
		} `json:"locomotives"`
		Wagons []struct {
			WagonType  string `json:"wagonType"`
			Catering   bool   `json:"catering"`
			Pet        bool   `json:"pet"`
			Playground bool   `json:"playground"`
			Video      bool   `json:"video"`
			Luggage    bool   `json:"luggage"`
			Disabled   bool   `json:"disabled"`
		} `json:"wagons"`
	} `json:"journeySections"`
}

func newNovelTrainCmd(flags *rootFlags) *cobra.Command {
	var flagDate string

	cmd := &cobra.Command{
		Use:   "train [number]",
		Short: "One answer for one train: delay at each passed station, next stop, decoded delay causes, composition and last GPS fix.",
		Long: `Status of one Finnish train by number: timetable with delays, decoded delay causes,
composition (cars, locomotives, services) and the latest GPS position.

Use this command for one train's status, composition and position.
Do NOT use it to list what departs from a station; use 'board' instead.`,
		Example: `  digitraffic-fi-pp-cli train 27
  digitraffic-fi-pp-cli train 8103 --date 2026-12-05 --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "number=27"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "train")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("train number is required, e.g. 27"))
			}
			num, err := strconv.Atoi(strings.TrimSpace(args[0]))
			if err != nil || num <= 0 {
				return usageErr(fmt.Errorf("train number must be a positive integer, got %q", args[0]))
			}
			if flagDate != "" {
				if _, err := parseDate(flagDate); err != nil {
					return usageErr(fmt.Errorf("--date must be YYYY-MM-DD: %w", err))
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var trains []railTrain
			url := dtRailBase + "/api/v1/trains/latest/" + strconv.Itoa(num)
			if flagDate != "" {
				url = dtRailBase + "/api/v1/trains/" + flagDate + "/" + strconv.Itoa(num)
			}
			if err := dtGetLive(ctx, c, url, nil, &trains); err != nil {
				return classifyAPIErrorOnly(fmt.Errorf("fetching train %d: %w", num, err))
			}
			if len(trains) == 0 {
				return notFoundErr(fmt.Errorf("no train %d found (try --date YYYY-MM-DD)", num))
			}
			t := trains[0]

			out := trainStatus{
				Train: t.label(), TrainNumber: t.TrainNumber, DepartureDate: t.DepartureDate,
				Operator: t.OperatorShortCode, Cancelled: t.Cancelled, RunningCurrently: t.RunningCurrently,
				Stops: []trainStop{}, Causes: []trainCause{},
			}

			names := map[string]string{}
			if stations, err := fetchRailStations(ctx, c); err == nil {
				names = stationNameMap(stations)
			} else {
				out.FetchFailures = append(out.FetchFailures, fetchFailure{Source: "metadata/stations", Error: err.Error()})
			}
			out.Origin = nameOr(names, t.origin())
			out.Destination = nameOr(names, t.destination())

			causeNames := map[string]string{}
			detailedNames := map[string]string{}
			needCauses := false
			for _, r := range t.TimeTableRows {
				if len(r.Causes) > 0 {
					needCauses = true
					break
				}
			}
			if needCauses {
				var cats []struct {
					CategoryCode string `json:"categoryCode"`
					CategoryName string `json:"categoryName"`
				}
				if err := dtGet(ctx, c, dtRailBase+"/api/v1/metadata/cause-category-codes", nil, &cats); err == nil {
					for _, x := range cats {
						causeNames[x.CategoryCode] = x.CategoryName
					}
				} else {
					out.FetchFailures = append(out.FetchFailures, fetchFailure{Source: "metadata/cause-category-codes", Error: err.Error()})
				}
				var det []struct {
					DetailedCategoryCode string `json:"detailedCategoryCode"`
					DetailedCategoryName string `json:"detailedCategoryName"`
				}
				if err := dtGet(ctx, c, dtRailBase+"/api/v1/metadata/detailed-cause-category-codes", nil, &det); err == nil {
					for _, x := range det {
						detailedNames[x.DetailedCategoryCode] = x.DetailedCategoryName
					}
				} else {
					out.FetchFailures = append(out.FetchFailures, fetchFailure{Source: "metadata/detailed-cause-category-codes", Error: err.Error()})
				}
			}

			for _, r := range t.TimeTableRows {
				for _, cs := range r.Causes {
					out.Causes = append(out.Causes, trainCause{
						Station: r.StationShortCode, Code: cs.CategoryCode,
						Reason: causeNames[cs.CategoryCode], Detailed: detailedNames[cs.DetailedCategoryCode],
					})
				}
				if !r.TrainStopping || (r.CommercialStop != nil && !*r.CommercialStop) {
					continue
				}
				s := trainStop{
					Station: r.StationShortCode, StationName: nameOr(names, r.StationShortCode), Type: r.Type,
					Scheduled: r.ScheduledTime, Estimate: r.LiveEstimateTime, Actual: r.ActualTime,
					DelayMinutes: rowDelay(r), Track: r.CommercialTrack, Cancelled: r.Cancelled,
				}
				out.Stops = append(out.Stops, s)
				if r.ActualTime != "" {
					cp := s
					out.LastStation = &cp
					out.CurrentDelayMinutes = s.DelayMinutes
					out.NextStop = nil // a later actual means earlier rows were passed
				} else if out.NextStop == nil && !r.Cancelled {
					cp := s
					out.NextStop = &cp
				}
			}
			if out.CurrentDelayMinutes == nil && out.NextStop != nil {
				out.CurrentDelayMinutes = out.NextStop.DelayMinutes
			}

			var comp compositionResp
			if err := dtGet(ctx, c, dtRailBase+"/api/v1/compositions/"+t.DepartureDate+"/"+strconv.Itoa(num), nil, &comp); err == nil {
				out.Composition = summarizeComposition(comp)
			} else if !isNotFound(err) {
				out.FetchFailures = append(out.FetchFailures, fetchFailure{Source: "compositions", Error: err.Error()})
			}

			var locs []struct {
				Timestamp string  `json:"timestamp"`
				Speed     float64 `json:"speed"`
				Location  struct {
					Coordinates []float64 `json:"coordinates"`
				} `json:"location"`
			}
			// Positions are only meaningful for the run happening now.
			today := time.Now().In(helsinkiTZ()).Format("2006-01-02")
			if flagDate != "" && flagDate != today {
				// past or future run: no live position
			} else if err := dtGetLive(ctx, c, dtRailBase+"/api/v1/train-locations/latest/"+strconv.Itoa(num), nil, &locs); err == nil {
				if len(locs) > 0 && len(locs[0].Location.Coordinates) >= 2 {
					out.Position = &trainPosition{
						Lat: locs[0].Location.Coordinates[1], Lon: locs[0].Location.Coordinates[0],
						SpeedKmh: locs[0].Speed, Timestamp: locs[0].Timestamp,
					}
				}
			} else {
				out.FetchFailures = append(out.FetchFailures, fetchFailure{Source: "train-locations", Error: err.Error()})
			}
			if len(out.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of the joined lookups failed; see fetch_failures\n", len(out.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, trainKeepFields...)
		},
	}
	cmd.Flags().StringVar(&flagDate, "date", "", "Departure date YYYY-MM-DD (default: the train's latest run)")
	return cmd
}

func nameOr(names map[string]string, code string) string {
	if n, ok := names[code]; ok && n != "" {
		return n
	}
	return code
}

// summarizeComposition uses the longest journey section (the full consist).
func summarizeComposition(comp compositionResp) *trainComposition {
	if len(comp.JourneySections) == 0 {
		return nil
	}
	best := 0
	for i, s := range comp.JourneySections {
		if len(s.Wagons) > len(comp.JourneySections[best].Wagons) {
			best = i
		}
	}
	s := comp.JourneySections[best]
	out := &trainComposition{Cars: len(s.Wagons), LengthM: s.TotalLength, MaxSpeedKmh: s.MaximumSpeed, Locomotives: []string{}, Services: []string{}}
	for _, l := range s.Locomotives {
		out.Locomotives = append(out.Locomotives, l.LocomotiveType)
	}
	has := map[string]bool{}
	for _, w := range s.Wagons {
		has["restaurant"] = has["restaurant"] || w.Catering
		has["pets"] = has["pets"] || w.Pet
		has["playground"] = has["playground"] || w.Playground
		has["video"] = has["video"] || w.Video
		has["luggage"] = has["luggage"] || w.Luggage
		has["accessible"] = has["accessible"] || w.Disabled
	}
	for _, k := range []string{"restaurant", "pets", "playground", "video", "luggage", "accessible"} {
		if has[k] {
			out.Services = append(out.Services, k)
		}
	}
	return out
}
