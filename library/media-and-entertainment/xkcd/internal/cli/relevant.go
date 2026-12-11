// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/store"
)

// topicAliases maps well-known topics to the comic people mean even when
// the comic's own text never uses those words (Bobby Tables never says "SQL").
var topicAliases = map[string][]int{
	"sql injection":                    {327},
	"bobby tables":                     {327},
	"little bobby tables":              {327},
	"xkcd 927":                         {927},
	"competing standards":              {927},
	"correct horse battery staple":     {936},
	"password entropy":                 {936},
	"nerd sniping":                     {356},
	"someone is wrong on the internet": {386},
	"duty calls":                       {386},
	"is it worth the time":             {1205},
	"dependency":                       {2347},
	"tiny project":                     {2347},
}

// boostRelevant puts exact title matches and known topic aliases ahead of
// plain bm25 order. Aliased comics not already in hits are loaded locally.
func boostRelevant(ctx context.Context, db *store.Store, topic string, hits []searchHit) ([]searchHit, error) {
	norm := normTitle(topic)
	top := 0.0
	if len(hits) > 0 {
		top = hits[0].Score
	}
	front := make([]searchHit, 0)
	seen := map[int]bool{}
	for _, n := range topicAliases[norm] {
		rec, ok, err := getLocalComic(ctx, db, n)
		if err != nil {
			return nil, err
		}
		if ok && !seen[n] {
			seen[n] = true
			front = append(front, searchHit{comicRec: rec, Score: top + 2, Snippet: rec.Alt})
		}
	}
	for _, h := range hits {
		if !seen[h.Num] && norm != "" && (normTitle(h.Title) == norm || normTitle(h.SafeTitle) == norm) {
			seen[h.Num] = true
			h.Score = top + 1
			front = append(front, h)
		}
	}
	out := front
	for _, h := range hits {
		if !seen[h.Num] {
			out = append(out, h)
		}
	}
	return out, nil
}

func newNovelRelevantCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "relevant [query]",
		Short: "Find the best comic to cite for a topic, ranked by title, alt text and transcript matches with a snippet.",
		Long: strings.Trim(`
Rank synced comics for a topic. Title matches weigh most, then alt text,
then transcript. Any word can match, so phrasing does not have to be exact.
Run 'xkcd-pp-cli sync' first.

Use this command to find the best xkcd to cite for a topic or situation, ranked with a snippet.
Do NOT use it for raw keyword lookup across all fields or for listing every match; use 'search' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli relevant 'password strength' --limit 3 --agent
  xkcd-pp-cli relevant "competing standards" --limit 1 --agent --select num,title,url,alt`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "query=password strength;--limit=3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rank relevant xkcd comics")
			}
			topic := strings.TrimSpace(strings.Join(args, " "))
			match := buildFTSQuery(topic, true)
			if match == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a topic is required, e.g. xkcd-pp-cli relevant 'password strength'"))
			}
			if limit <= 0 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			ctx := cmd.Context()
			path := xkcdDBPath(dbPath)
			if _, err := os.Stat(path); os.IsNotExist(err) {
				return emptyMirrorResult(cmd, flags, path)
			}
			db, err := openXkcdStoreIfExists(ctx, path)
			if err != nil {
				return err
			}
			defer db.Close()
			count, _, err := localComicStats(ctx, db)
			if err != nil {
				return err
			}
			hintIfLocalEmpty(cmd, flags, db, count)
			pool := limit * 3
			if pool < 25 {
				pool = 25
			}
			hits, err := ftsSearch(ctx, db, match, [4]float64{10, 10, 4, 1}, pool)
			if err != nil {
				return err
			}
			hits, err = boostRelevant(ctx, db, topic, hits)
			if err != nil {
				return err
			}
			if len(hits) > limit {
				hits = hits[:limit]
			}
			return printHits(cmd, flags, hits)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 3, "Number of ranked comics to return")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
