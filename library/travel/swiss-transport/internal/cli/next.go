// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type nextView struct {
	From        string          `json:"from"`
	To          string          `json:"to"`
	Sort        string          `json:"sort"`
	Connections []connectionRow `json:"connections"`
}

func newNovelNextCmd(flags *rootFlags) *cobra.Command {
	var count int
	var modes string
	var sortBy string
	var via string
	var date string
	var at string

	cmd := &cobra.Command{
		Use:   "next <from> <to>",
		Short: "See the next few connections between two stations as one compact row each, with platform, delay, changes and crowding.",
		Long: strings.Trim(`
See the next few connections between two stations as one compact row each:
departure and arrival time, platform, current delay, duration, number of
changes, products and the railways' crowding forecast (1 low, 2 medium, 3 high).

Use this command for the next few departures between two stations right now.
Do NOT use this command for the final connection of the day; use 'last' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli next Winterthur "Zürich HB" --count 3
  swiss-transport-pp-cli next Bern Basel --sort crowd --agent
  swiss-transport-pp-cli next Lausanne Genève --modes train --at 17:30`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "from=Bern;to=Basel;--count=2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "next")
			}
			from, to, err := twoStationArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return err
			}
			if count < 1 || count > 16 {
				return usageErr(fmt.Errorf("--count must be between 1 and 16, got %d", count))
			}
			if sortBy != "time" && sortBy != "crowd" {
				return usageErr(fmt.Errorf("--sort must be time or crowd, got %q", sortBy))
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
				From: from, To: to, Via: via, Date: date, Time: at,
				Limit: count, Transportations: modes,
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(conns) == 0 {
				return noConnectionsErr(from, to)
			}
			rows := make([]connectionRow, 0, len(conns))
			for _, conn := range conns {
				rows = append(rows, newConnectionRow(conn))
			}
			if len(rows) > count {
				rows = rows[:count]
			}
			if sortBy == "crowd" {
				sort.SliceStable(rows, func(i, j int) bool {
					return intOr(rows[i].Capacity2nd, 9) < intOr(rows[j].Capacity2nd, 9)
				})
			}
			view := nextView{From: from, To: to, Sort: sortBy, Connections: rows}
			if len(rows) > 0 {
				view.From = rows[0].From
				view.To = rows[0].To
			}
			human := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				human = append(human, rowToMap(r))
			}
			return emitView(cmd, flags, view, human)
		},
	}
	cmd.Flags().IntVar(&count, "count", 3, "How many connections to show (1-16)")
	cmd.Flags().StringVar(&modes, "modes", "", "Only these means of transport, comma-separated: train,tram,ship,bus,cableway")
	cmd.Flags().StringVar(&sortBy, "sort", "time", "Order rows by departure time (time) or by lowest 2nd-class crowding forecast (crowd)")
	cmd.Flags().StringVar(&via, "via", "", "Up to two stations to pass through, separated by ; (station names may contain commas)")
	cmd.Flags().StringVar(&date, "date", "", "Travel date, YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&at, "at", "", "Earliest departure time, hh:mm (default now)")
	return cmd
}
