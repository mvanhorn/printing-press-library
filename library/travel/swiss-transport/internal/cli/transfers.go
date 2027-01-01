// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"
)

type transferChange struct {
	Station    string `json:"station"`
	FromRide   string `json:"from_ride"`
	ToRide     string `json:"to_ride"`
	ArriveAt   string `json:"arrive"`
	DepartAt   string `json:"depart"`
	ArriveExp  string `json:"arrive_expected,omitempty"`
	DepartExp  string `json:"depart_expected,omitempty"`
	ArrivePlat string `json:"arrive_platform,omitempty"`
	DepartPlat string `json:"depart_platform,omitempty"`
	WalkMin    int    `json:"walk_min"`
	SlackMin   *int   `json:"slack_min"`
	Status     string `json:"status"`
}

type transferConnection struct {
	Departure  string           `json:"departure"`
	Arrival    string           `json:"arrival"`
	DepartTime string           `json:"depart_time"`
	ArriveTime string           `json:"arrive_time"`
	Products   []string         `json:"products"`
	Changes    []transferChange `json:"changes"`
	WorstSlack *int             `json:"worst_slack_min"`
	Risk       string           `json:"risk"`
}

type transfersView struct {
	From        string               `json:"from"`
	To          string               `json:"to"`
	MinSlack    int                  `json:"min_slack_min"`
	Connections []transferConnection `json:"connections"`
}

// rideLabel names a ride section ("IC 61", "S 7").
func rideLabel(j *tJourney) string {
	if j == nil {
		return ""
	}
	number := strings.TrimLeft(j.Number, "0")
	if number == "" {
		number = j.Number
	}
	if j.Category != "" && number != "" && !strings.Contains(j.Name, " ") {
		return j.Category + " " + number
	}
	if j.Name != "" {
		return j.Name
	}
	return strings.TrimSpace(j.Category + " " + j.Number)
}

// analyzeTransfers computes the slack at each change of a connection: the
// expected departure of the next ride minus the expected arrival of the
// previous one, minus any walk the timetable puts between them.
func analyzeTransfers(conn tConnection, minSlack int) transferConnection {
	tc := transferConnection{
		Departure:  conn.From.Departure,
		Arrival:    conn.To.Arrival,
		DepartTime: clockOf(conn.From.Departure),
		ArriveTime: clockOf(conn.To.Arrival),
		Products:   conn.Products,
		Changes:    []transferChange{},
		Risk:       "none",
	}
	if tc.Products == nil {
		tc.Products = []string{}
	}
	var prev *tSection
	walk := 0
	for i := range conn.Sections {
		s := &conn.Sections[i]
		if s.Journey == nil {
			if s.Walk != nil && s.Walk.Duration.Valid && s.Walk.Duration.Value > 0 {
				walk += int(math.Ceil(float64(s.Walk.Duration.Value) / 60))
			}
			continue
		}
		if prev != nil {
			ch := transferChange{
				Station:    s.Departure.Station.Name,
				FromRide:   rideLabel(prev.Journey),
				ToRide:     rideLabel(s.Journey),
				ArriveAt:   clockOf(prev.Arrival.Arrival),
				DepartAt:   clockOf(s.Departure.Departure),
				ArrivePlat: prev.Arrival.platformNow(),
				DepartPlat: s.Departure.platformNow(),
				WalkMin:    walk,
				Status:     "unknown",
			}
			arr, ok1 := prev.Arrival.expectedArrival()
			dep, ok2 := s.Departure.expectedDeparture()
			if ok1 {
				ch.ArriveExp = arr.Format("15:04")
			}
			if ok2 {
				ch.DepartExp = dep.Format("15:04")
			}
			if ok1 && ok2 {
				slack := int(math.Floor(dep.Sub(arr).Minutes())) - walk
				ch.SlackMin = &slack
				switch {
				case slack < 0:
					ch.Status = "missed"
				case slack < minSlack:
					ch.Status = "tight"
				default:
					ch.Status = "ok"
				}
				if tc.WorstSlack == nil || slack < *tc.WorstSlack {
					v := slack
					tc.WorstSlack = &v
				}
			}
			tc.Changes = append(tc.Changes, ch)
		}
		prev = s
		walk = 0
	}
	if len(tc.Changes) > 0 {
		tc.Risk = "unknown"
	}
	for _, ch := range tc.Changes {
		switch ch.Status {
		case "missed":
			tc.Risk = "missed"
		case "tight":
			if tc.Risk != "missed" {
				tc.Risk = "tight"
			}
		case "ok":
			if tc.Risk == "unknown" {
				tc.Risk = "ok"
			}
		}
	}
	return tc
}

func newNovelTransfersCmd(flags *rootFlags) *cobra.Command {
	var count int
	var minSlack int
	var via string
	var date string
	var at string

	cmd := &cobra.Command{
		Use:   "transfers <from> <to>",
		Short: "See how many minutes you have at each change, with real-time delays applied, and which changes are tight or already missed.",
		Long: strings.Trim(`
For each of the next connections, lists every change of vehicle with the
minutes of slack between arriving and leaving, using real-time prognosis where
the railways give it and subtracting any walk between stops. A change is
"tight" below --min-slack minutes and "missed" below zero; risk sums up the
connection (none for a direct ride, unknown when no change has real times).
arrive and depart are timetable times; arrive_expected and depart_expected
carry the real-time times the slack is computed from.

Use this command to judge whether the changes on a journey are safe.
Do NOT use this command just to list departures; use 'next' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli transfers Lausanne Zermatt
  swiss-transport-pp-cli transfers Winterthur Chur --min-slack 5 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "from=Lausanne;to=Zermatt;--count=2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "transfers")
			}
			from, to, err := twoStationArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return err
			}
			if count < 1 || count > 16 {
				return usageErr(fmt.Errorf("--count must be between 1 and 16, got %d", count))
			}
			if minSlack < 0 || minSlack > 60 {
				return usageErr(fmt.Errorf("--min-slack must be between 0 and 60 minutes, got %d", minSlack))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			conns, _, err := fetchConnections(ctx, c, connectionQuery{
				From: from, To: to, Via: via, Date: date, Time: at, Limit: count,
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(conns) == 0 {
				return noConnectionsErr(from, to)
			}
			if len(conns) > count {
				conns = conns[:count]
			}
			view := transfersView{From: from, To: to, MinSlack: minSlack, Connections: make([]transferConnection, 0, len(conns))}
			human := []map[string]any{}
			for _, conn := range conns {
				tc := analyzeTransfers(conn, minSlack)
				view.Connections = append(view.Connections, tc)
				if len(tc.Changes) == 0 {
					human = append(human, map[string]any{"depart": tc.DepartTime, "arrive": tc.ArriveTime, "change_at": "(direct)", "slack": "-", "status": "none"})
				}
				for _, ch := range tc.Changes {
					slack := "?"
					if ch.SlackMin != nil {
						slack = fmt.Sprintf("%d", *ch.SlackMin)
					}
					human = append(human, map[string]any{
						"depart": tc.DepartTime, "arrive": tc.ArriveTime, "change_at": ch.Station,
						"from_ride": ch.FromRide, "to_ride": ch.ToRide,
						"platforms": strings.Trim(ch.ArrivePlat+" -> "+ch.DepartPlat, " ->"),
						"slack":     slack, "status": ch.Status,
					})
				}
			}
			if len(conns) > 0 {
				view.From = conns[0].From.Station.Name
				view.To = conns[0].To.Station.Name
			}
			return emitView(cmd, flags, view, human)
		},
	}
	cmd.Flags().IntVar(&count, "count", 3, "How many connections to check (1-16)")
	cmd.Flags().IntVar(&minSlack, "min-slack", 4, "Changes with less slack than this many minutes are flagged tight")
	cmd.Flags().StringVar(&via, "via", "", "Up to two stations to pass through, separated by ; (station names may contain commas)")
	cmd.Flags().StringVar(&date, "date", "", "Travel date, YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&at, "at", "", "Earliest departure time, hh:mm (default now)")
	return cmd
}
