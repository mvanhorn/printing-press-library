// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

type boardRow struct {
	Station      string `json:"station"`
	Train        string `json:"train"`
	TrainNumber  int    `json:"train_number"`
	Line         string `json:"line,omitempty"`
	Category     string `json:"category"`
	Operator     string `json:"operator"`
	Origin       string `json:"origin"`
	Destination  string `json:"destination"`
	Scheduled    string `json:"scheduled"`
	Estimate     string `json:"estimate,omitempty"`
	Actual       string `json:"actual,omitempty"`
	DelayMinutes *int   `json:"delay_minutes"`
	Track        string `json:"track,omitempty"`
	Cancelled    bool   `json:"cancelled"`
	ArrivalAt    string `json:"arrival_at,omitempty"`
	ArrivalTime  string `json:"arrival_scheduled,omitempty"`
}

func newNovelBoardCmd(flags *rootFlags) *cobra.Command {
	var flagTo string
	var flagLimit int
	var flagArrivals bool
	var flagLate bool

	cmd := &cobra.Command{
		Use:   "board [station]",
		Short: "See every train at a station (or between two stations) with live estimates, delay minutes, track and cancellations",
		Long: `Station board for a Finnish rail station, resolved by name or short code.

Use this command for every train at one station, or between two stations with --to.
Do NOT use it to follow one specific train across its route; use 'train' instead.`,
		Example: `  digitraffic-fi-pp-cli board Helsinki --limit 5
  digitraffic-fi-pp-cli board Kerava --to Helsinki --limit 5
  digitraffic-fi-pp-cli board TPE --arrivals --late --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "station=Helsinki;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "board")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("station is required (name like Helsinki or short code like HKI)"))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			if flagArrivals && flagTo != "" {
				return usageErr(fmt.Errorf("--arrivals cannot be combined with --to"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			stations, err := fetchRailStations(ctx, c)
			if err != nil {
				return classifyAPIErrorOnly(fmt.Errorf("fetching rail stations: %w", err))
			}
			from, err := resolveRailStation(stations, args[0])
			if err != nil {
				return notFoundErr(err)
			}
			names := stationNameMap(stations)

			var trains []railTrain
			var to railStation
			if flagTo != "" {
				to, err = resolveRailStation(stations, flagTo)
				if err != nil {
					return notFoundErr(err)
				}
				// The pair endpoint has no "upcoming" cap; over-fetch then trim.
				err = dtGetLive(ctx, c, dtRailBase+"/api/v1/live-trains/station/"+from.ShortCode+"/"+to.ShortCode,
					map[string]string{"limit": strconv.Itoa(flagLimit * 3)}, &trains)
			} else {
				params := map[string]string{
					"arrived_trains": "0", "departed_trains": "0",
					"arriving_trains": "0", "departing_trains": "0",
					"include_nonstopping": "false",
				}
				n := strconv.Itoa(flagLimit * 2)
				if flagArrivals {
					params["arriving_trains"] = n
				} else {
					params["departing_trains"] = n
				}
				err = dtGetLive(ctx, c, dtRailBase+"/api/v1/live-trains/station/"+from.ShortCode, params, &trains)
			}
			if err != nil {
				return classifyAPIErrorOnly(fmt.Errorf("fetching live trains for %s: %w", from.ShortCode, err))
			}

			rowType := "DEPARTURE"
			if flagArrivals {
				rowType = "ARRIVAL"
			}
			rows := make([]boardRow, 0, len(trains))
			for _, t := range trains {
				r, ok := findUpcomingRow(t, from.ShortCode, rowType)
				if !ok {
					continue
				}
				br := boardRow{
					Station:      from.ShortCode,
					Train:        t.label(),
					TrainNumber:  t.TrainNumber,
					Line:         t.CommuterLineID,
					Category:     t.TrainCategory,
					Operator:     t.OperatorShortCode,
					Origin:       names[t.origin()],
					Destination:  names[t.destination()],
					Scheduled:    r.ScheduledTime,
					Estimate:     r.LiveEstimateTime,
					Actual:       r.ActualTime,
					DelayMinutes: rowDelay(r),
					Track:        r.CommercialTrack,
					Cancelled:    r.Cancelled || t.Cancelled,
				}
				if flagTo != "" {
					ar, ok := findRow(t, to.ShortCode, "ARRIVAL")
					arr, _ := tsTime(ar.ScheduledTime)
					dep, _ := tsTime(r.ScheduledTime)
					if !ok || arr.Before(dep) {
						continue // wrong direction
					}
					br.ArrivalAt = to.ShortCode
					br.ArrivalTime = ar.ScheduledTime
				}
				if br.Actual != "" {
					continue // already left/arrived; board shows what is still coming
				}
				rows = append(rows, br)
			}
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].Scheduled < rows[j].Scheduled })
			if flagLate {
				sort.SliceStable(rows, func(i, j int) bool { return delayOf(rows[i]) > delayOf(rows[j]) })
			}
			rows = boundedTake(rows, flagLimit)

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", from.Name, from.ShortCode)
				items := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					delay := ""
					if r.DelayMinutes != nil {
						delay = strconv.Itoa(*r.DelayMinutes)
					}
					items = append(items, map[string]any{
						"train": r.Train, "to": r.Destination, "scheduled": shortClock(r.Scheduled),
						"estimate": shortClock(r.Estimate), "delay": delay, "track": r.Track, "cancelled": r.Cancelled,
					})
				}
				if len(items) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "no upcoming trains")
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), items)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, boardKeepFields...)
		},
	}
	cmd.Flags().StringVar(&flagTo, "to", "", "Only trains that continue to this station (name or short code), e.g. Tampere")
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Maximum number of trains to show")
	cmd.Flags().BoolVar(&flagArrivals, "arrivals", false, "Show arriving trains instead of departures")
	cmd.Flags().BoolVar(&flagLate, "late", false, "Sort by delay, most late first")
	return cmd
}

func delayOf(r boardRow) int {
	if r.DelayMinutes == nil {
		return -1 << 30
	}
	return *r.DelayMinutes
}

// shortClock renders an RFC3339 timestamp as local HH:MM for tables.
func shortClock(ts string) string {
	if ts == "" {
		return ""
	}
	t, err := parseRFC3339(ts)
	if err != nil {
		return ts
	}
	return t.In(helsinkiTZ()).Format("15:04")
}

// helsinkiTZ is Finnish local time, falling back to the machine zone when
// tzdata is unavailable.
func helsinkiTZ() *time.Location {
	if loc, err := time.LoadLocation("Europe/Helsinki"); err == nil {
		return loc
	}
	return time.Local
}
