// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel commands: 'watch add' and 'watch check' call the live
// CheapShark API and record results in the local watchlist tables.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newWatchAddCmd(flags *rootFlags, dbPath *string) *cobra.Command {
	var target float64
	cmd := &cobra.Command{
		Use:   "add [gameID-or-title]",
		Short: "Add a game to the watchlist, optionally with a target price in USD",
		Example: strings.Trim(`
  cheapshark-pp-cli watch add 36 --target 5
  cheapshark-pp-cli watch add "hades" --target 10`, "\n"),
		Annotations: map[string]string{"pp:data-source": "live", "pp:happy-args": "game=36;--target=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch add")
			}
			input := strings.TrimSpace(strings.Join(args, " "))
			if input == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a gameID or title argument is required"))
			}
			if cmd.Flags().Changed("target") && target < 0 {
				return usageErr(fmt.Errorf("--target must be >= 0"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			gameID, title := input, ""
			if isNumericID(input) {
				g, err := fetchGame(ctx, c, input)
				if isNotFound(err) {
					return notFoundErr(fmt.Errorf("no game with gameID %s", input))
				}
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				title = g.Info.Title
				if title == "" {
					return notFoundErr(fmt.Errorf("no game with gameID %s", input))
				}
			} else {
				hits, err := searchGames(ctx, c, input, "", 10)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				best, ok := bestMatch(hits, input)
				if !ok {
					return notFoundErr(fmt.Errorf("no game found for %q", input))
				}
				gameID, title = best.GameID, best.External
			}
			db, err := openWatchStore(ctx, watchDBPath(*dbPath))
			if err != nil {
				return err
			}
			defer db.Close()
			var targetArg any
			if cmd.Flags().Changed("target") {
				targetArg = target
			}
			_, err = db.DB().ExecContext(ctx, `INSERT INTO cheapshark_watchlist (game_id, title, target, added_at) VALUES (?, ?, ?, ?)
				ON CONFLICT(game_id) DO UPDATE SET title = excluded.title, target = COALESCE(excluded.target, cheapshark_watchlist.target)`,
				gameID, title, targetArg, nowStamp())
			if err != nil {
				return fmt.Errorf("saving watchlist entry: %w", err)
			}
			result := map[string]any{"gameID": gameID, "title": title, "target": targetArg, "added": true}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				msg := fmt.Sprintf("Watching %s (gameID %s)", title, gameID)
				if targetArg != nil {
					msg += fmt.Sprintf(" with target $%.2f", target)
				}
				fmt.Fprintln(cmd.OutOrStdout(), msg+".")
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), result, flags)
		},
	}
	cmd.Flags().Float64Var(&target, "target", 0, "Target price in USD; 'watch check' flags the game when any store is at or below it")
	return cmd
}

type watchCheckRow struct {
	GameID        string   `json:"gameID"`
	Title         string   `json:"title"`
	Target        *float64 `json:"target"`
	Price         float64  `json:"price"`
	Store         string   `json:"store"`
	CheapestEver  float64  `json:"cheapestEver"`
	AtAllTimeLow  bool     `json:"atAllTimeLow"`
	HitTarget     bool     `json:"hitTarget"`
	PreviousPrice *float64 `json:"previousPrice"`
	Change        *float64 `json:"change"`
	Link          string   `json:"link"`
}

type watchCheckView struct {
	Checked  int              `json:"checked"`
	Hits     int              `json:"hits"`
	Games    []watchCheckRow  `json:"games"`
	Failures []compareFailure `json:"fetch_failures,omitempty"`
	Note     string           `json:"note,omitempty"`
	Currency string           `json:"currency"`
}

func newWatchCheckCmd(flags *rootFlags, dbPath *string) *cobra.Command {
	var onlyHits bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check every watched game's current price against its target and all-time low",
		Long: strings.Trim(`
Look up every watched game (batched 25 per request), flag games at or below
their target or at their all-time low, save a price snapshot, and report the
change since the previous check.

Use 'watch check' for games saved with target prices.
Do NOT use it for an ad hoc list of games; use 'compare' instead.`, "\n"),
		Example: strings.Trim(`
  cheapshark-pp-cli watch check
  cheapshark-pp-cli watch check --hits --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch check")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			view := watchCheckView{Games: []watchCheckRow{}, Currency: "USD"}
			db, err := openWatchStore(ctx, watchDBPath(*dbPath))
			if err != nil {
				return err
			}
			defer db.Close()
			entries, err := loadWatchlist(ctx, db.DB())
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				view.Note = "watchlist is empty; add games with 'watch add <gameID-or-title> --target <usd>'"
				if wantsHumanTable(cmd.OutOrStdout(), flags) {
					fmt.Fprintln(cmd.OutOrStdout(), "Watchlist is empty. Add games with: cheapshark-pp-cli watch add <gameID-or-title> --target <usd>")
					return nil
				}
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			stores, err := loadStoreDirectory(ctx, c)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			stamp := nowStamp()
			for start := 0; start < len(entries); start += maxBatchGames {
				end := start + maxBatchGames
				if end > len(entries) {
					end = len(entries)
				}
				batch := entries[start:end]
				ids := make([]string, 0, len(batch))
				for _, e := range batch {
					ids = append(ids, e.GameID)
				}
				games, err := c.GetNoCache(ctx, "/games", map[string]string{"ids": strings.Join(ids, ",")})
				if err != nil && isNotFound(err) {
					games, err = []byte("[]"), nil
				}
				if err != nil {
					if isRateLimited(err) {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					for _, e := range batch {
						view.Failures = append(view.Failures, compareFailure{Input: e.GameID, Error: err.Error()})
					}
					continue
				}
				details, err := decodeGamesMap(games)
				if err != nil {
					return err
				}
				for _, e := range batch {
					g := details[e.GameID]
					if g == nil || len(g.Deals) == 0 {
						view.Failures = append(view.Failures, compareFailure{Input: e.GameID, Error: "no current deals returned"})
						continue
					}
					r, ok := buildCompareRow(e.GameID, e.GameID, g, stores)
					if !ok {
						view.Failures = append(view.Failures, compareFailure{Input: e.GameID, Error: "no usable price returned"})
						continue
					}
					row := watchCheckRow{GameID: e.GameID, Title: r.Title, Target: e.Target, Price: r.Price, Store: r.CheapestStore,
						CheapestEver: r.CheapestEver, AtAllTimeLow: r.AtAllTimeLow, PreviousPrice: e.LastPrice, Link: r.Link}
					if row.Title == "" {
						row.Title = e.Title
					}
					if e.Target != nil && r.Price <= *e.Target {
						row.HitTarget = true
					}
					if e.LastPrice != nil {
						d := round2(r.Price - *e.LastPrice)
						row.Change = &d
					}
					if _, err := db.DB().ExecContext(ctx, `INSERT OR REPLACE INTO cheapshark_watch_snapshots (game_id, checked_at, price, store_id, cheapest_ever) VALUES (?, ?, ?, ?, ?)`,
						e.GameID, stamp, r.Price, r.StoreID, nullableFloat(r.CheapestEver)); err != nil {
						return fmt.Errorf("saving snapshot: %w", err)
					}
					view.Checked++
					if row.HitTarget || row.AtAllTimeLow {
						view.Hits++
					}
					if onlyHits && !row.HitTarget && !row.AtAllTimeLow {
						continue
					}
					view.Games = append(view.Games, row)
				}
			}
			if len(view.Failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d watched games could not be checked\n", len(view.Failures), len(entries))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "Checked %d games, %d at target or all-time low.\n\n", view.Checked, view.Hits)
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "\tGAME\tPRICE\tSTORE\tTARGET\tLOW\tCHANGE")
				for _, r := range view.Games {
					flag := ""
					if r.HitTarget {
						flag = "TARGET"
					} else if r.AtAllTimeLow {
						flag = "LOW"
					}
					change := "-"
					if r.Change != nil {
						change = strconv.FormatFloat(*r.Change, 'f', 2, 64)
						if *r.Change > 0 {
							change = "+" + change
						}
					}
					fmt.Fprintf(tw, "%s\t%s (%s)\t$%.2f\t%s\t%s\t$%.2f\t%s\n", flag, termSafe(r.Title), termSafe(r.GameID), r.Price, termSafe(r.Store), fmtOptPrice(r.Target), r.CheapestEver, change)
				}
				if err := tw.Flush(); err != nil {
					return err
				}
				return watchCheckOutcome(view, len(entries))
			}
			if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			return watchCheckOutcome(view, len(entries))
		},
	}
	cmd.Flags().BoolVar(&onlyHits, "hits", false, "Only list games at or below target or at their all-time low")
	return cmd
}

// watchCheckOutcome turns a run where no watched game could be checked into
// an API error, so a scheduled check sees an outage as a failure. The output
// (with fetch_failures) has already been written.
func watchCheckOutcome(view watchCheckView, watched int) error {
	if watched > 0 && view.Checked == 0 && len(view.Failures) > 0 {
		return apiErr(fmt.Errorf("none of the %d watched games could be checked", watched))
	}
	return nil
}

func nullableFloat(f float64) any {
	if math.IsNaN(f) {
		return nil
	}
	return f
}
