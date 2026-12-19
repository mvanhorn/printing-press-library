// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type playerFormView struct {
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
	Team     string `json:"team,omitempty"`
	Position string `json:"position"`
	SeasonID int    `json:"season,omitempty"`
	formSummary
	Note string `json:"note,omitempty"`
}

func newNovelPlayersFormCmd(flags *rootFlags) *cobra.Command {
	var last int

	cmd := &cobra.Command{
		Use:   "form <player>",
		Short: "Compare a player's last N games (--last) against his season per-game averages; works for skaters and goalies.",
		Long: "Aggregate a player's most recent N games (goals, assists, points, shots, TOI; or save % and GAA for goalies) and compare them with his season per-game rates. The player can be a name (resolved through NHL player search) or a numeric player ID.\n\n" +
			"Use this command for one player's last-N-games trend against his season average. Do NOT use it to compare two players; use 'players compare' instead.",
		Example:     "  nhl-pp-cli players form mcdavid --last 5 --agent\n  nhl-pp-cli players form 8478402 --last 10",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "player=8478402;--last=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("player name or ID is required (e.g. mcdavid or 8478402)"))
			}
			if len(args) > 1 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("expected one player name or ID (quote multi-word names, e.g. \"Connor McDavid\")"))
			}
			if last < 1 {
				return novelValidationErr(cmd, flags, fmt.Errorf("--last must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "players form")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			id, err := resolvePlayerID(ctx, c, args[0], cmd.ErrOrStderr())
			if err != nil {
				return resolvePlayerErr(cmd.OutOrStdout(), flags, err)
			}
			ldata, err := c.GetNoCache(ctx, "/player/"+id+"/landing", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var p playerLanding
			if err := json.Unmarshal(ldata, &p); err != nil {
				return fmt.Errorf("parsing player profile: %w", err)
			}
			gdata, err := c.GetNoCache(ctx, "/player/"+id+"/game-log/now", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var gl struct {
				GameLog []gameLogRow `json:"gameLog"`
			}
			if err := json.Unmarshal(gdata, &gl); err != nil {
				return fmt.Errorf("parsing game log: %w", err)
			}
			var season map[string]any
			view := playerFormView{PlayerID: id, Name: p.name(), Team: p.CurrentTeamAbbrev, Position: p.Position}
			if p.FeaturedStats != nil {
				view.SeasonID = p.FeaturedStats.Season
				if p.FeaturedStats.RegularSeason != nil {
					season = p.FeaturedStats.RegularSeason.SubSeason
				}
			}
			view.formSummary = buildForm(gl.GameLog, last, p.Position == "G", season)
			if len(gl.GameLog) == 0 {
				view.Note = "no games logged this season yet; try 'players season-log " + id + " <season> 2'"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			fmt.Fprintf(w, "%s (%s, %s) last %d games\n", view.Name, view.Team, view.Position, view.Games)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
				return nil
			}
			for _, k := range sortedKeys(view.PerGame) {
				seasonCol, deltaCol := "-", "-"
				if v, ok := view.formSummary.Season[k]; ok {
					seasonCol = fmt.Sprintf("%.2f", v)
				}
				if v, ok := view.Delta[k]; ok {
					deltaCol = fmt.Sprintf("%+.2f", v)
				}
				fmt.Fprintf(w, "  %-12s last %-7.2f season %-7s delta %s\n", k, view.PerGame[k], seasonCol, deltaCol)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&last, "last", 5, "Number of most recent games to aggregate")
	return cmd
}
