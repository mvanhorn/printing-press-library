// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/store"

	"github.com/spf13/cobra"
)

// seenResources are the synced special lists the seen log reads.
var seenResources = []string{"military", "ladd", "pia"}

type seenRow struct {
	Hex        string   `json:"hex"`
	Lists      []string `json:"lists"`
	Flight     string   `json:"flight,omitempty"`
	Reg        string   `json:"registration,omitempty"`
	Type       string   `json:"type,omitempty"`
	Flags      []string `json:"flags"`
	LastSynced string   `json:"last_synced"`
}

func newNovelSeenCmd(flags *rootFlags) *cobra.Command {
	var sinceStr, typeFilter, flagFilter string
	var limit int
	cmd := &cobra.Command{
		Use:   "seen",
		Short: "Review which military, LADD and PIA airframes your synced snapshots recorded, and when each was last recorded.",
		Long: strings.Trim(`
Reads the local store only. Run 'adsb-lol-pp-cli sync --resources military,ladd,pia'
to record the current special lists; each sync refreshes the snapshot time for
every airframe on them. Live positions are not served from here: use the live
commands for where an aircraft is now.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli seen --since 7d --agent
  adsb-lol-pp-cli seen --flag military --type C17`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			var cutoff time.Time
			if sinceStr != "" {
				d, err := cliutil.ParseDurationLoose(sinceStr)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("--since must be a duration like 24h or 7d, got %q", sinceStr))
				}
				cutoff = time.Now().UTC().Add(-d)
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (all) or a positive number, got %d", limit))
			}
			flagFilter = strings.ToLower(strings.TrimSpace(flagFilter))
			switch flagFilter {
			case "", "military", "interesting", "pia", "ladd":
			default:
				return usageErr(fmt.Errorf("--flag must be military, interesting, pia or ladd, got %q", flagFilter))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "seen")
			}
			dbPath := defaultDBPath("adsb-lol-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: adsb-lol-pp-cli sync --resources military,ladd,pia\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]seenRow, 0), flags)
				}
				return nil
			}
			db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			if db == nil {
				return printJSONFiltered(cmd.OutOrStdout(), make([]seenRow, 0), flags)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "") {
				hintIfStale(cmd, db, "", flags.maxAge)
			}
			type rawRow struct {
				id, rtype, data, synced string
			}
			raws := make([]rawRow, 0)
			rows, err := db.DB().QueryContext(cmd.Context(),
				`SELECT id, resource_type, data, COALESCE(synced_at, '') FROM resources WHERE resource_type IN (?, ?, ?)`,
				seenResources[0], seenResources[1], seenResources[2])
			if err != nil {
				return fmt.Errorf("querying local store: %w", err)
			}
			for rows.Next() {
				var id, rtype, data sql.NullString
				var synced string
				if err := rows.Scan(&id, &rtype, &data, &synced); err != nil {
					_ = rows.Close()
					return fmt.Errorf("reading local store: %w", err)
				}
				raws = append(raws, rawRow{id.String, rtype.String, data.String, synced})
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return fmt.Errorf("reading local store: %w", err)
			}
			_ = rows.Close()

			byHex := map[string]*seenRow{}
			lastSyncedAt := map[string]time.Time{}
			dbFlags := map[string]int{}
			for _, r := range raws {
				var a adsbAircraft
				if json.Unmarshal([]byte(r.data), &a) != nil {
					continue
				}
				hex := strings.ToLower(cleanRemote(a.Hex))
				if hex == "" {
					hex = strings.ToLower(cleanRemote(r.id))
				}
				syncedAt, perr := parseStoreTime(r.synced)
				if !cutoff.IsZero() && (perr != nil || syncedAt.Before(cutoff)) {
					continue
				}
				row, ok := byHex[hex]
				if !ok {
					row = &seenRow{Hex: hex, Lists: []string{}}
					byHex[hex] = row
				}
				dbFlags[hex] |= a.DBFlags
				if !containsString(row.Lists, r.rtype) {
					row.Lists = append(row.Lists, r.rtype)
				}
				if f := cleanRemote(a.Flight); f != "" {
					row.Flight = f
				}
				if v := cleanRemote(a.Reg); v != "" {
					row.Reg = v
				}
				if v := cleanRemote(a.Type); v != "" {
					row.Type = v
				}
				if perr == nil {
					syncedUTC := syncedAt.UTC()
					if prev, has := lastSyncedAt[hex]; !has || syncedUTC.After(prev) {
						lastSyncedAt[hex] = syncedUTC
						row.LastSynced = syncedUTC.Format(time.RFC3339)
					}
				}
			}
			out := make([]seenRow, 0, len(byHex))
			for hex, r := range byHex {
				r.Flags = decodeDBFlags(dbFlags[hex])
				if typeFilter != "" && !strings.EqualFold(r.Type, typeFilter) {
					continue
				}
				if flagFilter != "" && !containsString(r.Flags, flagFilter) && !containsString(r.Lists, flagFilter) {
					continue
				}
				sort.Strings(r.Lists)
				out = append(out, *r)
			}
			sort.Slice(out, func(i, j int) bool {
				ti, oki := lastSyncedAt[out[i].Hex]
				tj, okj := lastSyncedAt[out[j].Hex]
				if oki != okj {
					return oki
				}
				if !ti.Equal(tj) {
					return ti.After(tj)
				}
				return out[i].Hex < out[j].Hex
			})
			if limit > 0 && len(out) > limit {
				out = out[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			if len(out) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No matching airframes in the local store.")
				return nil
			}
			table := make([]map[string]any, 0, len(out))
			for _, r := range out {
				table = append(table, map[string]any{"hex": r.Hex, "lists": strings.Join(r.Lists, ","),
					"reg": r.Reg, "type": r.Type, "last_synced": tableTime(r.LastSynced)})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&sinceStr, "since", "", "Only airframes recorded within this window (e.g. 24h, 7d)")
	cmd.Flags().StringVar(&typeFilter, "type", "", "Only this ICAO type code, e.g. C17")
	cmd.Flags().StringVar(&flagFilter, "flag", "", "Only airframes with this flag: military, interesting, pia or ladd")
	cmd.Flags().IntVar(&limit, "limit", 100, "Maximum rows to return (0 for all)")
	return cmd
}

func parseStoreTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized time %q", s)
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
