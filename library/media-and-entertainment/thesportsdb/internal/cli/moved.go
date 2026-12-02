// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
)

// movedEvent is one event whose schedule changed.
type movedEvent struct {
	Event   eventView         `json:"event"`
	Changes []sportsdb.Change `json:"changes"`
}

// movedView is the output of the moved command.
type movedView struct {
	LeagueID string       `json:"id_league"`
	Checked  int          `json:"checked"`
	Changed  []movedEvent `json:"changed"`
	New      []eventView  `json:"new"`
	// Truncated is true when the free key may have left games out of the list.
	Truncated bool   `json:"truncated,omitempty"`
	Note      string `json:"note,omitempty"`
}

func newNovelMovedCmd(flags *rootFlags) *cobra.Command {
	var flagLeague string

	cmd := &cobra.Command{
		Use:   "moved",
		Short: "Find games whose kickoff time, venue or status changed since you last looked.",
		Long: "Find games whose kickoff time, venue or status changed since you last looked.\n\n" +
			"Use this command to find fixtures whose kickoff or status changed since the last check. " +
			"Do NOT use this command to list upcoming games; use 'fixtures' instead.\n\n" +
			"It fetches the league's upcoming games and compares each with the copy the previous 'moved' run saw: " +
			"date, time, kickoff, venue, status and the postponed flag. Other commands do not touch that copy, so " +
			"running 'fixtures' or 'day' in between cannot hide a change. Games seen for the first time are listed as new. " +
			"It then keeps the live copies, so the next run compares against this one. " +
			"It does not report games that dropped out of the feed, because the free key lists only a few upcoming games.",
		Example: strings.Trim(`
  thesportsdb-pp-cli moved --league 4328
  thesportsdb-pp-cli moved --league 4328 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--league=4328",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "moved")
			}
			if flagLeague == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--league is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			live, err := fetchEvents(ctx, c, "/eventsnextleague.php", map[string]string{"id": flagLeague})
			if err != nil {
				return err
			}
			db, err := openTSDBStore(ctx)
			if err != nil {
				return err
			}
			if db == nil {
				return usageErr(fmt.Errorf("moved needs the local store to remember what it saw; unset THESPORTSDB_NO_LOCAL_DATA"))
			}
			defer db.Close()

			now := time.Now()
			view := movedView{LeagueID: flagLeague, Checked: len(live), Changed: make([]movedEvent, 0), New: make([]eventView, 0)}
			// Compare every live copy with its stored copy before saving any of them.
			for _, ev := range live {
				was, ok, err := storedEventIn(db, tsdbMovedBaseline, ev.Event.IDEvent)
				if err != nil {
					return err
				}
				if !ok {
					view.New = append(view.New, toEventView(ev.Event, now, ""))
					continue
				}
				if changes := sportsdb.DiffEvents(was, ev.Event); len(changes) > 0 {
					view.Changed = append(view.Changed, movedEvent{Event: toEventView(ev.Event, now, ""), Changes: changes})
				}
			}
			// The new baseline is saved only after the output is written, so a run
			// that fails to print does not swallow the changes it found.
			persist := func() error {
				if err := replaceAllInTx(db, tsdbMovedBaseline, live); err != nil {
					return fmt.Errorf("saving the baseline for the next run: %w", err)
				}
				return saveEvents(db, live)
			}
			switch {
			case len(live) == 0:
				view.Note = "TheSportsDB listed no upcoming games for this league; check the ID with 'leagues get'"
			case usingFreeKey(flags):
				// The free key lists only the next few games of a league, so a
				// change to a later game is not seen until it comes into the list.
				view.Truncated = true
				view.Note = "the free key lists only the next few games of a league; later games were not checked"
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
					return err
				}
				return persist()
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Checked %d upcoming games in league %s.\n", view.Checked, flagLeague)
			if len(view.Changed) == 0 {
				fmt.Fprintln(out, "No changes since the last saved copy.")
			} else {
				tw := tabwriter.NewWriter(out, 2, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "EVENT\tFIELD\tWAS\tNOW\tID")
				for _, m := range view.Changed {
					for _, ch := range m.Changes {
						fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.Event.Event, ch.Field, ch.Was, ch.Now, m.Event.ID)
					}
				}
				_ = tw.Flush()
			}
			if len(view.New) > 0 {
				fmt.Fprintf(out, "\nNew (first time seen, saved for next run):\n")
				printEventTable(out, view.New)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return persist()
		},
	}
	cmd.Flags().StringVar(&flagLeague, "league", "", "TheSportsDB league ID to check, for example 4328 (English Premier League)")
	return cmd
}
