// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: local watchlist of games with target prices.
// The parent, 'watch list', and 'watch rm' read/write only the local store;
// 'watch add' and 'watch check' (watch_check.go) also call the live API.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/store"
)

const watchSchema = `
CREATE TABLE IF NOT EXISTS cheapshark_watchlist (
	game_id   TEXT PRIMARY KEY,
	title     TEXT NOT NULL DEFAULT '',
	target    REAL,
	added_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cheapshark_watch_snapshots (
	game_id       TEXT NOT NULL,
	checked_at    TEXT NOT NULL,
	price         REAL NOT NULL,
	store_id      TEXT NOT NULL DEFAULT '',
	cheapest_ever REAL,
	PRIMARY KEY (game_id, checked_at)
);`

type watchEntry struct {
	GameID      string   `json:"gameID"`
	Title       string   `json:"title"`
	Target      *float64 `json:"target"`
	AddedAt     string   `json:"addedAt"`
	LastPrice   *float64 `json:"lastPrice,omitempty"`
	LastChecked string   `json:"lastChecked,omitempty"`
}

func watchDBPath(dbPath string) string {
	if dbPath != "" {
		return dbPath
	}
	return defaultDBPath("cheapshark-pp-cli")
}

func openWatchStore(ctx context.Context, dbPath string) (*store.Store, error) {
	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening local store %s: %w", dbPath, err)
	}
	if _, err := db.DB().ExecContext(ctx, watchSchema); err != nil {
		_ = db.Close() // best effort; the schema error is the one worth reporting
		return nil, fmt.Errorf("creating watchlist tables: %w", err)
	}
	return db, nil
}

// scanWatchlistRows reads every watchlist row and closes the result set
// before returning, so callers can issue follow-up queries safely.
func scanWatchlistRows(ctx context.Context, db *sql.DB) ([]watchEntry, error) {
	rows, err := db.QueryContext(ctx, `SELECT game_id, title, target, added_at FROM cheapshark_watchlist ORDER BY added_at, game_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	entries := []watchEntry{}
	for rows.Next() {
		var e watchEntry
		var target sql.NullFloat64
		if err := rows.Scan(&e.GameID, &e.Title, &target, &e.AddedAt); err != nil {
			return nil, err
		}
		if target.Valid {
			v := target.Float64
			e.Target = &v
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

// loadWatchlist drains the watchlist rows first, then looks up each entry's
// latest snapshot, so no query runs while another result set is open.
func loadWatchlist(ctx context.Context, db *sql.DB) ([]watchEntry, error) {
	entries, err := scanWatchlistRows(ctx, db)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		var price float64
		var at string
		err := db.QueryRowContext(ctx, `SELECT price, checked_at FROM cheapshark_watch_snapshots WHERE game_id = ? ORDER BY checked_at DESC LIMIT 1`, entries[i].GameID).Scan(&price, &at)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		p := price
		entries[i].LastPrice = &p
		entries[i].LastChecked = at
	}
	return entries, nil
}

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Keep a local list of games with target prices and check them all in one pass, with the change since your last check.",
		Long: strings.Trim(`
A watchlist of CheapShark games with optional target prices, stored in the
local SQLite database. 'watch check' looks every entry up in batches of 25 and
flags games at or below target or at their all-time low, recording a price
snapshot each time you run it. Nothing is sent to CheapShark's email alerts.

Use 'watch check' for games saved with target prices.
Do NOT use it for an ad hoc list of games; use 'compare' instead.`, "\n"),
		Example: strings.Trim(`
  cheapshark-pp-cli watch add 36 --target 5
  cheapshark-pp-cli watch add "hades" --target 10
  cheapshark-pp-cli watch check --agent
  cheapshark-pp-cli watch list`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.PersistentFlags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	cmd.AddCommand(newWatchListCmd(flags, &dbPath))
	cmd.AddCommand(newWatchRmCmd(flags, &dbPath))
	cmd.AddCommand(newWatchAddCmd(flags, &dbPath))
	cmd.AddCommand(newWatchCheckCmd(flags, &dbPath))
	return cmd
}

func newWatchListCmd(flags *rootFlags, dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:         "list",
		Short:       "Show watched games with their targets and last checked price",
		Example:     "  cheapshark-pp-cli watch list --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch list")
			}
			path := watchDBPath(*dbPath)
			if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "watchlist is empty; add a game with: cheapshark-pp-cli watch add <gameID-or-title> --target <usd>\n")
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), []watchEntry{}, flags)
				}
				return nil
			}
			db, err := openWatchStore(cmd.Context(), path)
			if err != nil {
				return err
			}
			defer db.Close()
			entries, err := loadWatchlist(cmd.Context(), db.DB())
			if err != nil {
				return err
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(entries) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "Watchlist is empty.")
					return nil
				}
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "GAME ID\tTITLE\tTARGET\tLAST PRICE\tLAST CHECKED")
				for _, e := range entries {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", termSafe(e.GameID), termSafe(e.Title), fmtOptPrice(e.Target), fmtOptPrice(e.LastPrice), e.LastChecked)
				}
				return tw.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), entries, flags)
		},
	}
}

func fmtOptPrice(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("$%.2f", *p)
}

func newWatchRmCmd(flags *rootFlags, dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:         "rm [gameID]",
		Short:       "Remove a game from the watchlist (and its snapshots)",
		Example:     "  cheapshark-pp-cli watch rm 36",
		Annotations: map[string]string{"pp:data-source": "local", "pp:happy-args": "game=36"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch rm")
			}
			if len(args) == 0 || !isNumericID(strings.TrimSpace(args[0])) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a numeric CheapShark gameID argument is required (see 'watch list')"))
			}
			id := strings.TrimSpace(args[0])
			result := map[string]any{"gameID": id, "removed": false}
			path := watchDBPath(*dbPath)
			if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			db, err := openWatchStore(cmd.Context(), path)
			if err != nil {
				return err
			}
			defer db.Close()
			res, err := db.DB().ExecContext(cmd.Context(), `DELETE FROM cheapshark_watchlist WHERE game_id = ?`, id)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			if _, err := db.DB().ExecContext(cmd.Context(), `DELETE FROM cheapshark_watch_snapshots WHERE game_id = ?`, id); err != nil {
				return err
			}
			result["removed"] = n > 0
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if n > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "Removed gameID %s from the watchlist.\n", id)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "gameID %s was not on the watchlist.\n", id)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), result, flags)
		},
	}
}

func nowStamp() string { return time.Now().UTC().Format(time.RFC3339) }
