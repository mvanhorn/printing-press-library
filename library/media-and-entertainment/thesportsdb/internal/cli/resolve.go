// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/store"
)

// resolveCandidate is one team offered for a name.
type resolveCandidate struct {
	IDTeam   string  `json:"id_team"`
	Team     string  `json:"team"`
	League   string  `json:"league,omitempty"`
	LeagueID string  `json:"id_league,omitempty"`
	Country  string  `json:"country,omitempty"`
	Sport    string  `json:"sport,omitempty"`
	Reason   string  `json:"reason"`
	Score    float64 `json:"score"`
}

// resolveResult is the answer for one input name.
type resolveResult struct {
	Name        string `json:"name"`
	MatchedFrom string `json:"matched_from"`
	Ambiguous   bool   `json:"ambiguous"`
	// Confident is true only for exactly one exact, alternate or short-name match.
	// Prefix and whole-word matches are never confident.
	Confident bool `json:"confident"`
	// LiveUnavailable is true when the live search failed in auto mode and
	// only saved teams were matched.
	LiveUnavailable bool               `json:"live_unavailable,omitempty"`
	Candidates      []resolveCandidate `json:"candidates"`
	Note            string             `json:"note,omitempty"`
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var flagSport string
	var flagCountry string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "resolve [name...]",
		Short: "Turn team names into TheSportsDB team IDs, one at a time or in bulk, with the reason each one matched.",
		Long: "Turn team names into TheSportsDB team IDs, one at a time or in bulk, with the reason each one matched.\n\n" +
			"Use this command to map team names to TheSportsDB team IDs, in bulk or with sport and country filters. " +
			"Do NOT use this command for free-text browsing of synced records; use 'search' instead.\n\n" +
			"It matches against teams saved locally (by main, alternate and short name) and TheSportsDB's team " +
			"search (one call per name), and saves what it finds. It never guesses: " +
			"names with no exact, alternate, short-name, prefix or whole-word match get no candidates. " +
			"'confident' is true only when exactly one team matches by exact, alternate or short name; use the ID " +
			"without review only then. With --data-source local, 'confident' only covers teams saved locally. 'ambiguous' is true when two or more teams match strongly. " +
			"Pass '-' to read names from stdin, one per line.",
		Example: strings.Trim(`
  thesportsdb-pp-cli resolve Arsenal --sport Soccer --country England
  thesportsdb-pp-cli resolve Arsenal Spurs "Man City" --agent
  printf 'Arsenal\nChelsea\n' | thesportsdb-pp-cli resolve - --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "name=Arsenal;--sport=Soccer",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			names, err := resolveNames(cmd, args)
			if err != nil {
				return err
			}
			if len(names) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give at least one team name, or '-' to read names from stdin"))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			useLocal := flags.dataSource != "live"
			useLive := flags.dataSource != "local"

			var db *store.Store
			if useLive {
				db, err = openTSDBStore(ctx)
			} else {
				db, err = openTSDBStoreIfExists(ctx)
			}
			if err != nil {
				return err
			}
			if db != nil {
				defer db.Close()
			}

			local := make([]sportsdb.Team, 0)
			if useLocal && db != nil {
				local, err = storedTeams(ctx, db)
				if err != nil {
					return err
				}
			}

			results := make([]resolveResult, 0, len(names))
			for _, name := range names {
				res := resolveResult{Name: name, MatchedFrom: "local", Candidates: make([]resolveCandidate, 0)}
				matches := sportsdb.MatchTeams(name, local, flagSport, flagCountry)
				// Always ask the live search when allowed: a strong local match alone
				// cannot rule out another team with the same name that is not saved.
				if useLive {
					found, err := searchTeamsLive(ctx, flags, db, name)
					if err != nil {
						if flags.dataSource != "auto" || !liveUnavailable(err) {
							return err
						}
						// Keep the saved answer, but never call it confident: the live
						// check that could reveal a same-named team did not run.
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: live team search failed for %q; using saved teams only: %v\n", name, err)
						res.MatchedFrom = "local (live unavailable)"
						res.LiveUnavailable = true
					}
					if len(found) > 0 {
						res.MatchedFrom = "local+live"
						if len(matches) == 0 {
							res.MatchedFrom = "live"
						}
					}
					local = append(local, found...)
					matches = sportsdb.MatchTeams(name, local, flagSport, flagCountry)
				}
				for i, m := range matches {
					if i >= flagLimit {
						break
					}
					res.Candidates = append(res.Candidates, resolveCandidate{
						IDTeam: m.Team.IDTeam, Team: m.Team.StrTeam, League: m.Team.StrLeague, LeagueID: m.Team.IDLeague,
						Country: m.Team.StrCountry, Sport: m.Team.StrSport, Reason: m.Reason, Score: m.Score,
					})
				}
				res.Ambiguous = sportsdb.Ambiguous(matches)
				res.Confident = sportsdb.Confident(matches) && !res.LiveUnavailable
				if len(res.Candidates) == 0 {
					res.Note = "no team matched; try the full club name, drop --sport/--country, or sync the league's teams"
				}
				results = append(results, res)
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), results, flags)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tID\tTEAM\tLEAGUE\tCOUNTRY\tREASON\tSOURCE")
			for _, r := range results {
				if len(r.Candidates) == 0 {
					fmt.Fprintf(tw, "%s\t-\t(no match)\t\t\t\t%s\n", r.Name, r.MatchedFrom)
					continue
				}
				for _, c := range r.Candidates {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Name, c.IDTeam, c.Team, c.League, c.Country, c.Reason, r.MatchedFrom)
				}
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&flagSport, "sport", "", "Only match teams in this sport, for example Soccer or Basketball")
	cmd.Flags().StringVar(&flagCountry, "country", "", "Only match teams from this country, for example England")
	cmd.Flags().IntVar(&flagLimit, "limit", 3, "Most candidates to return per name")
	return cmd
}

// resolveNames returns the names from the arguments, reading stdin for '-'.
func resolveNames(cmd *cobra.Command, args []string) ([]string, error) {
	names := make([]string, 0, len(args))
	for _, a := range args {
		if a != "-" {
			if s := strings.TrimSpace(a); s != "" {
				names = append(names, s)
			}
			continue
		}
		sc := bufio.NewScanner(cmd.InOrStdin())
		for sc.Scan() {
			if s := strings.TrimSpace(sc.Text()); s != "" {
				names = append(names, s)
			}
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("reading names from stdin: %w", err)
		}
	}
	return names, nil
}

// storedTeams reads every team saved in the local store.
// Rows are drained before decoding so no query runs while rows are open.
func storedTeams(ctx context.Context, db *store.Store) ([]sportsdb.Team, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM resources WHERE resource_type = ?`, tsdbTeamsResource)
	if err != nil {
		return nil, fmt.Errorf("querying stored teams: %w", err)
	}
	raws := make([]string, 0)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("reading stored team: %w", err)
		}
		raws = append(raws, data)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("reading stored teams: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	teams := make([]sportsdb.Team, 0, len(raws))
	for _, data := range raws {
		var t sportsdb.Team
		if err := json.Unmarshal([]byte(data), &t); err != nil {
			return nil, fmt.Errorf("decoding stored team: %w", err)
		}
		if t.IDTeam != "" {
			teams = append(teams, t)
		}
	}
	return teams, nil
}

// searchTeamsLive asks TheSportsDB's team search for a name and saves the
// teams it returns.
func searchTeamsLive(ctx context.Context, flags *rootFlags, db *store.Store, name string) ([]sportsdb.Team, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	data, err := c.GetNoCache(ctx, "/searchteams.php", map[string]string{"t": name})
	if err != nil {
		var rl *cliutil.RateLimitError
		if errors.As(err, &rl) {
			return nil, rateLimitErr(fmt.Errorf("searching TheSportsDB for %q: %w", name, err))
		}
		return nil, fmt.Errorf("searching TheSportsDB for %q: %w", name, err)
	}
	teams, raws, err := sportsdb.ParseTeamList(data)
	if err != nil {
		return nil, err
	}
	for i, t := range teams {
		if err := replaceResource(db, tsdbTeamsResource, t.IDTeam, json.RawMessage(raws[i])); err != nil {
			return nil, fmt.Errorf("saving team %s: %w", t.IDTeam, err)
		}
	}
	return teams, nil
}
