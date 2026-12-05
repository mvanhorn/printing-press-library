// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newXkcdSyncCmd(flags))
	})
}

type syncReport struct {
	Latest     int    `json:"latest"`
	Fetched    int    `json:"fetched"`
	Skipped404 bool   `json:"skipped_404,omitempty"`
	Missing    []int  `json:"missing_remaining"`
	Failed     []int  `json:"failed"`
	Stored     int    `json:"stored_total"`
	DB         string `json:"db"`
	Note       string `json:"note,omitempty"`
}

func newXkcdSyncCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	var full bool
	var latestOnly bool
	var maxFetch int
	var delay time.Duration
	var concurrency int
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Download comic metadata into the local archive (incremental, polite, 404-aware)",
		Long: strings.Trim(`
Fetch every comic's metadata (title, alt text, transcript, image URL, date)
into the local SQLite archive so search, relevant, cite, published,
on-this-day, random, refs and mirror work offline.

Sync is incremental: it reads the current comic number, then fetches only
numbers not already stored, newest first. Comic 404 is skipped (it does not
exist by design). A small worker pool (--concurrency, max 8) fetches with
--delay between each worker's requests to stay polite to xkcd.com. A first
full sync is a few thousand small requests and takes several minutes.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli sync
  xkcd-pp-cli sync --max 50
  xkcd-pp-cli sync --latest-only --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sync xkcd comics into the local archive")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if !cmd.Flags().Changed("timeout") {
				// boundCtx applies the root --timeout; a full sync needs longer
				// than the default per-call budget, so only honor an explicit one.
				ctx = cmd.Context()
			}
			if cliutil.IsDogfoodEnv() && (maxFetch == 0 || maxFetch > 5) {
				maxFetch = 5
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := xkcdDBPath(dbPath)
			db, err := openXkcdStore(ctx, path)
			if err != nil {
				return err
			}
			defer db.Close()

			latest, ok, err := fetchComic(ctx, c, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !ok {
				return apiErr(fmt.Errorf("xkcd.com did not return a current comic"))
			}
			if err := upsertComics(ctx, db, []comicRec{latest}); err != nil {
				return err
			}
			report := syncReport{Latest: latest.Num, Fetched: 1, DB: path, Missing: make([]int, 0), Failed: make([]int, 0)}

			want := make([]int, 0)
			if !latestOnly {
				have := map[int]bool{}
				if !full {
					rows, err := db.DB().QueryContext(ctx, `SELECT num FROM xkcd_comics`)
					if err != nil {
						return fmt.Errorf("reading local archive: %w", err)
					}
					for rows.Next() {
						var n int
						if err := rows.Scan(&n); err != nil {
							_ = rows.Close()
							return err
						}
						have[n] = true
					}
					if err := rows.Err(); err != nil {
						_ = rows.Close()
						return err
					}
					_ = rows.Close()
				}
				for n := latest.Num - 1; n >= 1; n-- {
					if n == xkcdMissingComic {
						report.Skipped404 = true
						continue
					}
					if !have[n] {
						want = append(want, n)
					}
				}
			}
			todo := want
			if maxFetch > 0 && len(todo) > maxFetch {
				todo = todo[:maxFetch]
			}
			interactive := wantsHumanTable(cmd.OutOrStdout(), flags) && isTerminal(cmd.ErrOrStderr())
			if concurrency < 1 {
				concurrency = 1
			}
			if concurrency > 8 {
				concurrency = 8
			}
			type fetchResult struct {
				num   int
				rec   comicRec
				found bool
				err   error
			}
			// poolCtx stops fetching as soon as a write fails, so a broken
			// archive never keeps hammering xkcd.com for results it will drop.
			poolCtx, stopPool := context.WithCancel(ctx)
			defer stopPool()
			jobs := make(chan int)
			results := make(chan fetchResult)
			var wg sync.WaitGroup
			for w := 0; w < concurrency; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					first := true
					for n := range jobs {
						if !first && delay > 0 {
							select {
							case <-poolCtx.Done():
							case <-time.After(delay):
							}
						}
						first = false
						if poolCtx.Err() != nil {
							continue
						}
						rec, found, err := fetchComic(poolCtx, c, n)
						results <- fetchResult{num: n, rec: rec, found: found, err: err}
					}
				}()
			}
			go func() {
				defer close(jobs)
				for _, n := range todo {
					select {
					case <-poolCtx.Done():
						return
					case jobs <- n:
					}
				}
			}()
			go func() {
				wg.Wait()
				close(results)
			}()
			batch := make([]comicRec, 0, 50)
			// Writes use a non-cancelable context so comics already fetched are
			// saved even when --timeout expires mid-run.
			writeCtx := context.WithoutCancel(ctx)
			flush := func() error {
				if err := upsertComics(writeCtx, db, batch); err != nil {
					return err
				}
				batch = batch[:0]
				return nil
			}
			processed := 0
			attempted := map[int]bool{}
			var flushErr error
			for r := range results {
				processed++
				if flushErr != nil {
					continue
				}
				if r.err != nil && poolCtx.Err() != nil {
					// Cancelled mid-request: leave it in missing_remaining.
					continue
				}
				attempted[r.num] = true
				if r.err != nil {
					report.Failed = append(report.Failed, r.num)
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: comic %d: %v\n", r.num, r.err)
					continue
				}
				if !r.found {
					continue
				}
				batch = append(batch, r.rec)
				report.Fetched++
				if len(batch) >= 50 {
					flushErr = flush()
					if flushErr != nil {
						stopPool()
					}
					if interactive && flushErr == nil {
						fmt.Fprintf(cmd.ErrOrStderr(), "synced %d/%d\n", processed, len(todo))
					}
				}
			}
			if flushErr != nil {
				return flushErr
			}
			if err := flush(); err != nil {
				return err
			}
			// Remaining gaps: wanted numbers not fetched in this run.
			done := attempted
			failed := map[int]bool{}
			for _, n := range report.Failed {
				failed[n] = true
			}
			for _, n := range want {
				if !done[n] || failed[n] {
					report.Missing = append(report.Missing, n)
				}
			}
			sort.Ints(report.Missing)
			if len(report.Missing) > 20 {
				report.Note = fmt.Sprintf("%d comics still missing (showing first 20); run sync again to continue", len(report.Missing))
				report.Missing = report.Missing[:20]
			}
			if ctx.Err() != nil && report.Note == "" {
				report.Note = "stopped early (timeout or cancel); run sync again to continue"
			}
			count, _, err := localComicStats(writeCtx, db)
			if err != nil {
				return err
			}
			report.Stored = count
			// Only a run that left no gaps marks the archive complete; partial,
			// failed, capped or cancelled runs record progress instead.
			saveState := db.SaveSyncState
			if len(report.Missing) > 0 || len(report.Failed) > 0 || ctx.Err() != nil || latestOnly {
				saveState = db.SaveSyncProgress
			}
			if err := saveState("comics", strconv.Itoa(latest.Num), count); err != nil {
				return fmt.Errorf("saving sync state: %w", err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Synced %d comic(s); %d stored locally (latest #%d) in %s\n", report.Fetched, report.Stored, report.Latest, report.DB)
			if report.Note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), report.Note)
			} else if len(report.Missing) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "%d comic(s) still missing; run sync again to continue\n", len(report.Missing))
			}
			if len(report.Failed) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "%d fetch(es) failed: %v\n", len(report.Failed), report.Failed)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	cmd.Flags().BoolVar(&full, "full", false, "Re-fetch every comic, not just missing ones")
	cmd.Flags().BoolVar(&latestOnly, "latest-only", false, "Only fetch and store the current comic")
	cmd.Flags().IntVar(&maxFetch, "max", 0, "Maximum comics to fetch this run, newest first (0 = no cap)")
	cmd.Flags().DurationVar(&delay, "delay", 200*time.Millisecond, "Pause between each worker's requests to stay polite to xkcd.com")
	cmd.Flags().IntVar(&concurrency, "concurrency", 4, "Parallel fetch workers (1-8)")
	return cmd
}
