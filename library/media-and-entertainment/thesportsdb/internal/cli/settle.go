// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
)

// settleFailure is an event whose live check failed.
type settleFailure struct {
	IDEvent string `json:"id_event"`
	Error   string `json:"error"`
}

// settleView is the output of the settle command.
type settleView struct {
	Checked int            `json:"checked"`
	Source  string         `json:"source"`
	Counts  map[string]int `json:"counts"`
	Events  []eventView    `json:"events"`
	// SkippedOverLimit are games not looked up this run because of --limit.
	SkippedOverLimit []string `json:"skipped_over_limit,omitempty"`
	// NotStored are --ids with no saved copy (only with --data-source local).
	NotStored     []string        `json:"not_stored,omitempty"`
	FetchFailures []settleFailure `json:"fetch_failures,omitempty"`
	Note          string          `json:"note,omitempty"`
}

func newNovelSettleCmd(flags *rootFlags) *cobra.Command {
	var flagIds string
	var flagLeague string
	var flagOverdue string
	var flagLookback string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "settle",
		Short: "Check whether finished games have a final score, or were postponed, cancelled or abandoned.",
		Long: "Check whether finished games have a final score, or were postponed, cancelled or abandoned.\n\n" +
			"Use this command to check whether finished games have trustworthy final results. " +
			"Do NOT use this command to browse a team's recent results; use 'fixtures' instead.\n\n" +
			"Give event IDs with --ids, or a league with --league to pick saved games that kicked off more than " +
			"--overdue ago (saved copies are always re-checked live, even when they look final). Each game is looked up live and labelled final, no_score_yet, " +
			"postponed, cancelled, abandoned, in_play, not_started, unconfirmed (score but no status, kickoff under 4 hours ago " +
			"or unknown) or unknown (a status text this CLI does not know). Only 'final' is safe to settle on; a cancelled or " +
			"postponed game is never final, even with a score. after_extra_time marks scores that include extra time or " +
			"penalties, and those get no W/D/L. At most --limit games are looked up per run to stay inside the free key's " +
			"30 calls a minute. The command exits non-zero when any lookup fails, after printing what it did check. " +
			"With --league, games refreshed longest ago come first, so repeated runs reach every game. " +
			"With --data-source local it labels the saved copies without calling the API.",
		Example: strings.Trim(`
  thesportsdb-pp-cli settle --ids 2494129,2494112
  thesportsdb-pp-cli settle --league 4328 --overdue 3h --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--ids=2494112",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "settle")
			}
			if (flagIds == "") == (flagLeague == "") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give exactly one of --ids or --league"))
			}
			overdue, err := cliutil.ParseDurationLoose(flagOverdue)
			if err != nil || overdue < 0 {
				return usageErr(fmt.Errorf("--overdue %q is not a duration like 3h or 1d", flagOverdue))
			}
			lookback, err := cliutil.ParseDurationLoose(flagLookback)
			if err != nil || lookback <= 0 {
				return usageErr(fmt.Errorf("--lookback %q is not a duration like 14d", flagLookback))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			limit := flagLimit
			if cliutil.IsDogfoodEnv() && limit > 3 {
				limit = 3
			}
			// The run has no overall deadline: each lookup gets its own --timeout,
			// because paced lookups can take longer than one timeout in total.
			ctx := cmd.Context()
			now := time.Now()

			db, err := openTSDBStoreIfExists(ctx)
			if err != nil {
				return err
			}
			if db == nil && (flags.dataSource != "local") {
				db, err = openTSDBStore(ctx)
				if err != nil {
					return err
				}
			}
			if db != nil {
				defer db.Close()
			}

			// Pick the events to check, from --ids or from saved overdue games.
			ids := dedupe(splitCSV(flagIds))
			stored := map[string]sportsdb.Event{}
			if flagLeague != "" {
				if db == nil {
					ids = nil
				} else {
					// Least recently refreshed first: every lookup saves the game, which
					// moves it to the back, so repeated runs work through the whole
					// backlog instead of checking the same first --limit games.
					events, err := queryStoredEvents(ctx, db, `json_extract(data, '$.idLeague') = ? ORDER BY updated_at ASC, id ASC`, flagLeague)
					if err != nil {
						return err
					}
					for _, e := range events {
						k, ok := sportsdb.Kickoff(e)
						if !ok || k.After(now.Add(-overdue)) || k.Before(now.Add(-lookback)) {
							continue
						}
						ids = append(ids, e.IDEvent)
						stored[e.IDEvent] = e
					}
				}
			} else if db != nil && flags.dataSource == "local" {
				for _, id := range ids {
					e, ok, err := storedEvent(db, id)
					if err != nil {
						return err
					}
					if ok {
						stored[id] = e
					}
				}
			}

			view := settleView{Source: "live", Counts: map[string]int{}, Events: make([]eventView, 0)}
			if flags.dataSource == "local" {
				view.Source = "local"
			}
			if flags.dataSource != "local" && len(ids) > limit {
				view.SkippedOverLimit = ids[limit:]
				ids = ids[:limit]
			}

			if flags.dataSource == "local" {
				for _, id := range ids {
					e, ok := stored[id]
					if !ok {
						view.NotStored = append(view.NotStored, id)
						continue
					}
					v := toEventView(e, now, "")
					view.Events = append(view.Events, v)
					view.Counts[v.State]++
				}
			} else if len(ids) > 0 {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				for _, id := range ids {
					lookupCtx, cancel := boundCtx(ctx, flags)
					evs, err := fetchEvents(lookupCtx, c, "/lookupevent.php", map[string]string{"id": id})
					cancel()
					if err != nil {
						view.FetchFailures = append(view.FetchFailures, settleFailure{IDEvent: id, Error: err.Error()})
						continue
					}
					var match []sportsdb.RawEvent
					for _, ev := range evs {
						if ev.Event.IDEvent == id {
							match = append(match, ev)
						}
					}
					if len(match) == 0 {
						view.FetchFailures = append(view.FetchFailures, settleFailure{IDEvent: id, Error: "TheSportsDB returned no event with this ID"})
						continue
					}
					if err := saveEvents(db, match[:1]); err != nil {
						return err
					}
					v := toEventView(match[0].Event, now, "")
					view.Events = append(view.Events, v)
					view.Counts[v.State]++
				}
			}
			view.Checked = len(view.Events)
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d lookups failed; counts cover the remaining %d games\n",
					len(view.FetchFailures), len(ids), view.Checked)
			}
			if len(view.SkippedOverLimit) > 0 {
				view.Note = fmt.Sprintf("%d games not checked this run (--limit %d); run again or raise --limit", len(view.SkippedOverLimit), limit)
			}
			if len(view.NotStored) > 0 {
				view.Note = strings.TrimSpace(view.Note + fmt.Sprintf(" %d IDs have no saved copy; run without --data-source local", len(view.NotStored)))
			}
			if flagLeague != "" && len(ids) == 0 && len(view.SkippedOverLimit) == 0 {
				view.Note = "no saved games for this league are overdue and unsettled; run 'fixtures --league " + flagLeague + "' or 'day' first to save games"
			}

			// A run with failed lookups must not look like success:
			// the output is printed, then the command fails.
			var failErr error
			if len(view.FetchFailures) > 0 {
				failErr = apiErr(fmt.Errorf("%d of %d lookups failed (first: %s)",
					len(view.FetchFailures), len(ids), view.FetchFailures[0].Error))
				if strings.Contains(strings.ToLower(view.FetchFailures[0].Error), "rate limit") {
					failErr = rateLimitErr(fmt.Errorf("%d of %d lookups hit TheSportsDB's rate limit; wait a minute and run again",
						len(view.FetchFailures), len(ids)))
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
					return err
				}
				return failErr
			}
			out := cmd.OutOrStdout()
			printEventTable(out, view.Events)
			for _, f := range view.FetchFailures {
				fmt.Fprintf(out, "failed: %s: %s\n", f.IDEvent, f.Error)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return failErr
		},
	}
	cmd.Flags().StringVar(&flagIds, "ids", "", "Comma-separated TheSportsDB event IDs to check, for example 2494129,2494112")
	cmd.Flags().StringVar(&flagLeague, "league", "", "League ID whose saved, overdue games to check, for example 4328")
	cmd.Flags().StringVar(&flagOverdue, "overdue", "3h", "With --league: only games that kicked off at least this long ago (for example 3h, 1d)")
	cmd.Flags().StringVar(&flagLookback, "lookback", "14d", "With --league: ignore games that kicked off longer ago than this")
	cmd.Flags().IntVar(&flagLimit, "limit", 25, "Most games to look up in one run (the free key allows 30 calls a minute)")
	return cmd
}

// dedupe removes repeated values, keeping the first of each.
func dedupe(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if !seen[it] {
			seen[it] = true
			out = append(out, it)
		}
	}
	return out
}
