// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: page candle history into the local store.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/store"
)

type backfillResult struct {
	ProductID   string `json:"product_id"`
	Granularity int    `json:"granularity"`
	Requests    int    `json:"requests"`
	RowsFetched int    `json:"rows_fetched"`
	RowsAdded   int    `json:"rows_added"`
	StoredRows  int    `json:"stored_rows"`
	First       string `json:"first,omitempty"`
	Last        string `json:"last,omitempty"`
	Gaps        int    `json:"gaps"`
	Complete    bool   `json:"complete"`
	Error       string `json:"error,omitempty"`
}

// backfillWindows splits [start, end] into request windows. Each window spans
// at most 299 bucket widths so that even the inclusive final request returns
// at most 300 candles. When start equals end, a single equal-bound window is
// returned so resuming within the same bucket still refreshes the open candle.
func backfillWindows(start, end time.Time, granularity int) [][2]time.Time {
	if granularity <= 0 || start.After(end) {
		return make([][2]time.Time, 0)
	}
	if start.Equal(end) {
		return [][2]time.Time{{start, end}}
	}
	out := make([][2]time.Time, 0)
	step := time.Duration(granularity*(maxCandlesPerRequest-1)) * time.Second
	for s := start; s.Before(end); s = s.Add(step) {
		e := s.Add(step)
		if e.After(end) {
			e = end
		}
		out = append(out, [2]time.Time{s, e})
	}
	return out
}

func newNovelBackfillCmd(flags *rootFlags) *cobra.Command {
	var flagGranularity int
	var flagSince string
	var flagMaxRequests int
	var flagFull bool
	var dbPath string

	cmd := &cobra.Command{
		Use:   "backfill [product_id...]",
		Short: "Load candle history into the local store past the 300-candle request limit",
		Long: `Page OHLCV candles for one or more pairs into a local SQLite table keyed by
product, granularity and bucket time. Each request covers at most 300 buckets;
requests are paced by the client rate limiter. Re-running resumes from the
newest stored bucket, so a daily cron only fetches what is new. Reports rows
added and the number of missing buckets (intervals with no trades).

Use this command to load or extend candle history in the local store.
Do NOT use this command for products or currencies; use 'sync' instead.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli backfill BTC-USD ETH-USD --granularity 86400 --since 90d --agent
  coinbase-exchange-pp-cli backfill SOL-USD --granularity 3600 --since 30d`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "product_id=BTC-USD;--granularity=86400;--since=20d"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "backfill candles")
			}
			if localDataDisabled() {
				return fmt.Errorf("backfill is disabled while %s=1: it would save API data to the local store", noLocalDataEnvVar)
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one product_id is required, for example BTC-USD"))
			}
			ids := make([]string, 0, len(args))
			for _, raw := range args {
				id, err := validateProductID(raw)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			if !validGranularities[flagGranularity] {
				return usageErr(fmt.Errorf("--granularity must be one of 60, 300, 900, 3600, 21600, 86400 (got %d)", flagGranularity))
			}
			lookback, err := parseLookback(flagSince)
			if err != nil {
				return usageErr(fmt.Errorf("--since: %w", err))
			}
			if flagMaxRequests < 1 {
				return usageErr(fmt.Errorf("--max-requests must be >= 1"))
			}
			maxRequests := flagMaxRequests
			if cliutil.IsDogfoodEnv() && maxRequests > 2 {
				maxRequests = 2
			}
			if dbPath == "" {
				dbPath = defaultDBPath("coinbase-exchange-pp-cli")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening local store: %w", err)
			}
			defer db.Close()
			if err := ensureCandleTable(ctx, db.DB()); err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			g := flagGranularity
			now := time.Now().UTC().Truncate(time.Duration(g) * time.Second)
			results := make([]backfillResult, 0, len(args))
			failed := 0
			for _, id := range ids {
				res := backfillResult{ProductID: id, Granularity: g, Complete: true}
				start := now.Add(-lookback)
				if !flagFull {
					if last, err := maxStoredCandleTime(ctx, db.DB(), id, g); err == nil && last > 0 {
						resume := time.Unix(last, 0).UTC() // refetch the newest bucket: it may still be open
						if resume.After(now) {
							resume = now
						}
						if resume.After(start) {
							start = resume
						}
					}
				}
				windows := backfillWindows(start, now, g)
				for i, w := range windows {
					if res.Requests >= maxRequests {
						res.Complete = false
						break
					}
					// The Exchange treats end as inclusive; stop one second
					// short so adjacent windows do not overlap.
					end := w[1].Add(-time.Second)
					if i == len(windows)-1 {
						end = w[1]
					}
					data, err := c.GetNoCache(ctx, productPath(id, "candles"), map[string]string{
						"granularity": strconv.Itoa(g),
						"start":       w[0].Format(time.RFC3339),
						"end":         end.Format(time.RFC3339),
					})
					res.Requests++
					if err != nil {
						res.Error = err.Error()
						res.Complete = false
						break
					}
					rows, ok := parseCandleRows(data, id, g)
					if !ok {
						res.Error = "unexpected candles payload"
						res.Complete = false
						break
					}
					res.RowsFetched += len(rows)
					added, err := upsertCandles(ctx, db.DB(), rows)
					if err != nil {
						return fmt.Errorf("writing candles for %s: %w", id, err)
					}
					res.RowsAdded += added
				}
				stored, err := loadCandles(ctx, db.DB(), id, g, 0, now.Unix())
				if err != nil {
					return fmt.Errorf("reading stored candles for %s: %w", id, err)
				}
				res.StoredRows = len(stored)
				if len(stored) > 0 {
					times := make([]int64, len(stored))
					for i, s := range stored {
						times[i] = s.Time
					}
					res.First = time.Unix(times[0], 0).UTC().Format(time.RFC3339)
					res.Last = time.Unix(times[len(times)-1], 0).UTC().Format(time.RFC3339)
					res.Gaps = countGaps(times, g)
				}
				if res.Error != "" {
					failed++
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %s\n", sanitizeText(id), sanitizeText(res.Error))
				} else if !res.Complete {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: %s stopped after %d requests; re-run to continue (or raise --max-requests)\n", sanitizeText(id), res.Requests)
				}
				results = append(results, res)
			}
			if err := emitRowsKeep(cmd, flags, results, "Nothing to backfill.", "error", "first", "last"); err != nil {
				return err
			}
			if failed == len(args) {
				return apiErr(fmt.Errorf("backfill failed for every product"))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagGranularity, "granularity", 3600, "Candle width in seconds: 60, 300, 900, 3600, 21600 or 86400")
	cmd.Flags().StringVar(&flagSince, "since", "30d", "How far back to load history, for example 7d, 90d or 12h")
	cmd.Flags().IntVar(&flagMaxRequests, "max-requests", 100, "Maximum candle requests per product in this run")
	cmd.Flags().BoolVar(&flagFull, "full", false, "Refetch the whole --since range instead of resuming from the newest stored candle")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
