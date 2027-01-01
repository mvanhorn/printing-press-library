// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type followStop struct {
	Station   string `json:"station"`
	Arrival   string `json:"arrival,omitempty"`
	Departure string `json:"departure,omitempty"`
	Expected  string `json:"expected"`
	Platform  string `json:"platform,omitempty"`
	DelayMin  *int   `json:"delay_min"`
}

type followTrip struct {
	Train          string       `json:"train"`
	TrainNumber    string       `json:"train_number,omitempty"`
	Operator       string       `json:"operator,omitempty"`
	To             string       `json:"to"`
	TripID         string       `json:"trip_id,omitempty"`
	TripDate       string       `json:"trip_date,omitempty"`
	Cancelled      bool         `json:"cancelled"`
	State          string       `json:"state"`
	LastPassed     *followStop  `json:"last_passed"`
	NextStop       *followStop  `json:"next_stop"`
	CurrentDelay   *int         `json:"current_delay_min"`
	RemainingStops []followStop `json:"remaining_stops"`
}

type followView struct {
	Query string       `json:"query"`
	AsOf  string       `json:"as_of"`
	Trips []followTrip `json:"trips"`
}

func stopExpected(s tStop) (time.Time, bool) {
	if t, ok := s.expectedDeparture(); ok {
		return t, true
	}
	return s.expectedArrival()
}

func toFollowStop(s tStop) followStop {
	fs := followStop{
		Station:   s.Station.Name,
		Arrival:   clockOf(s.Arrival),
		Departure: clockOf(s.Departure),
		Platform:  s.platformNow(),
		DelayMin:  s.delayMinutes(),
	}
	if t, ok := stopExpected(s); ok {
		fs.Expected = t.Format("15:04")
	}
	return fs
}

// followState places the train on its stop list at time now.
func followState(j tJourney, now time.Time) followTrip {
	ft := followTrip{
		Train:          rideLabel(&j),
		TrainNumber:    journeyNumber(j),
		Operator:       j.Operator,
		To:             j.To,
		Cancelled:      j.Cancelled != nil && *j.Cancelled,
		RemainingStops: []followStop{},
	}
	if j.Trip != nil {
		ft.TripID = j.Trip.ID
		ft.TripDate = j.Trip.Date
	}
	if ft.Cancelled {
		ft.State = "cancelled"
		return ft
	}
	if len(j.PassList) == 0 {
		ft.State = "unknown"
		return ft
	}
	nextIdx := -1
	for i, s := range j.PassList {
		t, ok := stopExpected(s)
		if !ok {
			continue
		}
		if t.After(now) {
			nextIdx = i
			break
		}
	}
	switch {
	case nextIdx == -1:
		ft.State = "arrived"
		last := toFollowStop(j.PassList[len(j.PassList)-1])
		ft.LastPassed = &last
		ft.CurrentDelay = last.DelayMin
	case nextIdx == 0:
		ft.State = "not_departed"
		first := toFollowStop(j.PassList[0])
		ft.NextStop = &first
		ft.CurrentDelay = first.DelayMin
	default:
		ft.State = "running"
		prev := toFollowStop(j.PassList[nextIdx-1])
		ft.LastPassed = &prev
		nxt := toFollowStop(j.PassList[nextIdx])
		ft.NextStop = &nxt
		ft.CurrentDelay = nxt.DelayMin
		if ft.CurrentDelay == nil {
			ft.CurrentDelay = prev.DelayMin
		}
	}
	if nextIdx >= 0 {
		for _, s := range j.PassList[nextIdx:] {
			ft.RemainingStops = append(ft.RemainingStops, toFollowStop(s))
		}
	}
	return ft
}

// journeyNumber is the train or journey number (the API's "name", e.g.
// "000707" -> "707"); the "number" field is the line, e.g. IR 55.
func journeyNumber(j tJourney) string {
	if !isNumeric(j.Name) {
		return ""
	}
	if n := strings.TrimLeft(j.Name, "0"); n != "" {
		return n
	}
	return j.Name
}

// splitTrainQuery splits "IC 707", "ic707" or "707" into category and number.
// A query that is not a train number (a trip id) returns an empty number.
func splitTrainQuery(q string) (category, number string) {
	q = strings.TrimSpace(q)
	if isNumeric(q) {
		return "", q
	}
	i := len(q)
	for i > 0 && q[i-1] >= '0' && q[i-1] <= '9' {
		i--
	}
	if i == len(q) {
		return "", ""
	}
	prefix := strings.TrimSpace(q[:i])
	if prefix == "" || len(prefix) > 4 {
		return "", ""
	}
	for _, r := range prefix {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			return "", ""
		}
	}
	return strings.ToUpper(prefix), q[i:]
}

func newNovelFollowCmd(flags *rootFlags) *cobra.Command {
	var date string
	var allModes bool

	cmd := &cobra.Command{
		Use:   "follow <trip-id|train-number>",
		Short: "See where a specific train is now: last stop passed, next stop, current delay and remaining stops.",
		Long: strings.Trim(`
Locates one train right now from its full stop list (GET /v1/trip) and the
real-time times at each stop: the last stop it passed, the next stop with the
expected time and platform, the current delay and the stops still ahead. Pass
a trip id (trip.id of a journey from connections or stationboard), a train
number such as 707, or category plus number such as "IR 707". A bare number
can match several trips of that day: buses and cableways share numbers, so
when a train matches only trains are listed (pass --all-modes for the rest).
Trips still running are listed first.

Use this command to see where a specific train is now.
Do NOT use this command for the static full stop list; use 'trip' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli follow "IR 707"
  swiss-transport-pp-cli follow 707
  swiss-transport-pp-cli follow ".ojp-91-61-A.1.TA.44.j26" --date 2026-12-05 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "trip=707",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "follow")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("need a trip id or train number, e.g. follow 707"))
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("got %d arguments; quote a category and number together, e.g. follow \"IR 707\"", len(args)))
			}
			if date != "" {
				if _, perr := time.Parse("2006-01-02", date); perr != nil {
					return usageErr(fmt.Errorf("--date must be YYYY-MM-DD, got %q", date))
				}
			}
			query := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			params := map[string]string{}
			category, number := splitTrainQuery(query)
			if number != "" {
				params["number"] = number
			} else {
				params["id"] = query
			}
			if date != "" {
				params["date"] = date
			}
			data, err := c.Get(ctx, "/v1/trip", params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var resp struct {
				Trips []tJourney `json:"trips"`
			}
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parsing trip response: %w", err)
			}
			if len(resp.Trips) == 0 {
				return notFoundErr(fmt.Errorf("no trip %q runs on that day; a trip only real time knows (replacement bus, extra train) is not in the timetable", query))
			}
			trips := resp.Trips
			if category != "" {
				filtered := make([]tJourney, 0, len(trips))
				for _, j := range trips {
					if strings.EqualFold(j.Category, category) || strings.HasPrefix(strings.ToUpper(j.Name), strings.ToUpper(category)+" ") {
						filtered = append(filtered, j)
					}
				}
				if len(filtered) == 0 {
					cats := []string{}
					seenCat := map[string]bool{}
					for _, j := range trips {
						if isRail(&j) && j.Category != "" && !seenCat[j.Category] {
							seenCat[j.Category] = true
							cats = append(cats, j.Category)
						}
					}
					if len(cats) > 0 {
						return notFoundErr(fmt.Errorf("no %s %s runs on that day; train %s runs as %s (try: follow \"%s %s\")", category, number, number, strings.Join(cats, ", "), cats[0], number))
					}
					return notFoundErr(fmt.Errorf("no %s %s runs on that day (%d other trips share number %s; try: follow %s --all-modes)", category, number, len(trips), number, number))
				}
				trips = filtered
			} else if number != "" && !allModes && len(trips) > 1 {
				// A bare number matches buses and cableways too; when a
				// train has it, the train is what the user means.
				railOnly := make([]tJourney, 0, len(trips))
				for _, j := range trips {
					if isRail(&j) {
						railOnly = append(railOnly, j)
					}
				}
				if len(railOnly) > 0 && len(railOnly) < len(trips) {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: hid %d bus, tram or cableway trips that share number %s; pass --all-modes to list them\n", len(trips)-len(railOnly), number)
					trips = railOnly
				}
			}
			zurich, lerr := time.LoadLocation("Europe/Zurich")
			if lerr != nil {
				zurich = time.FixedZone("CET", 3600)
			}
			now := time.Now().In(zurich)
			states := make([]followTrip, 0, len(trips))
			rail := make([]bool, 0, len(trips))
			for _, j := range trips {
				states = append(states, followState(j, now))
				rail = append(rail, isRail(&j))
			}
			order := make([]int, len(states))
			for i := range order {
				order[i] = i
			}
			// Trains before buses and cableways; trips still running or yet to
			// leave before ones that already arrived.
			rank := func(i int) int {
				r := 0
				if !rail[i] {
					r += 2
				}
				if states[i].State == "arrived" || states[i].State == "cancelled" {
					r++
				}
				return r
			}
			sort.SliceStable(order, func(a, b int) bool { return rank(order[a]) < rank(order[b]) })
			if category == "" && number != "" && len(trips) > 1 {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %d trips share number %s today; add the category to pick one, e.g. follow \"%s %s\"\n", len(trips), number, firstCategory(trips), number)
			}
			view := followView{Query: query, AsOf: now.Format(time.RFC3339), Trips: make([]followTrip, 0, len(trips))}
			human := []map[string]any{}
			for _, i := range order {
				ft := states[i]
				view.Trips = append(view.Trips, ft)
				row := map[string]any{"train": ft.Train, "number": ft.TrainNumber, "to": ft.To, "state": ft.State, "last_passed": "-", "next_stop": "-", "delay": "-"}
				if ft.LastPassed != nil {
					row["last_passed"] = ft.LastPassed.Station
				}
				if ft.NextStop != nil {
					row["next_stop"] = strings.TrimSpace(ft.NextStop.Station + " " + ft.NextStop.Expected)
				}
				if ft.CurrentDelay != nil {
					row["delay"] = fmt.Sprintf("%+d", *ft.CurrentDelay)
				}
				human = append(human, row)
			}
			return emitView(cmd, flags, view, human)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Service day the trip starts on, YYYY-MM-DD (default today)")
	cmd.Flags().BoolVar(&allModes, "all-modes", false, "With a bare number, also list buses, trams and cableways when a train shares the number")
	return cmd
}

// firstCategory returns the category of the first rail trip, else the first trip.
func firstCategory(trips []tJourney) string {
	for _, j := range trips {
		if isRail(&j) && j.Category != "" {
			return j.Category
		}
	}
	if len(trips) > 0 && trips[0].Category != "" {
		return trips[0].Category
	}
	return "IR"
}
