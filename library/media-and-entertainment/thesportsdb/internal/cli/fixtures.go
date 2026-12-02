// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
)

// fixturesView is the output of the fixtures command.
type fixturesView struct {
	TeamID   string      `json:"id_team,omitempty"`
	LeagueID string      `json:"id_league,omitempty"`
	Next     []eventView `json:"next"`
	Last     []eventView `json:"last"`
	Form     string      `json:"form,omitempty"`
	Note     string      `json:"note,omitempty"`
}

func newNovelFixturesCmd(flags *rootFlags) *cobra.Command {
	var flagTeam string
	var flagLeague string

	cmd := &cobra.Command{
		Use:   "fixtures",
		Short: "Upcoming and recent games for a team or league in one list, with UTC and local kickoff, status, score and W/D/L.",
		Long: "Upcoming and recent games for a team or league in one list, with UTC and local kickoff, status, score and W/D/L.\n\n" +
			"Use this command for one team's or one league's upcoming and recent games. " +
			"Do NOT use this command for all games on a date across leagues; use 'day' instead. " +
			"Do NOT use it to see what changed since the last check; use 'moved' instead.\n\n" +
			"The games it fetches are saved locally, so 'day', 'moved' and 'settle' can use them later. " +
			"With the free key, TheSportsDB returns only a few games per list and, for a team, only home games.",
		Example: strings.Trim(`
  thesportsdb-pp-cli fixtures --team 133604
  thesportsdb-pp-cli fixtures --league 4328 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--team=133604",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fixtures")
			}
			if (flagTeam == "") == (flagLeague == "") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give exactly one of --team or --league"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			nextPath, lastPath, id := "/eventsnext.php", "/eventslast.php", flagTeam
			if flagLeague != "" {
				nextPath, lastPath, id = "/eventsnextleague.php", "/eventspastleague.php", flagLeague
			}
			next, err := fetchEvents(ctx, c, nextPath, map[string]string{"id": id})
			if err != nil {
				return err
			}
			last, err := fetchEvents(ctx, c, lastPath, map[string]string{"id": id})
			if err != nil {
				return err
			}
			db, err := openTSDBStore(ctx)
			if err != nil {
				return err
			}
			if db != nil {
				defer db.Close()
			}
			if err := saveEvents(db, append(append([]sportsdb.RawEvent{}, next...), last...)); err != nil {
				return err
			}

			now := time.Now()
			view := fixturesView{TeamID: flagTeam, LeagueID: flagLeague, Next: make([]eventView, 0), Last: make([]eventView, 0)}
			for _, ev := range next {
				view.Next = append(view.Next, toEventView(ev.Event, now, flagTeam))
			}
			var form strings.Builder
			for _, ev := range last {
				v := toEventView(ev.Event, now, flagTeam)
				view.Last = append(view.Last, v)
				form.WriteString(v.Result)
			}
			view.Form = form.String()
			if len(view.Next) == 0 && len(view.Last) == 0 {
				view.Note = "TheSportsDB returned no games for this ID; check the ID with 'teams search' or 'leagues get'"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, "Next:")
			printEventTable(out, view.Next)
			fmt.Fprintln(out, "\nLast:")
			printEventTable(out, view.Last)
			if view.Form != "" {
				fmt.Fprintf(out, "\nForm (most recent first): %s\n", view.Form)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagTeam, "team", "", "TheSportsDB team ID, for example 133604 (Arsenal); find it with 'resolve' or 'teams search'")
	cmd.Flags().StringVar(&flagLeague, "league", "", "TheSportsDB league ID, for example 4328 (English Premier League)")
	return cmd
}
