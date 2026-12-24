// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type fCoach struct {
	Position int      `json:"position"`
	Sector   string   `json:"sector"`
	Number   string   `json:"number"`
	Type     string   `json:"type"`
	Classes  []int    `json:"classes"`
	Offers   []string `json:"offers"`
	Closed   bool     `json:"closed"`
}

type fStop struct {
	Station   tStation `json:"station"`
	Departure string   `json:"departure"`
	Arrival   string   `json:"arrival"`
	Platform  string   `json:"platform"`
	Coaches   []fCoach `json:"coaches"`
}

type formationResp struct {
	Status        string  `json:"status"`
	AvailableFrom string  `json:"availableFrom"`
	Updated       string  `json:"updated"`
	Stops         []fStop `json:"stops"`
}

type coachMatch struct {
	Position int      `json:"position"`
	Sector   string   `json:"sector"`
	Number   string   `json:"number,omitempty"`
	Type     string   `json:"type"`
	Classes  []int    `json:"classes"`
	Offers   []string `json:"offers"`
	Matched  []string `json:"matched"`
}

type coachView struct {
	Train         string       `json:"train"`
	TrainTo       string       `json:"train_destination,omitempty"`
	Destination   string       `json:"destination,omitempty"`
	Boarding      string       `json:"boarding_station"`
	Departure     string       `json:"departure,omitempty"`
	Platform      string       `json:"platform,omitempty"`
	TripID        string       `json:"trip_id"`
	TripDate      string       `json:"trip_date,omitempty"`
	Want          []string     `json:"want"`
	Status        string       `json:"formation_status"`
	AvailableFrom string       `json:"available_from,omitempty"`
	Sectors       []string     `json:"sectors"`
	Matches       []coachMatch `json:"matches"`
	Note          string       `json:"note,omitempty"`
	Source        string       `json:"source"`
}

var coachWantKeys = map[string]bool{
	"1st": true, "2nd": true, "bicycle": true, "family": true, "restaurant": true,
	"wheelchair": true, "business": true, "stroller": true, "lowfloor": true,
	"sleeper": true, "couchette": true, "baggage": true,
}

func normalizeWant(raw string) ([]string, error) {
	out := []string{}
	for _, w := range strings.Split(raw, ",") {
		w = strings.ToLower(strings.TrimSpace(w))
		switch w {
		case "":
			continue
		case "1", "first":
			w = "1st"
		case "2", "second":
			w = "2nd"
		case "bike", "bikes", "velo":
			w = "bicycle"
		case "low-floor":
			w = "lowfloor"
		case "dining", "bistro":
			w = "restaurant"
		}
		if !coachWantKeys[w] {
			return nil, fmt.Errorf("unknown --want value %q; use 1st, 2nd, bicycle, family, restaurant, wheelchair, business, stroller, lowfloor, sleeper, couchette, baggage", w)
		}
		out = append(out, w)
	}
	return out, nil
}

// coachMatches reports which wanted features a coach offers.
func coachMatches(c fCoach, want []string) []string {
	got := []string{}
	for _, w := range want {
		switch w {
		case "1st", "2nd":
			cls, _ := strconv.Atoi(w[:1])
			for _, k := range c.Classes {
				if k == cls {
					got = append(got, w)
					break
				}
			}
		case "family", "restaurant", "sleeper", "couchette", "baggage":
			if strings.EqualFold(c.Type, w) {
				got = append(got, w)
				continue
			}
			for _, o := range c.Offers {
				if strings.EqualFold(o, w) {
					got = append(got, w)
					break
				}
			}
		default:
			for _, o := range c.Offers {
				if strings.EqualFold(o, w) {
					got = append(got, w)
					break
				}
			}
		}
	}
	return got
}

func pickFormationStop(stops []fStop, stationID, stationName string) *fStop {
	for i := range stops {
		if stationID != "" && stops[i].Station.ID == stationID {
			return &stops[i]
		}
	}
	for i := range stops {
		if stationName != "" && strings.EqualFold(stops[i].Station.Name, stationName) {
			return &stops[i]
		}
	}
	// Default to the first stop only when no boarding station was given
	// (--trip mode); a station missing from the formation must not borrow
	// another stop's sectors.
	if stationID == "" && stationName == "" && len(stops) > 0 {
		return &stops[0]
	}
	return nil
}

func newNovelCoachCmd(flags *rootFlags) *cobra.Command {
	var wantRaw string
	var tripID string
	var tripDate string
	var at string

	cmd := &cobra.Command{
		Use:   "coach [from] [to]",
		Short: "Find which platform sector to wait at for 1st class, bicycles, family, restaurant or wheelchair coaches on your next train.",
		Long: strings.Trim(`
Takes the next connection from <from> to <to>, finds its first train, reads
that train's formation (GET /v1/formation) at your boarding station and returns
the platform sectors of the coaches that have what you asked for with --want.
Pass --trip (and --date) instead of stations to look up a known trip at its
first stop. Formations come from opentransportdata.swiss for SBB, BLS, Thurbo,
RhB, SOB, zb, SZU, TPF and others; they publish about three hours before
departure (status pending until then) and buses and trams have none.

Use this command to find which platform sector to wait at for a coach type.
Do NOT use this command for the raw coach order of a known trip; use 'formation' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli coach Bern Interlaken --want bicycle
  swiss-transport-pp-cli coach "Zürich HB" Bern --want 1st,restaurant --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "from=Bern;to=Interlaken Ost;--want=bicycle",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "coach")
			}
			want, werr := normalizeWant(wantRaw)
			if werr != nil {
				return usageErr(werr)
			}
			if tripDate != "" {
				if _, perr := time.Parse("2006-01-02", tripDate); perr != nil {
					return usageErr(fmt.Errorf("--date must be YYYY-MM-DD, got %q", tripDate))
				}
			}
			if tripID != "" && len(args) > 0 {
				return usageErr(fmt.Errorf("--trip cannot be combined with <from> <to>"))
			}
			if tripID == "" && len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("need <from> <to>, or --trip <trip-id>"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			view := coachView{Want: want, Sectors: []string{}, Matches: []coachMatch{}, Source: "Train formation: opentransportdata.swiss"}
			boardID, boardName := "", ""
			if tripID != "" {
				view.TripID = tripID
				view.TripDate = tripDate
			} else {
				from, to, aerr := twoStationArgs(args)
				if aerr != nil {
					return aerr
				}
				conns, _, ferr := fetchConnections(ctx, c, connectionQuery{From: from, To: to, Date: tripDate, Time: at, Limit: 3})
				if ferr != nil {
					return classifyAPIError(cmd.OutOrStdout(), ferr, flags)
				}
				found := false
				for _, conn := range conns {
					for _, s := range conn.Sections {
						if s.Journey == nil || s.Journey.Trip == nil || s.Journey.Trip.ID == "" || !isRail(s.Journey) {
							continue
						}
						view.TripID = s.Journey.Trip.ID
						view.TripDate = s.Journey.Trip.Date
						view.Train = rideLabel(s.Journey)
						view.TrainTo = s.Journey.To
						view.Destination = conn.To.Station.Name
						view.Departure = s.Departure.Departure
						view.Platform = s.Departure.platformNow()
						boardID = s.Departure.Station.ID
						boardName = s.Departure.Station.Name
						found = true
						break
					}
					if found {
						break
					}
				}
				if !found {
					return notFoundErr(fmt.Errorf("no train in the next connections from %q to %q (buses and trams have no formation)", from, to))
				}
			}
			params := map[string]string{"id": view.TripID}
			if view.TripDate != "" {
				params["date"] = view.TripDate
			}
			data, err := c.Get(ctx, "/v1/formation", params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var fr formationResp
			if err := json.Unmarshal(data, &fr); err != nil {
				return fmt.Errorf("parsing formation: %w", err)
			}
			view.Status = fr.Status
			view.AvailableFrom = fr.AvailableFrom
			switch fr.Status {
			case "available":
			case "pending":
				view.Note = "formation not published yet (about three hours before departure); ask again later"
			case "none":
				view.Note = "the railway gives no formation for this train"
			case "unsupported":
				view.Note = "no formations for buses, trams and railways outside the Train Formation Service"
			case "unknown":
				return notFoundErr(fmt.Errorf("trip %q not found in the timetable for that day", view.TripID))
			default:
				view.Note = "the formation service gave no status for this trip"
			}
			if fr.Status == "available" {
				stop := pickFormationStop(fr.Stops, boardID, boardName)
				if stop == nil {
					view.Note = fmt.Sprintf("the formation does not list the boarding station %s; sectors unknown", boardName)
				}
				if stop != nil {
					view.Boarding = stop.Station.Name
					if view.Platform == "" {
						view.Platform = stop.Platform
					}
					if view.Departure == "" {
						view.Departure = stop.Departure
					}
					seen := map[string]bool{}
					for _, co := range stop.Coaches {
						if co.Closed {
							continue
						}
						matched := coachMatches(co, want)
						if len(want) > 0 && len(matched) == 0 {
							continue
						}
						offers := co.Offers
						if offers == nil {
							offers = []string{}
						}
						classes := co.Classes
						if classes == nil {
							classes = []int{}
						}
						view.Matches = append(view.Matches, coachMatch{Position: co.Position, Sector: co.Sector, Number: co.Number, Type: co.Type, Classes: classes, Offers: offers, Matched: matched})
						if co.Sector != "" && !seen[co.Sector] {
							seen[co.Sector] = true
							view.Sectors = append(view.Sectors, co.Sector)
						}
					}
					sort.Strings(view.Sectors)
					if len(want) > 0 && len(view.Matches) == 0 {
						view.Note = "no open coach on this train offers " + strings.Join(want, ", ")
					}
				}
			}
			if view.Boarding == "" {
				view.Boarding = boardName
			}
			human := []map[string]any{}
			for _, m := range view.Matches {
				cls := []string{}
				for _, k := range m.Classes {
					cls = append(cls, strconv.Itoa(k))
				}
				human = append(human, map[string]any{"sector": m.Sector, "coach": m.Number, "type": m.Type, "class": strings.Join(cls, "/"), "offers": strings.Join(m.Offers, ", ")})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s to %s from %s %s, platform %s: formation %s", view.Train, view.TrainTo, view.Boarding, clockOf(view.Departure), view.Platform, view.Status)
				if len(view.Sectors) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "; wait at sector %s", strings.Join(view.Sectors, ", "))
				}
				fmt.Fprintln(cmd.OutOrStdout())
				if view.Note != "" {
					fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				}
				if len(human) > 0 {
					fmt.Fprintln(cmd.OutOrStdout())
					return printAutoTable(cmd.OutOrStdout(), human)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&wantRaw, "want", "", "Coach features to look for, comma-separated: 1st, 2nd, bicycle, family, restaurant, wheelchair, business, stroller, lowfloor, sleeper, couchette, baggage")
	cmd.Flags().StringVar(&tripID, "trip", "", "Look up this trip id directly instead of planning from <from> to <to>")
	cmd.Flags().StringVar(&tripDate, "date", "", "Travel day, YYYY-MM-DD (default today); applies to --trip and to planning from <from> to <to>")
	cmd.Flags().StringVar(&at, "at", "", "Earliest departure time for the planned connection, hh:mm (default now)")
	return cmd
}
