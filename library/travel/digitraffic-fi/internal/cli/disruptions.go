// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

type disruptionItem struct {
	Mode       string   `json:"mode"`
	Type       string   `json:"type"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	State      string   `json:"state,omitempty"`
	Start      string   `json:"start,omitempty"`
	End        string   `json:"end,omitempty"`
	DistanceKm *float64 `json:"distance_km"`
	Stations   []string `json:"stations,omitempty"`
}

type disruptionsView struct {
	Place         geoPoint         `json:"place"`
	RadiusKm      float64          `json:"radius_km"`
	Items         []disruptionItem `json:"items"`
	FetchFailures []fetchFailure   `json:"fetch_failures,omitempty"`
}

type noticeText struct {
	Text map[string]string `json:"text"`
}

type passengerNotice struct {
	ID            string      `json:"id"`
	StartValidity string      `json:"startValidity"`
	EndValidity   string      `json:"endValidity"`
	Stations      []string    `json:"stations"`
	Video         *noticeText `json:"video"`
	Audio         *noticeText `json:"audio"`
}

type railNotice struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Limitation string `json:"limitation"`
	// Organization is the contractor filing a trackwork notice; trackwork has
	// no limitation text, so it is what tells two nearby notices apart.
	Organization string          `json:"organization"`
	StartDate    string          `json:"startDate"`
	EndDate      string          `json:"endDate"`
	Location     json.RawMessage `json:"location"`
	WorkParts    []struct {
		StartDay string `json:"startDay"`
	} `json:"workParts"`
}

func newNovelDisruptionsCmd(flags *rootFlags) *cobra.Command {
	var flagRadius float64
	var flagMode string

	cmd := &cobra.Command{
		Use:   "disruptions [place]",
		Short: "Rail and road incidents, restrictions and roadworks within a radius of a station or coordinates.",
		Long: `All active disruptions near one place across rail and road: rail passenger notices,
rail traffic restrictions and trackwork, road traffic announcements and roadworks,
sorted by distance.

Use this command for all active incidents around one place across rail and road.
Do NOT use it for road-by-number conditions; use 'road' instead.
Do NOT use it for a single train's delay; use 'train' instead.`,
		Example: `  digitraffic-fi-pp-cli disruptions Tampere --radius 30
  digitraffic-fi-pp-cli disruptions 60.17,24.94 --mode road --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "place=Tampere;--radius=20"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "disruptions")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a place is required: rail station name/code or \"lat,lon\""))
			}
			if flagRadius <= 0 || flagRadius > 500 {
				return usageErr(fmt.Errorf("--radius must be between 0 and 500 km"))
			}
			wantRail, wantRoad := false, false
			for _, m := range strings.Split(flagMode, ",") {
				switch strings.TrimSpace(strings.ToLower(m)) {
				case "rail":
					wantRail = true
				case "road":
					wantRoad = true
				case "":
				default:
					return usageErr(fmt.Errorf("--mode accepts rail, road or rail,road; got %q", m))
				}
			}
			if !wantRail && !wantRoad {
				return usageErr(fmt.Errorf("--mode must include rail and/or road"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			place, stations, err := resolvePlace(ctx, c, strings.Join(args, " "))
			if err != nil {
				return err
			}
			view := disruptionsView{Place: place, RadiusKm: flagRadius, Items: []disruptionItem{}}
			within := func(coords json.RawMessage) (*float64, bool) {
				d, ok := minDistanceKm(coords, place.Lat, place.Lon)
				if !ok || d > flagRadius {
					return nil, false
				}
				r := round1(d)
				return &r, true
			}

			// Fetch every feed concurrently; each one is slow on its own.
			now := time.Now().UTC()
			var notices []passengerNotice
			var restrictions, trackwork []railNotice
			var announcements, roadworks trafficCollection
			var jobs []dtJob
			var labels []string
			add := func(label, url string, params map[string]string, out any) {
				labels = append(labels, label)
				jobs = append(jobs, dtJob{URL: url, Params: params, Out: out})
			}
			if wantRail {
				add("passenger-information", dtRailBase+"/api/v1/passenger-information/active", nil, &notices)
				// Both feeds default to notices modified in the last 7 days, which
				// drops long-running ones. Widen the restriction window, and ask
				// trackwork for ACTIVE notices only (the full feed is large and slow).
				add("rail restriction", dtRailBase+"/api/v1/trafficrestriction-notifications.json", map[string]string{"start": now.AddDate(0, -6, 0).Format(time.RFC3339)}, &restrictions)
				add("trackwork", dtRailBase+"/api/v1/trackwork-notifications.json", map[string]string{"state": "ACTIVE"}, &trackwork)
			}
			if wantRoad {
				add("road announcement", dtRoadBase+"/api/traffic-message/v2/traffic-announcements", nil, &announcements)
				add("roadwork", dtRoadBase+"/api/traffic-message/v2/roadworks", nil, &roadworks)
			}
			var stationsErr error
			var wg sync.WaitGroup
			if wantRail && stations == nil {
				wg.Add(1)
				go func() {
					defer wg.Done()
					stations, stationsErr = fetchRailStations(ctx, c)
				}()
			}
			errs := dtGetAll(ctx, c, jobs)
			wg.Wait()
			for i, e := range errs {
				if e != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: labels[i], Error: e.Error()})
				}
			}
			if stationsErr != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "metadata/stations", Error: stationsErr.Error()})
			}

			if wantRail {
				// Stations inside the radius, for station-keyed passenger notices.
				near := map[string]float64{}
				for _, s := range stations {
					if d := haversineKm(place.Lat, place.Lon, s.Latitude, s.Longitude); d <= flagRadius {
						near[s.ShortCode] = d
					}
				}
				for _, n := range notices {
					best := -1.0
					var hit []string
					for _, s := range n.Stations {
						if d, ok := near[s]; ok {
							hit = append(hit, s)
							if best < 0 || d < best {
								best = d
							}
						}
					}
					if best < 0 {
						continue
					}
					title := ""
					for _, t := range []*noticeText{n.Video, n.Audio} {
						if t != nil && title == "" {
							title = firstNonEmpty(t.Text["en"], t.Text["fi"], t.Text["sv"])
						}
					}
					d := round1(best)
					view.Items = append(view.Items, disruptionItem{Mode: "rail", Type: "passenger notice", ID: n.ID, Title: title, Start: n.StartValidity, End: n.EndValidity, DistanceKm: &d, Stations: hit})
				}
				for _, src := range []struct {
					label string
					list  []railNotice
				}{{"rail restriction", restrictions}, {"trackwork", trackwork}} {
					for _, n := range src.list {
						if !railNoticeActive(n, now) {
							continue
						}
						d, ok := within(n.Location)
						if !ok {
							continue
						}
						title := strings.ReplaceAll(strings.ToLower(n.Limitation), "_", " ")
						start := n.StartDate
						if title == "" {
							title = src.label
						}
						if near := nearestStationName(stations, n.Location); near != "" {
							title += " near " + near
						}
						if org := strings.TrimSpace(n.Organization); org != "" {
							title += " (" + org + ")"
						}
						if start == "" && len(n.WorkParts) > 0 {
							start = n.WorkParts[0].StartDay
						}
						view.Items = append(view.Items, disruptionItem{Mode: "rail", Type: src.label, ID: n.ID, Title: title, State: n.State, Start: start, End: n.EndDate, DistanceKm: d})
					}
				}
			}

			if wantRoad {
				for _, src := range []struct {
					label string
					coll  trafficCollection
				}{{"road announcement", announcements}, {"roadwork", roadworks}} {
					for _, f := range src.coll.Features {
						if f.Geometry == nil {
							continue
						}
						d, ok := within(f.Geometry.Coordinates)
						if !ok {
							continue
						}
						a := f.first()
						if !inActiveWindow(a.TimeAndDuration.StartTime, a.TimeAndDuration.EndTime, now) {
							continue // planned or already-ended work is not an active disruption
						}
						view.Items = append(view.Items, disruptionItem{Mode: "road", Type: src.label, ID: f.Properties.SituationID, Title: strings.TrimSpace(a.Title), Start: a.TimeAndDuration.StartTime, End: a.TimeAndDuration.EndTime, DistanceKm: d})
					}
				}
			}

			sort.SliceStable(view.Items, func(i, j int) bool {
				return *view.Items[i].DistanceKm < *view.Items[j].DistanceKm
			})
			// Every feed failed: an outage, not "no disruptions". Count feed
			// errors only; a failed station lookup alone must not discard
			// results from feeds that succeeded.
			feedFailures := 0
			var firstFeedErr error
			for _, e := range errs {
				if e != nil {
					feedFailures++
					if firstFeedErr == nil {
						firstFeedErr = e
					}
				}
			}
			if len(jobs) > 0 && feedFailures == len(jobs) {
				return classifyAPIErrorOnly(fmt.Errorf("all %d disruption feeds failed: %w", len(jobs), firstFeedErr))
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of the disruption feeds failed; results cover the remaining feeds (see fetch_failures)\n", len(view.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, disruptionKeepFields...)
		},
	}
	cmd.Flags().Float64Var(&flagRadius, "radius", 25, "Search radius in km around the place")
	cmd.Flags().StringVar(&flagMode, "mode", "rail,road", "Which networks to include: rail, road, or rail,road")
	return cmd
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// nearestStationName names the rail station closest to a notice location.
func nearestStationName(stations []railStation, loc json.RawMessage) string {
	pts := flattenCoords(loc)
	if len(pts) == 0 {
		return ""
	}
	best, name := -1.0, ""
	for _, s := range stations {
		if !s.PassengerTraffic {
			continue
		}
		d := haversineKm(s.Latitude, s.Longitude, pts[0][1], pts[0][0])
		if best < 0 || d < best {
			best, name = d, strings.TrimSuffix(s.Name, " asema")
		}
	}
	return name
}
