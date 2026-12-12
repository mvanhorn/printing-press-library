// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

type densityView struct {
	WeekStart      string       `json:"week_start"`
	WeekEnd        string       `json:"week_end"`
	LightThreshold int          `json:"light_night_threshold"`
	LightNights    []string     `json:"light_nights"`
	Teams          []densityRow `json:"teams"`
}

func newNovelScheduleDensityCmd(flags *rootFlags) *cobra.Command {
	var date string
	var lightThreshold int

	cmd := &cobra.Command{
		Use:         "density",
		Short:       "Rank teams by games over the next 7 days, light-night games, and back-to-backs for fantasy streaming.",
		Long:        "Count each team's regular-season and playoff games in the 7-day schedule week, how many fall on light nights (few league games), and back-to-back pairs. Sorted by games, then light-night games.",
		Example:     "  nhl-pp-cli schedule density --agent\n  nhl-pp-cli schedule density --date 2026-12-07 --light-threshold 6",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return novelValidationErr(cmd, flags, fmt.Errorf("schedule density takes no positional arguments"))
			}
			// Default to the local calendar date: /schedule/now can start the week
			// on yesterday (US time), which would count games already played.
			datePath := time.Now().Format("2006-01-02")
			if date != "" {
				if !nhlDateRe.MatchString(date) {
					return novelValidationErr(cmd, flags, fmt.Errorf("--date must be YYYY-MM-DD"))
				}
				if _, err := time.Parse("2006-01-02", date); err != nil {
					return novelValidationErr(cmd, flags, fmt.Errorf("--date %q is not a valid calendar date (YYYY-MM-DD)", date))
				}
				datePath = date
			}
			if lightThreshold < 1 {
				return novelValidationErr(cmd, flags, fmt.Errorf("--light-threshold must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "schedule density")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.GetNoCache(ctx, "/schedule/"+datePath, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var week scheduleWeek
			if err := json.Unmarshal(data, &week); err != nil {
				return fmt.Errorf("parsing schedule: %w", err)
			}
			week = filterWeekFrom(week, datePath)
			view := densityView{LightThreshold: lightThreshold, LightNights: make([]string, 0), Teams: buildDensity(week, lightThreshold)}
			if n := len(week.GameWeek); n > 0 {
				view.WeekStart, view.WeekEnd = week.GameWeek[0].Date, week.GameWeek[n-1].Date
			}
			for _, d := range week.GameWeek {
				cnt := 0
				for _, g := range d.Games {
					if gameCounts(g) {
						cnt++
					}
				}
				if cnt > 0 && cnt <= lightThreshold {
					view.LightNights = append(view.LightNights, d.Date)
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			fmt.Fprintf(w, "Week %s to %s, light nights (<= %d games): %v\n", view.WeekStart, view.WeekEnd, lightThreshold, view.LightNights)
			if len(view.Teams) == 0 {
				fmt.Fprintln(w, "No games scheduled this week.")
				return nil
			}
			fmt.Fprintf(w, "%-4s %5s %5s %4s\n", "TEAM", "GAMES", "LIGHT", "B2B")
			for _, r := range view.Teams {
				fmt.Fprintf(w, "%-4s %5d %5d %4d\n", r.Team, r.Games, r.LightNightGames, r.BackToBacks)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Start date of the 7-day week (YYYY-MM-DD); default is today")
	cmd.Flags().IntVar(&lightThreshold, "light-threshold", 8, "A night with this many league games or fewer counts as a light night")
	return cmd
}
