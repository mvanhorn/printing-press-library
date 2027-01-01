// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type boardJourney struct {
	tJourney
	Stop tStop `json:"stop"`
}

type delayEntry struct {
	Line      string `json:"line"`
	To        string `json:"to"`
	Scheduled string `json:"scheduled"`
	Platform  string `json:"platform,omitempty"`
	DelayMin  *int   `json:"delay_min"`
	Cancelled bool   `json:"cancelled"`
}

type delaysView struct {
	Station        string       `json:"station"`
	StationID      string       `json:"station_id,omitempty"`
	BoardType      string       `json:"board_type"`
	Total          int          `json:"total"`
	OnTime         int          `json:"on_time"`
	Late           int          `json:"late"`
	Cancelled      int          `json:"cancelled"`
	NoRealtime     int          `json:"no_realtime"`
	LateThreshold  int          `json:"late_threshold_min"`
	MedianDelayMin float64      `json:"median_delay_min"`
	MaxDelayMin    int          `json:"max_delay_min"`
	PunctualPct    *float64     `json:"punctual_pct"`
	Worst          []delayEntry `json:"worst"`
}

// summarizeBoard turns a stationboard into delay statistics. Journeys with no
// real-time data count toward total but not toward on_time/late.
func summarizeBoard(journeys []boardJourney, lateThreshold int, worstN int, cancelledOnly bool) delaysView {
	v := delaysView{LateThreshold: lateThreshold, Worst: []delayEntry{}}
	var delays []int
	entries := make([]delayEntry, 0, len(journeys))
	for _, j := range journeys {
		cancelled := j.Cancelled != nil && *j.Cancelled
		e := delayEntry{
			Line:      rideLabel(&j.tJourney),
			To:        j.To,
			Scheduled: clockOf(j.Stop.Departure),
			Platform:  j.Stop.platformNow(),
			DelayMin:  j.Stop.delayMinutes(),
			Cancelled: cancelled,
		}
		if e.Scheduled == "" {
			e.Scheduled = clockOf(j.Stop.Arrival)
		}
		v.Total++
		switch {
		case cancelled:
			v.Cancelled++
		case e.DelayMin == nil:
			v.NoRealtime++
		default:
			d := *e.DelayMin
			if d < 0 {
				d = 0
			}
			delays = append(delays, d)
			if d >= lateThreshold {
				v.Late++
			} else {
				v.OnTime++
			}
			if d > v.MaxDelayMin {
				v.MaxDelayMin = d
			}
		}
		entries = append(entries, e)
	}
	v.MedianDelayMin = median(delays)
	if n := v.OnTime + v.Late + v.Cancelled; n > 0 {
		pct := float64(v.OnTime) * 100 / float64(n)
		pct = float64(int(pct*10+0.5)) / 10
		v.PunctualPct = &pct
	}
	sort.SliceStable(entries, func(a, b int) bool {
		if entries[a].Cancelled != entries[b].Cancelled {
			return entries[a].Cancelled
		}
		return intOr(entries[a].DelayMin, -1) > intOr(entries[b].DelayMin, -1)
	})
	for _, e := range entries {
		if len(v.Worst) >= worstN {
			break
		}
		if cancelledOnly && !e.Cancelled {
			continue
		}
		if !e.Cancelled && intOr(e.DelayMin, 0) < lateThreshold {
			continue
		}
		v.Worst = append(v.Worst, e)
	}
	return v
}

func newNovelDelaysCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var modes string
	var cancelledOnly bool
	var lateThreshold int
	var worstN int
	var arrivals bool

	cmd := &cobra.Command{
		Use:   "delays <station>",
		Short: "Count on-time, late and cancelled departures at a station, with median and worst delays.",
		Long: strings.Trim(`
Reads the station's departure board (or arrival board with --arrivals),
including cancelled journeys, and sums it up: how many are on time, late
(delay at or above --late-threshold minutes) or cancelled, the median and
maximum delay, the punctual share, and the worst journeys.

Use this command for a summary of how late or disrupted a station is.
Do NOT use this command for the raw departure list; use 'stationboard' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli delays "Zürich HB"
  swiss-transport-pp-cli delays Bern --modes train --limit 60 --agent
  swiss-transport-pp-cli delays Olten --cancelled-only`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "station=Bern;--limit=30",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "delays")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("need a station name or id, e.g. delays \"Zürich HB\""))
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("got %d arguments; quote station names with spaces, e.g. delays \"Zürich HB\"", len(args)))
			}
			if lateThreshold < 1 {
				return usageErr(fmt.Errorf("--late-threshold must be at least 1 minute, got %d", lateThreshold))
			}
			if worstN < 0 {
				return usageErr(fmt.Errorf("--worst must be 0 or more, got %d", worstN))
			}
			if limit < 1 || limit > 300 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 300, got %d", limit))
			}
			station := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			path := "/v1/stationboard"
			if modes != "" {
				path = appendArrayQueryParam(path, "transportations[]", modes, "form", true)
			}
			params := map[string]string{"limit": strconv.Itoa(limit), "showCancelled": "1"}
			if isNumeric(station) {
				params["id"] = station
			} else {
				params["station"] = station
			}
			boardType := "departure"
			if arrivals {
				boardType = "arrival"
				params["type"] = "arrival"
			}
			data, err := c.Get(ctx, path, params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var board struct {
				Station      tStation       `json:"station"`
				Stationboard []boardJourney `json:"stationboard"`
			}
			if err := json.Unmarshal(data, &board); err != nil {
				return fmt.Errorf("parsing stationboard: %w", err)
			}
			if board.Station.Name == "" && len(board.Stationboard) == 0 {
				return notFoundErr(fmt.Errorf("no station board for %q; find the right name with: swiss-transport-pp-cli locations --query %q", station, station))
			}
			view := summarizeBoard(board.Stationboard, lateThreshold, worstN, cancelledOnly)
			view.Station = board.Station.Name
			view.StationID = board.Station.ID
			view.BoardType = boardType
			human := []map[string]any{}
			for _, e := range view.Worst {
				status := fmt.Sprintf("%+d", intOr(e.DelayMin, 0))
				if e.Cancelled {
					status = "cancelled"
				}
				human = append(human, map[string]any{"time": e.Scheduled, "line": e.Line, "to": e.To, "platform": e.Platform, "status": status})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				punct := "n/a"
				if view.PunctualPct != nil {
					punct = fmt.Sprintf("%.1f%%", *view.PunctualPct)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s (%s board, %d journeys): %d on time, %d late (>= %d min), %d cancelled, %d without real time; median delay %.1f min, max %d min, punctual %s\n",
					view.Station, view.BoardType, view.Total, view.OnTime, view.Late, view.LateThreshold, view.Cancelled, view.NoRealtime, view.MedianDelayMin, view.MaxDelayMin, punct)
				if len(human) == 0 {
					return nil
				}
				fmt.Fprintln(cmd.OutOrStdout())
				return printAutoTable(cmd.OutOrStdout(), human)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 40, "How many journeys of the board to read (1-300)")
	cmd.Flags().StringVar(&modes, "modes", "", "Only these means of transport, comma-separated: train,tram,ship,bus,cableway")
	cmd.Flags().BoolVar(&cancelledOnly, "cancelled-only", false, "List only cancelled journeys in worst")
	cmd.Flags().IntVar(&lateThreshold, "late-threshold", 3, "Minutes of delay from which a journey counts as late")
	cmd.Flags().IntVar(&worstN, "worst", 5, "How many of the worst journeys to list")
	cmd.Flags().BoolVar(&arrivals, "arrivals", false, "Summarize the arrival board instead of departures")
	return cmd
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
