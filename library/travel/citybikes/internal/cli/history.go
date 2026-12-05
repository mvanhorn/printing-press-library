// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: station availability over time from locally recorded snapshots.
// pp:data-source auto

package cli

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/store"

	"github.com/spf13/cobra"
)

type historyPoint struct {
	StationID   string `json:"station_id"`
	StationName string `json:"station_name"`
	ObservedAt  string `json:"observed_at"`
	FreeBikes   int    `json:"free_bikes"`
	EmptySlots  *int   `json:"empty_slots"`
	EBikes      int    `json:"ebikes"`
}

type historyHour struct {
	HourUTC       int      `json:"hour_utc"`
	Samples       int      `json:"samples"`
	MedianBikes   float64  `json:"median_free_bikes"`
	MedianDocks   *float64 `json:"median_empty_slots"`
	EmptySharePct float64  `json:"empty_share_pct"`
}

type historyView struct {
	Network string         `json:"network"`
	Station string         `json:"station,omitempty"`
	Since   string         `json:"since"`
	Samples int            `json:"samples"`
	Points  []historyPoint `json:"points"`
	ByHour  []historyHour  `json:"by_hour"`
	Note    string         `json:"note,omitempty"`
}

func median(vals []int) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]int(nil), vals...)
	sort.Ints(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return float64(s[m])
	}
	return float64(s[m-1]+s[m]) / 2
}

func newNovelHistoryCmd(flags *rootFlags) *cobra.Command {
	var station string
	var byHour bool
	var since time.Duration
	var limit int

	cmd := &cobra.Command{
		Use:   "history [network_id]",
		Short: "See how a station's bikes and docks changed over time, or its typical availability by hour of day, from snapshots this CLI records on each live fetch.",
		Long: strings.Trim(`
Read station snapshots recorded locally by 'stations', 'nearest', 'trip' and
'summary' (the CityBikes API keeps no history). When no snapshot exists for the
network, the id is checked against the network catalog (synced copy first) so
an unknown id fails with exit 3. Without --by-hour, print the
snapshot rows newest first. With --by-hour, print the median free bikes and
docks per UTC hour of day and the share of samples with no bikes.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli history bicing --by-hour --agent
  citybikes-pp-cli history velib --station 0003131bffcf527ba3a560fc46d38b6f --since 168h`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "network_id=bicing"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[1]))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("network_id is required, e.g. 'history bicing'"))
			}
			netID := strings.TrimSpace(args[0])
			if err := validNetworkID(netID); err != nil {
				return usageErr(err)
			}
			if since <= 0 {
				return usageErr(fmt.Errorf("--since must be positive, e.g. 24h or 168h"))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be zero or positive, got %d", limit))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "history")
			}
			cutoff := time.Now().UTC().Add(-since).Format(time.RFC3339)
			view := historyView{Network: netID, Station: station, Since: cutoff, Points: []historyPoint{}, ByHour: []historyHour{}}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			// With no snapshots at all for this network, check the id against
			// the network catalog (synced copy first): an unknown id exits 3,
			// a real network that was never fetched gets an empty result.
			neverRecorded := func() error {
				if nets, _, err := loadNetworkCatalog(ctx, cmd, flags); err == nil && len(nets) > 0 {
					known := false
					for _, n := range nets {
						if string(n.ID) == netID {
							known = true
							break
						}
					}
					if !known {
						return notFoundErr(fmt.Errorf("unknown network %q (find ids with 'networks find --city <name>')", netID))
					}
				}
				view.Note = "no snapshots recorded yet; run 'stations " + netID + "' (or summary, nearest, trip) to record one"
				if wantsHumanTable(cmd.OutOrStdout(), flags) {
					out := cmd.OutOrStdout()
					fmt.Fprintln(out, terminalText(out, view.Note))
					return nil
				}
				return flags.printJSON(cmd, view)
			}
			dbPath := defaultDBPath("citybikes-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				return neverRecorded()
			}
			db, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening local store: %w", err)
			}
			defer db.Close()
			q := `SELECT station_id, COALESCE(station_name, ''), observed_at, free_bikes, empty_slots, ebikes
				FROM station_snapshots WHERE network_id = ? AND observed_at >= ?`
			qargs := []any{netID, cutoff}
			if station != "" {
				q += ` AND station_id = ?`
				qargs = append(qargs, station)
			}
			q += ` ORDER BY observed_at DESC`
			if !byHour && limit > 0 {
				q += ` LIMIT ?`
				qargs = append(qargs, limit)
			}
			rows, err := db.DB().QueryContext(ctx, q, qargs...)
			if err != nil {
				if strings.Contains(err.Error(), "no such table") {
					return neverRecorded()
				}
				return fmt.Errorf("reading snapshots: %w", err)
			}
			points := []historyPoint{}
			for rows.Next() {
				var p historyPoint
				var docks *int
				if err := rows.Scan(&p.StationID, &p.StationName, &p.ObservedAt, &p.FreeBikes, &docks, &p.EBikes); err != nil {
					_ = rows.Close()
					return fmt.Errorf("reading snapshots: %w", err)
				}
				p.EmptySlots = docks
				points = append(points, p)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return fmt.Errorf("reading snapshots: %w", err)
			}
			_ = rows.Close()
			view.Samples = len(points)
			if len(points) == 0 {
				var any int
				if err := db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM station_snapshots WHERE network_id = ?`, netID).Scan(&any); err != nil {
					return fmt.Errorf("reading snapshots: %w", err)
				}
				if any == 0 {
					return neverRecorded()
				}
				view.Note = "no snapshots in this window; widen --since or run 'stations " + netID + "' to record one"
			}
			if byHour {
				type bucket struct {
					bikes, docks []int
					empty        int
				}
				buckets := map[int]*bucket{}
				for _, p := range points {
					t, err := time.Parse(time.RFC3339, p.ObservedAt)
					if err != nil {
						continue
					}
					b := buckets[t.UTC().Hour()]
					if b == nil {
						b = &bucket{}
						buckets[t.UTC().Hour()] = b
					}
					b.bikes = append(b.bikes, p.FreeBikes)
					if p.EmptySlots != nil {
						b.docks = append(b.docks, *p.EmptySlots)
					}
					if p.FreeBikes == 0 {
						b.empty++
					}
				}
				for h := 0; h < 24; h++ {
					b := buckets[h]
					if b == nil {
						continue
					}
					hh := historyHour{HourUTC: h, Samples: len(b.bikes), MedianBikes: median(b.bikes), EmptySharePct: float64(int(float64(b.empty)/float64(len(b.bikes))*1000+0.5)) / 10}
					if len(b.docks) > 0 {
						md := median(b.docks)
						hh.MedianDocks = &md
					}
					view.ByHour = append(view.ByHour, hh)
				}
			} else {
				if limit > 0 && len(points) > limit {
					points = points[:limit]
				}
				view.Points = points
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				if view.Note != "" {
					fmt.Fprintln(out, terminalText(out, view.Note))
				}
				if byHour {
					table := make([][]string, 0, len(view.ByHour))
					for _, h := range view.ByHour {
						docks := "-"
						if h.MedianDocks != nil {
							docks = strconv.FormatFloat(*h.MedianDocks, 'f', 1, 64)
						}
						table = append(table, []string{strconv.Itoa(h.HourUTC), strconv.Itoa(h.Samples), strconv.FormatFloat(h.MedianBikes, 'f', 1, 64), docks, strconv.FormatFloat(h.EmptySharePct, 'f', 1, 64)})
					}
					return flags.printTable(cmd, []string{"HOUR_UTC", "SAMPLES", "MEDIAN_BIKES", "MEDIAN_DOCKS", "EMPTY_PCT"}, table)
				}
				table := make([][]string, 0, len(view.Points))
				for _, p := range view.Points {
					docks := "-"
					if p.EmptySlots != nil {
						docks = strconv.Itoa(*p.EmptySlots)
					}
					table = append(table, []string{p.ObservedAt, p.StationName, strconv.Itoa(p.FreeBikes), docks})
				}
				return flags.printTable(cmd, []string{"OBSERVED_AT", "STATION", "BIKES", "DOCKS"}, table)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&station, "station", "", "Only this station id (from 'stations <network>')")
	cmd.Flags().BoolVar(&byHour, "by-hour", false, "Aggregate into median bikes and docks per UTC hour of day")
	cmd.Flags().DurationVar(&since, "since", 7*24*time.Hour, "Only snapshots newer than this, e.g. 24h or 168h")
	cmd.Flags().IntVar(&limit, "limit", 100, "Maximum snapshot rows to return without --by-hour (0 for all)")
	return cmd
}
