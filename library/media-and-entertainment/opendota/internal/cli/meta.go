// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: hero tier list from the synced hero-stats table.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type metaRow struct {
	HeroID   int     `json:"hero_id"`
	Hero     string  `json:"hero"`
	Picks    int     `json:"picks"`
	Wins     int     `json:"wins"`
	WinRate  float64 `json:"win_rate"`
	Bans     int     `json:"bans,omitempty"`
	Contests int     `json:"contests,omitempty"`
}

type metaView struct {
	Scope    string    `json:"scope"`
	MinPicks int       `json:"min_picks"`
	Heroes   []metaRow `json:"heroes"`
	Note     string    `json:"note,omitempty"`
}

func newNovelMetaCmd(flags *rootFlags) *cobra.Command {
	var bracket int
	var pro bool
	var minPicks int
	var limit int
	var sortBy string

	cmd := &cobra.Command{
		Use:   "meta",
		Short: "Hero tier list for a rank bracket or the pro scene, sorted by win rate with a minimum-picks floor.",
		Long: strings.Trim(`
Hero tier list computed from the locally synced hero stats (zero API calls).

Use this command for ranked hero win/pick rankings per bracket or pro pick/ban.
Do NOT use it for one hero's raw stats row; use 'hero-stats' instead.

Brackets: 1 Herald, 2 Guardian, 3 Crusader, 4 Archon, 5 Legend, 6 Ancient,
7 Divine, 8 Immortal. Without --bracket all brackets are summed.
Run 'opendota-pp-cli sync --resources heroes,hero-stats' first.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli meta --bracket 5 --min-picks 1000 --agent
  opendota-pp-cli meta --pro --sort contests --limit 15`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if bracket < 0 || bracket > 8 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--bracket must be 1-8 (or 0 for all brackets), got %d", bracket))
			}
			switch sortBy {
			case "win-rate", "picks", "contests":
			default:
				return usageErr(fmt.Errorf("--sort must be win-rate, picks or contests, got %q", sortBy))
			}
			if pro && !cmd.Flags().Changed("min-picks") {
				// Pro samples are small (tens of picks per patch window), so the
				// public-bracket default floor would hide every hero.
				minPicks = 1
			}
			if sortBy == "contests" && !pro {
				return usageErr(fmt.Errorf("--sort contests needs --pro (bans are only reported for pro matches)"))
			}
			if pro && bracket != 0 {
				return usageErr(fmt.Errorf("--pro and --bracket cannot be combined"))
			}
			if minPicks < 0 {
				return usageErr(fmt.Errorf("--min-picks must be 0 or more, got %d", minPicks))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more, got %d", limit))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "meta")
			}
			dbPath := defaultDBPath("opendota-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: opendota-pp-cli sync --resources heroes,hero-stats\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), metaView{Scope: "none", Heroes: make([]metaRow, 0), Note: "no local mirror; run: opendota-pp-cli sync --resources heroes,hero-stats"}, flags)
				}
				return nil
			}
			db, err := openStoreForRead(cmd.Context(), "opendota-pp-cli")
			if err != nil {
				return err
			}
			if db != nil {
				defer db.Close()
			}
			if !hintIfUnsynced(cmd, db, "hero-stats") {
				hintIfStale(cmd, db, "hero-stats", flags.maxAge)
			}
			rows, err := localResourceRows(cmd.Context(), db, "hero-stats")
			if err != nil {
				return err
			}
			view := metaView{Scope: "all brackets", MinPicks: minPicks, Heroes: make([]metaRow, 0)}
			if pro {
				view.Scope = "pro"
			} else if bracket > 0 {
				view.Scope = fmt.Sprintf("bracket %d (%s)", bracket, strings.Fields(rankTierLabel(bracket*10 + 1))[0])
			}
			for _, r := range rows {
				var picks, wins float64
				row := metaRow{HeroID: int(numField(r, "id")), Hero: strField(r, "localized_name")}
				if pro {
					picks, wins = numField(r, "pro_pick"), numField(r, "pro_win")
					row.Bans = int(numField(r, "pro_ban"))
					row.Contests = int(picks) + row.Bans
				} else {
					picks, wins = bracketRate(r, bracket)
				}
				if int(picks) < minPicks || picks == 0 {
					continue
				}
				row.Picks, row.Wins, row.WinRate = int(picks), int(wins), ratio(wins, picks)
				view.Heroes = append(view.Heroes, row)
			}
			sort.SliceStable(view.Heroes, func(i, j int) bool {
				a, b := view.Heroes[i], view.Heroes[j]
				switch sortBy {
				case "picks":
					return a.Picks > b.Picks
				case "contests":
					return a.Contests > b.Contests
				}
				return a.WinRate > b.WinRate
			})
			if limit > 0 && len(view.Heroes) > limit {
				view.Heroes = view.Heroes[:limit]
			}
			if len(rows) == 0 {
				view.Note = "no hero stats in the local store; run 'opendota-pp-cli sync --resources heroes,hero-stats'"
			} else if len(view.Heroes) == 0 && bracket == 8 {
				view.Note = "OpenDota reports no hero picks for bracket 8 (Immortal); use --bracket 7 or --pro"
			} else if len(view.Heroes) == 0 {
				view.Note = fmt.Sprintf("no hero reached --min-picks %d in scope %s; lower --min-picks", minPicks, view.Scope)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := newTabWriter(cmd.OutOrStdout())
				if pro {
					fmt.Fprintf(w, "HERO\tPICKS\tWINS\tWIN%%\tBANS\n")
				} else {
					fmt.Fprintf(w, "HERO\tPICKS\tWINS\tWIN%%\n")
				}
				for _, h := range view.Heroes {
					if pro {
						fmt.Fprintf(w, "%s\t%d\t%d\t%.1f\t%d\n", h.Hero, h.Picks, h.Wins, h.WinRate*100, h.Bans)
					} else {
						fmt.Fprintf(w, "%s\t%d\t%d\t%.1f\n", h.Hero, h.Picks, h.Wins, h.WinRate*100)
					}
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&bracket, "bracket", 0, "Rank bracket 1-8 (1 Herald ... 5 Legend ... 8 Immortal); 0 sums all brackets")
	cmd.Flags().BoolVar(&pro, "pro", false, "Rank by professional matches (pro picks, wins and bans) instead of a rank bracket")
	cmd.Flags().IntVar(&minPicks, "min-picks", 100, "Skip heroes with fewer picks than this in the chosen scope (default 100; 1 with --pro)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum heroes to return (0 for all)")
	cmd.Flags().StringVar(&sortBy, "sort", "win-rate", "Sort by win-rate, picks, or contests (picks+bans, with --pro)")
	return cmd
}
