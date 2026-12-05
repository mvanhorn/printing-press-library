// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type comparePlayer struct {
	PlayerID string             `json:"player_id"`
	Name     string             `json:"name"`
	Team     string             `json:"team,omitempty"`
	Position string             `json:"position"`
	Season   int                `json:"season,omitempty"`
	SeasonSt map[string]float64 `json:"season_stats"`
	Career   map[string]float64 `json:"career_stats"`
}

func toFloatMap(m map[string]any) map[string]float64 {
	out := map[string]float64{}
	for k := range m {
		out[k] = numField(m, k)
	}
	return out
}

func sortedKeys(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func newNovelPlayersCompareCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare <player-a> <player-b>",
		Short: "Compare two players' current-season and career totals side by side; accepts names or player IDs.",
		Long: "Resolve two players by name (NHL player search) or numeric ID and show their current regular-season and career totals side by side.\n\n" +
			"Use this command to compare two players' season and career totals side by side. Do NOT use it for one player's recent-game trend; use 'players form' instead.",
		Example:     "  nhl-pp-cli players compare mcdavid matthews --agent\n  nhl-pp-cli players compare 8478402 8479318",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "player-a=8478402;player-b=8479318"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) < 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("two player names or IDs are required (e.g. mcdavid matthews)"))
			}
			if len(args) > 2 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("expected two player names or IDs (quote multi-word names)"))
			}
			if strings.EqualFold(strings.TrimSpace(args[0]), strings.TrimSpace(args[1])) {
				return novelValidationErr(cmd, flags, fmt.Errorf("pick two different players"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "players compare")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			players := make([]comparePlayer, 0, 2)
			for _, q := range args[:2] {
				id, err := resolvePlayerID(ctx, c, q, cmd.ErrOrStderr())
				if err != nil {
					return resolvePlayerErr(cmd.OutOrStdout(), flags, err)
				}
				data, err := c.GetNoCache(ctx, "/player/"+id+"/landing", nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("player %s: %w", id, err), flags)
				}
				var p playerLanding
				if err := json.Unmarshal(data, &p); err != nil {
					return fmt.Errorf("parsing player %s: %w", id, err)
				}
				cp := comparePlayer{PlayerID: id, Name: p.name(), Team: p.CurrentTeamAbbrev, Position: p.Position, SeasonSt: map[string]float64{}, Career: map[string]float64{}}
				if fs := p.FeaturedStats; fs != nil {
					cp.Season = fs.Season
					if fs.RegularSeason != nil {
						cp.SeasonSt = toFloatMap(fs.RegularSeason.SubSeason)
						cp.Career = toFloatMap(fs.RegularSeason.Career)
					}
				}
				players = append(players, cp)
			}
			if players[0].PlayerID == players[1].PlayerID {
				return usageErr(fmt.Errorf("both queries resolved to the same player (%s); use numeric IDs to disambiguate", players[0].Name))
			}
			view := map[string]any{"players": players}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			a, b := players[0], players[1]
			fmt.Fprintf(w, "%-22s %14s %14s\n", "", a.Name, b.Name)
			for _, k := range unionKeys(a.SeasonSt, b.SeasonSt) {
				fmt.Fprintf(w, "season %-15s %14s %14s\n", k, statCell(a.SeasonSt, k), statCell(b.SeasonSt, k))
			}
			for _, k := range unionKeys(a.Career, b.Career) {
				fmt.Fprintf(w, "career %-15s %14s %14s\n", k, statCell(a.Career, k), statCell(b.Career, k))
			}
			return nil
		},
	}
	return cmd
}

// unionKeys returns the sorted keys present in either map, so a skater-vs-goalie
// comparison shows both players' stat lines.
func unionKeys(a, b map[string]float64) []string {
	m := make(map[string]float64, len(a)+len(b))
	for k := range a {
		m[k] = 0
	}
	for k := range b {
		m[k] = 0
	}
	return sortedKeys(m)
}

// statCell formats one stat, or "-" when the player has no value for it.
// Counts print as exact integers; rates (save %, points per game) keep three decimals.
func statCell(m map[string]float64, k string) string {
	v, ok := m[k]
	if !ok {
		return "-"
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 3, 64)
}
