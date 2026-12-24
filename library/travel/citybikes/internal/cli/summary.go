// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: network health totals from one live station fetch.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type summaryView struct {
	Network            string   `json:"network"`
	NetworkName        string   `json:"network_name"`
	City               string   `json:"city"`
	Country            string   `json:"country"`
	Stations           int      `json:"stations"`
	FreeBikes          int      `json:"free_bikes"`
	EmptySlots         int      `json:"empty_slots"`
	EBikes             int      `json:"ebikes"`
	EmptyStations      int      `json:"empty_stations"`
	FullStations       int      `json:"full_stations"`
	OfflineStations    int      `json:"offline_stations"`
	UtilizationPct     *float64 `json:"bikes_docked_pct,omitempty"`
	StaleStations      int      `json:"stale_stations"`
	StaleAfter         string   `json:"stale_after"`
	FreeVehicles       int      `json:"free_floating_vehicles"`
	StationsNoDockInfo int      `json:"stations_without_dock_counts"`
}

func newNovelSummaryCmd(flags *rootFlags) *cobra.Command {
	var staleAfter time.Duration

	cmd := &cobra.Command{
		Use:   "summary [network_id]",
		Short: "Health totals for a network: bikes, free docks, empty and full stations, e-bikes, share of docks holding a bike, and stale stations.",
		Long: strings.Trim(`
Fetch one network live and total its stations: free bikes, empty docks, e-bikes,
online stations with no bikes (empty) or no docks (full), offline stations, the
share of online capacity holding a bike, and stations whose last update
(extra.last_updated, else the feed timestamp) is older than --stale-after.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli summary bicing --agent
  citybikes-pp-cli summary citi-bike-nyc --stale-after 2h`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "network_id=bicing"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[1]))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("network_id is required, e.g. 'summary bicing'"))
			}
			netID := strings.TrimSpace(args[0])
			if err := validNetworkID(netID); err != nil {
				return usageErr(err)
			}
			if staleAfter <= 0 {
				return usageErr(fmt.Errorf("--stale-after must be positive, e.g. 1h"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "summary")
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
			v := summaryView{Network: string(d.ID), NetworkName: d.Name, City: d.Location.City, Country: d.Location.Country, Stations: len(d.Stations), StaleAfter: staleAfter.String(), FreeVehicles: len(d.Vehicles)}
			now := time.Now().UTC()
			capacityKnown, bikesWithCapacity := 0, 0
			for _, s := range d.Stations {
				v.FreeBikes += s.FreeBikes
				v.EBikes += s.ebikes()
				if t := s.lastUpdated(); !t.IsZero() && now.Sub(t) > staleAfter {
					v.StaleStations++
				}
				if s.EmptySlots == nil {
					v.StationsNoDockInfo++
				} else {
					v.EmptySlots += *s.EmptySlots
				}
				// Offline stations and stations reporting zero capacity are
				// not "empty" or "full" in any useful sense.
				if !s.online() {
					v.OfflineStations++
					continue
				}
				if s.FreeBikes == 0 && s.docks() > 0 {
					v.EmptyStations++
				}
				if s.EmptySlots != nil {
					if *s.EmptySlots == 0 && s.FreeBikes > 0 {
						v.FullStations++
					}
					capacityKnown += s.FreeBikes + *s.EmptySlots
					bikesWithCapacity += s.FreeBikes
				}
			}
			if capacityKnown > 0 {
				pct := math.Round(float64(bikesWithCapacity)/float64(capacityKnown)*1000) / 10
				v.UtilizationPct = &pct
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				pct := "-"
				if v.UtilizationPct != nil {
					pct = strconv.FormatFloat(*v.UtilizationPct, 'f', 1, 64) + "%"
				}
				fmt.Fprintf(out, "%s (%s), %s %s\n", terminalText(out, v.NetworkName), terminalText(out, v.Network), terminalText(out, v.City), terminalText(out, v.Country))
				rows := [][]string{
					{"stations", strconv.Itoa(v.Stations)},
					{"free bikes", strconv.Itoa(v.FreeBikes)},
					{"empty docks", strconv.Itoa(v.EmptySlots)},
					{"e-bikes", strconv.Itoa(v.EBikes)},
					{"empty stations (0 bikes)", strconv.Itoa(v.EmptyStations)},
					{"full stations (0 docks)", strconv.Itoa(v.FullStations)},
					{"offline stations", strconv.Itoa(v.OfflineStations)},
					{"bikes docked", pct},
					{"stale stations (> " + v.StaleAfter + ")", strconv.Itoa(v.StaleStations)},
				}
				return flags.printTable(cmd, []string{"METRIC", "VALUE"}, rows)
			}
			return flags.printJSON(cmd, v)
		},
	}
	cmd.Flags().DurationVar(&staleAfter, "stale-after", time.Hour, "Count a station as stale when its last update is older than this")
	return cmd
}
