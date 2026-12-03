// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/store"
)

// freeDayCap is how many events eventsday returns per call with the free key.
const freeDayCap = 3

// dayView is the output of the day command.
type dayView struct {
	Date      string      `json:"date"`
	Events    []eventView `json:"events"`
	Truncated []string    `json:"truncated,omitempty"`
	Sources   []string    `json:"sources"`
	// LiveErrors lists live calls that failed in auto mode; their leagues show
	// saved games only.
	LiveErrors []string `json:"live_errors,omitempty"`
	Note       string   `json:"note,omitempty"`
}

func newNovelDayCmd(flags *rootFlags) *cobra.Command {
	var flagLeague string
	var flagSport string

	cmd := &cobra.Command{
		Use:   "day [YYYY-MM-DD]",
		Short: "Every game on a date across the leagues you follow, with truncated results flagged.",
		Long: "Every game on a date across the leagues you follow, with truncated results flagged.\n\n" +
			"Use this command for all games on a date across several leagues. " +
			"Do NOT use this command for one team's run of games; use 'fixtures' instead.\n\n" +
			"It merges games saved locally with a live call per league. The date is the UTC date TheSportsDB " +
			"uses (dateEvent); it defaults to today. With the free key each live call returns at most 3 games, so " +
			"'truncated' lists the leagues (or 'all') where more games may exist; 'fixtures --league' and 'settle' " +
			"save more games locally over time.",
		Example: strings.Trim(`
  thesportsdb-pp-cli day 2026-12-06 --league 4328,4335
  thesportsdb-pp-cli day --sport Soccer --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "date=2026-12-01;--league=4328",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "day")
			}
			if len(args) > 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give at most one date"))
			}
			date := time.Now().UTC().Format("2006-01-02")
			if len(args) == 1 {
				if _, err := time.Parse("2006-01-02", args[0]); err != nil {
					return usageErr(fmt.Errorf("date %q is not in YYYY-MM-DD form", args[0]))
				}
				date = args[0]
			}
			leagues := splitCSV(flagLeague)
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			now := time.Now()

			var db *store.Store
			var err error
			if flags.dataSource == "local" {
				db, err = openTSDBStoreIfExists(ctx)
			} else {
				db, err = openTSDBStore(ctx)
			}
			if err != nil {
				return err
			}
			if db != nil {
				defer db.Close()
			}

			byID := map[string]sportsdb.Event{}
			view := dayView{Date: date, Events: make([]eventView, 0), Sources: make([]string, 0)}

			if flags.dataSource != "live" && db != nil {
				events, err := queryStoredEvents(ctx, db, `json_extract(data, '$.dateEvent') = ?`, date)
				if err != nil {
					return err
				}
				for _, e := range events {
					if dayKeep(e, leagues, flagSport) {
						byID[e.IDEvent] = e
					}
				}
				view.Sources = append(view.Sources, "local")
			}

			if flags.dataSource != "local" {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				free := usingFreeKey(flags)
				calls := leagues
				if len(calls) == 0 {
					calls = []string{""}
				}
				for _, league := range calls {
					params := map[string]string{"d": date}
					if league != "" {
						params["l"] = league
					}
					if flagSport != "" {
						params["s"] = flagSport
					}
					evs, err := fetchEvents(ctx, c, "/eventsday.php", params)
					if err != nil {
						if flags.dataSource == "auto" && liveUnavailable(err) {
							name := league
							if name == "" {
								name = "all"
							}
							view.LiveErrors = append(view.LiveErrors, name+": "+err.Error())
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: live call failed for %s; showing saved games only: %v\n", name, err)
							continue
						}
						return err
					}
					if err := saveEvents(db, evs); err != nil {
						return err
					}
					for _, ev := range evs {
						if dayKeep(ev.Event, leagues, flagSport) {
							byID[ev.Event.IDEvent] = ev.Event
						}
					}
					if free && len(evs) >= freeDayCap {
						name := league
						if name == "" {
							name = "all"
						}
						view.Truncated = append(view.Truncated, name)
						continue
					}
					// The live answer for this league is complete: a saved game it no longer
					// lists has moved to another date or was removed, so drop it.
					liveIDs := map[string]bool{}
					for _, ev := range evs {
						liveIDs[ev.Event.IDEvent] = true
					}
					for id, e := range byID {
						if (league == "" || e.IDLeague == league) && !liveIDs[id] {
							delete(byID, id)
						}
					}
				}
				if len(view.LiveErrors) < len(calls) {
					view.Sources = append(view.Sources, "live")
				}
			}

			for _, e := range byID {
				view.Events = append(view.Events, toEventView(e, now, ""))
			}
			sort.Slice(view.Events, func(i, j int) bool {
				if view.Events[i].KickoffUTC != view.Events[j].KickoffUTC {
					return view.Events[i].KickoffUTC < view.Events[j].KickoffUTC
				}
				return view.Events[i].ID < view.Events[j].ID
			})
			switch {
			case len(view.LiveErrors) > 0:
				view.Note = "TheSportsDB could not be reached for some leagues; those show saved games only and may be incomplete or out of date"
			case len(view.Truncated) > 0:
				view.Note = "the free key returns at most 3 games per call; more games may exist for: " + strings.Join(view.Truncated, ", ")
			case len(view.Events) == 0 && flags.dataSource == "local":
				view.Note = "no saved games on this date; run without --data-source local to ask TheSportsDB"
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			if len(view.Events) == 0 {
				fmt.Fprintf(out, "No games found on %s.\n", date)
			} else {
				printEventTable(out, view.Events)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagLeague, "league", "", "Comma-separated league IDs, for example 4328,4335 (empty means all leagues)")
	cmd.Flags().StringVar(&flagSport, "sport", "", "Only games in this sport, for example Soccer")
	return cmd
}

// dayKeep reports whether an event passes the league and sport filters.
func dayKeep(e sportsdb.Event, leagues []string, sport string) bool {
	if sport != "" && !strings.EqualFold(e.StrSport, sport) {
		return false
	}
	if len(leagues) == 0 {
		return true
	}
	for _, l := range leagues {
		if l == e.IDLeague {
			return true
		}
	}
	return false
}
