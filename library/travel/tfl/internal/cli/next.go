// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type nextArrival struct {
	Line        string `json:"line"`
	Mode        string `json:"mode"`
	Platform    string `json:"platform"`
	Destination string `json:"destination"`
	Direction   string `json:"direction,omitempty"`
	Minutes     int    `json:"minutes"`
	Expected    string `json:"expected"`
	StopID      string `json:"stop_id"`
	Station     string `json:"station"`
	seconds     int
}

type nextView struct {
	Query    string        `json:"query"`
	StopID   string        `json:"stop_id"`
	StopName string        `json:"stop_name"`
	Arrivals []nextArrival `json:"arrivals"`
}

func newNovelNextCmd(flags *rootFlags) *cobra.Command {
	var flagLine string
	var flagModes string
	var flagDirection string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "next [stop]",
		Short: "Next trains or buses at a stop, by station name or naptan id",
		Long: `Use this command for upcoming arrivals at a stop you know by name. Do NOT use it to list arrivals for a whole line across all stops; use 'line arrivals' instead.

The name is resolved with TfL's stop search (hub stations such as King's Cross
are expanded to their tube and rail platforms), then arrivals are returned as
compact rows sorted by minutes until arrival.`,
		Example: strings.Trim(`
  tfl-pp-cli next "oxford circus" --line victoria --limit 5 --agent
  tfl-pp-cli next 940GZZLUOXC --json --select line,destination,minutes`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "stop=oxford circus;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "next")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a stop name or naptan id is required, e.g. tfl-pp-cli next \"oxford circus\""))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			if query == "." || query == ".." {
				return usageErr(fmt.Errorf("%q is not a stop name", query))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := nextView{Query: query, Arrivals: make([]nextArrival, 0)}
			if looksLikeStopID(query) {
				view.StopID = strings.ToUpper(query)
			} else {
				matches, err := searchStops(ctx, c, query, flagModes)
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				if len(matches) == 0 {
					return notFoundErr(fmt.Errorf("no stop matched %q; try a different spelling or pass a naptan id like 940GZZLUOXC", query))
				}
				view.StopID = matches[0].ID
				view.StopName = matches[0].Name
			}
			ids, err := expandHub(ctx, c, view.StopID)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			if len(ids) == 0 {
				return notFoundErr(fmt.Errorf("%s has no station-level stops with arrivals; pass a child naptan id or add --modes bus", view.StopID))
			}
			for _, id := range ids {
				data, err := c.GetNoCache(ctx, "/StopPoint/"+url.PathEscape(id)+"/Arrivals", nil)
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				var raw []struct {
					LineID          string `json:"lineId"`
					LineName        string `json:"lineName"`
					ModeName        string `json:"modeName"`
					PlatformName    string `json:"platformName"`
					DestinationName string `json:"destinationName"`
					Towards         string `json:"towards"`
					Direction       string `json:"direction"`
					TimeToStation   int    `json:"timeToStation"`
					ExpectedArrival string `json:"expectedArrival"`
					NaptanID        string `json:"naptanId"`
					StationName     string `json:"stationName"`
				}
				if err := json.Unmarshal(data, &raw); err != nil {
					return fmt.Errorf("parsing arrivals for %s: %w", id, err)
				}
				for _, a := range raw {
					if flagLine != "" && !strings.EqualFold(a.LineID, flagLine) && !strings.EqualFold(a.LineName, flagLine) {
						continue
					}
					if flagDirection != "" && !strings.EqualFold(a.Direction, flagDirection) {
						continue
					}
					dest := a.DestinationName
					if dest == "" {
						dest = a.Towards
					}
					if view.StopName == "" {
						view.StopName = a.StationName
					}
					view.Arrivals = append(view.Arrivals, nextArrival{
						Line: a.LineName, Mode: a.ModeName, Platform: a.PlatformName, Destination: dest,
						Direction: a.Direction, Minutes: a.TimeToStation / 60, Expected: a.ExpectedArrival,
						StopID: a.NaptanID, Station: a.StationName, seconds: a.TimeToStation,
					})
				}
			}
			sort.SliceStable(view.Arrivals, func(i, j int) bool { return view.Arrivals[i].seconds < view.Arrivals[j].seconds })
			if len(view.Arrivals) > flagLimit {
				view.Arrivals = view.Arrivals[:flagLimit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", view.StopName, view.StopID)
			if len(view.Arrivals) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No arrivals predicted right now.")
				return nil
			}
			for _, a := range view.Arrivals {
				fmt.Fprintf(cmd.OutOrStdout(), "%3d min  %-14s %-28s %s\n", a.Minutes, a.Line, a.Destination, a.Platform)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagLine, "line", "", "Only show arrivals for this line id or name (e.g. victoria, 73)")
	cmd.Flags().StringVar(&flagModes, "modes", "", "Restrict stop name search to these modes (e.g. tube,bus)")
	cmd.Flags().StringVar(&flagDirection, "direction", "", "Only show arrivals in this direction (inbound or outbound)")
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Maximum arrivals to return")
	return cmd
}
