// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: rank picks against an enemy lineup.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type draftPick struct {
	HeroID         int      `json:"hero_id"`
	Hero           string   `json:"hero"`
	AvgAdvantage   float64  `json:"avg_advantage"`
	AvgWinRateVs   float64  `json:"avg_win_rate_vs_enemies"`
	EnemiesCovered int      `json:"enemies_covered"`
	Games          int      `json:"games"`
	BracketWinRate *float64 `json:"bracket_win_rate,omitempty"`
}

type draftFailure struct {
	Enemy string `json:"enemy"`
	Error string `json:"error"`
}

type draftView struct {
	Enemies       []string       `json:"enemies"`
	Allies        []string       `json:"allies,omitempty"`
	MinGames      int            `json:"min_games"`
	Picks         []draftPick    `json:"picks"`
	FetchFailures []draftFailure `json:"fetch_failures,omitempty"`
	Note          string         `json:"note,omitempty"`
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func newNovelDraftCmd(flags *rootFlags) *cobra.Command {
	var enemyCSV, allyCSV string
	var bracket, minGames, limit int

	cmd := &cobra.Command{
		Use:   "draft",
		Short: "Rank hero picks against a full enemy lineup using matchup win rates.",
		Long: strings.Trim(`
Rank candidate heroes against an enemy lineup. For each enemy (up to 5) it reads
that hero's matchup table (one API call each, plus one /heroes call if heroes are
not synced locally), converts it to each candidate's win rate against that enemy,
and averages the advantage (win rate minus 50%) across the enemies where the
candidate has at least --min-games games. Already-picked heroes are excluded.
Hero names accept common shorthand (am, sf, cm, np, ...).

Use this command to rank picks against a full enemy lineup.
Do NOT use it for one hero's raw matchup table; use 'heroes matchups' instead.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli draft --enemy pudge,axe,lion --agent
  opendota-pp-cli draft --enemy "Anti-Mage,Crystal Maiden" --ally sf --bracket 5 --limit 5`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			enemies := splitCSV(enemyCSV)
			if len(enemies) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--enemy is required (comma-separated hero names)"))
			}
			if len(enemies) > 5 {
				return usageErr(fmt.Errorf("--enemy takes at most 5 heroes, got %d", len(enemies)))
			}
			if bracket < 0 || bracket > 8 {
				return usageErr(fmt.Errorf("--bracket must be 1-8 (or 0 for all), got %d", bracket))
			}
			if minGames < 0 {
				return usageErr(fmt.Errorf("--min-games must be 0 or more, got %d", minGames))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more, got %d", limit))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "draft")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			db := openStoreForLiveFallback(ctx, flags)
			if db != nil {
				defer db.Close()
			}
			heroRows, _, err := loadHeroRows(ctx, db, c, "heroes", "/heroes")
			if err != nil {
				return err
			}
			idx := heroIndex(heroRows)
			excluded := map[int]bool{}
			view := draftView{MinGames: minGames, Picks: make([]draftPick, 0)}
			var enemyIDs []int
			for _, e := range enemies {
				id, err := resolveHero(idx, e)
				if err != nil {
					return usageErr(fmt.Errorf("--enemy: %w", err))
				}
				if excluded[id] {
					continue
				}
				enemyIDs = append(enemyIDs, id)
				excluded[id] = true
				view.Enemies = append(view.Enemies, heroName(idx, id))
			}
			for _, a := range splitCSV(allyCSV) {
				id, err := resolveHero(idx, a)
				if err != nil {
					return usageErr(fmt.Errorf("--ally: %w", err))
				}
				excluded[id] = true
				view.Allies = append(view.Allies, heroName(idx, id))
			}
			type acc struct {
				sumWR   float64
				covered int
				games   int
			}
			accs := map[int]*acc{}
			for i, eid := range enemyIDs {
				rows, err := liveArray(ctx, c, "/heroes/"+strconv.Itoa(eid)+"/matchups", nil)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, draftFailure{Enemy: view.Enemies[i], Error: err.Error()})
					continue
				}
				for _, r := range rows {
					hid := int(numField(r, "hero_id"))
					games := numField(r, "games_played")
					if excluded[hid] || int(games) < minGames || games == 0 {
						continue
					}
					// wins are the enemy hero's wins; the candidate wins the rest.
					wr := (games - numField(r, "wins")) / games
					a := accs[hid]
					if a == nil {
						a = &acc{}
						accs[hid] = a
					}
					a.sumWR += wr
					a.covered++
					a.games += int(games)
				}
			}
			ok := len(enemyIDs) - len(view.FetchFailures)
			if ok == 0 {
				return fmt.Errorf("all %d matchup fetches failed; first error: %s", len(enemyIDs), view.FetchFailures[0].Error)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d matchup fetches failed; advantages computed over the remaining %d enemies\n", len(view.FetchFailures), len(enemyIDs), ok)
			}
			var bracketWR map[int]float64
			if statRows, err := localResourceRows(ctx, db, "hero-stats"); err == nil && len(statRows) > 0 {
				bracketWR = map[int]float64{}
				for _, r := range statRows {
					p, w := bracketRate(r, bracket)
					if p > 0 {
						bracketWR[int(numField(r, "id"))] = ratio(w, p)
					}
				}
			}
			for hid, a := range accs {
				// Only rank heroes with data against every enemy that was fetched.
				if a.covered < ok {
					continue
				}
				avg := a.sumWR / float64(a.covered)
				pick := draftPick{HeroID: hid, Hero: heroName(idx, hid), AvgWinRateVs: ratio(avg, 1), AvgAdvantage: ratio(avg-0.5, 1), EnemiesCovered: a.covered, Games: a.games}
				if v, ok := bracketWR[hid]; ok {
					v := v
					pick.BracketWinRate = &v
				}
				view.Picks = append(view.Picks, pick)
			}
			sort.Slice(view.Picks, func(i, j int) bool {
				if view.Picks[i].AvgAdvantage != view.Picks[j].AvgAdvantage {
					return view.Picks[i].AvgAdvantage > view.Picks[j].AvgAdvantage
				}
				return view.Picks[i].HeroID < view.Picks[j].HeroID
			})
			if limit > 0 && len(view.Picks) > limit {
				view.Picks = view.Picks[:limit]
			}
			if len(view.Picks) == 0 {
				view.Note = fmt.Sprintf("no hero has at least %d games against every enemy; lower --min-games", minGames)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "Best picks vs %s\n", strings.Join(view.Enemies, ", "))
				w := newTabWriter(out)
				fmt.Fprintf(w, "HERO\tADVANTAGE\tWIN%% VS\tGAMES\n")
				for _, p := range view.Picks {
					fmt.Fprintf(w, "%s\t%+.1f\t%.1f\t%d\n", p.Hero, p.AvgAdvantage*100, p.AvgWinRateVs*100, p.Games)
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&enemyCSV, "enemy", "", "Comma-separated enemy heroes (names, ids or shorthand like am,sf), up to 5")
	cmd.Flags().StringVar(&allyCSV, "ally", "", "Comma-separated heroes already picked by your team (excluded from suggestions)")
	cmd.Flags().IntVar(&bracket, "bracket", 0, "Rank bracket 1-8 for the bracket_win_rate column (needs synced hero-stats); 0 sums all")
	cmd.Flags().IntVar(&minGames, "min-games", 20, "Ignore matchups with fewer games than this")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum picks to return (0 for all)")
	wrapNovelAPIErrors(cmd)
	return cmd
}
