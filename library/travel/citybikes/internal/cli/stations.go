// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: flat, sortable live station rows for one network.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type stationRow struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	FreeBikes  int     `json:"free_bikes"`
	EmptySlots *int    `json:"empty_slots"`
	EBikes     int     `json:"ebikes"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	Timestamp  string  `json:"timestamp"`
}

type stationsView struct {
	Network       string       `json:"network"`
	NetworkName   string       `json:"network_name"`
	TotalStations int          `json:"total_stations"`
	Matched       int          `json:"matched"`
	Stations      []stationRow `json:"stations"`
}

func newStationsCmd(flags *rootFlags) *cobra.Command {
	var name string
	var minBikes, minDocks, limit int
	var sortBy string

	cmd := &cobra.Command{
		Use:   "stations [network_id]",
		Short: "List a network's stations with live free bikes and empty docks, filtered and sorted",
		Long: strings.Trim(`
List every station in one bike-share network as flat rows with live free bikes,
empty docks and e-bikes. Filter by station name and minimum bikes or docks, and
sort by bikes, docks or name. Each call records a snapshot for 'history'.

Use this command to browse a known network's stations by availability.
Do NOT use it to find the closest stations to a point; use 'nearest' instead.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli stations bicing --min-bikes 3 --limit 10
  citybikes-pp-cli stations velib --name "gare" --sort docks
  citybikes-pp-cli stations divvy --agent --select stations.name,stations.free_bikes`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "network_id=bicing;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[1]))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("network_id is required, e.g. 'stations bicing' (find ids with 'networks find --city <name>')"))
			}
			netID := strings.TrimSpace(args[0])
			if err := validNetworkID(netID); err != nil {
				return usageErr(err)
			}
			if minBikes < 0 || minDocks < 0 || limit < 0 {
				return usageErr(fmt.Errorf("--min-bikes, --min-docks, and --limit must be zero or positive"))
			}
			switch sortBy {
			case "bikes", "docks", "name":
			default:
				return usageErr(fmt.Errorf("--sort must be bikes, docks, or name, got %q", sortBy))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stations")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			d, err := fetchNetworkDetail(ctx, c, netID, cmd.ErrOrStderr())
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			needle := strings.ToLower(strings.TrimSpace(name))
			rows := make([]stationRow, 0, len(d.Stations))
			for _, s := range d.Stations {
				if needle != "" && !strings.Contains(strings.ToLower(s.Name), needle) {
					continue
				}
				if s.FreeBikes < minBikes || s.docks() < minDocks {
					continue
				}
				rows = append(rows, stationRow{ID: string(s.ID), Name: s.Name, FreeBikes: s.FreeBikes, EmptySlots: s.EmptySlots, EBikes: s.ebikes(), Latitude: s.Latitude, Longitude: s.Longitude, Timestamp: displayTimestamp(s.Timestamp)})
			}
			sort.SliceStable(rows, func(i, j int) bool {
				switch sortBy {
				case "docks":
					di, dj := 0, 0
					if rows[i].EmptySlots != nil {
						di = *rows[i].EmptySlots
					}
					if rows[j].EmptySlots != nil {
						dj = *rows[j].EmptySlots
					}
					return di > dj
				case "name":
					return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
				default:
					return rows[i].FreeBikes > rows[j].FreeBikes
				}
			})
			matched := len(rows)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			view := stationsView{Network: string(d.ID), NetworkName: d.Name, TotalStations: len(d.Stations), Matched: matched, Stations: rows}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s (%s): %d of %d stations match\n", terminalText(out, d.Name), terminalText(out, string(d.ID)), matched, len(d.Stations))
				table := make([][]string, 0, len(rows))
				for _, r := range rows {
					docks := "-"
					if r.EmptySlots != nil {
						docks = strconv.Itoa(*r.EmptySlots)
					}
					table = append(table, []string{r.Name, strconv.Itoa(r.FreeBikes), docks, strconv.Itoa(r.EBikes)})
				}
				return flags.printTable(cmd, []string{"STATION", "BIKES", "DOCKS", "EBIKES"}, table)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Only stations whose name contains this text (case-insensitive)")
	cmd.Flags().IntVar(&minBikes, "min-bikes", 0, "Only stations with at least this many free bikes")
	cmd.Flags().IntVar(&minDocks, "min-docks", 0, "Only stations with at least this many empty docks")
	cmd.Flags().StringVar(&sortBy, "sort", "bikes", "Sort order: bikes, docks, or name")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum stations to return (0 for all)")
	return cmd
}
