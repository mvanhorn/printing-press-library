// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/store"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newXkcdSearchCmd(flags))
	})
}

// searchHit is a ranked full-text match.
type searchHit struct {
	comicRec
	Score   float64 `json:"score"`
	Snippet string  `json:"snippet"`
}

var ftsTokenRe = regexp.MustCompile(`[\p{L}\p{N}']+`)

// rankStopwords are dropped from any-word (relevant) queries.
var rankStopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true, "be": true, "by": true,
	"for": true, "from": true, "how": true, "i": true, "in": true, "is": true, "it": true, "of": true,
	"on": true, "or": true, "that": true, "the": true, "this": true, "to": true, "was": true, "what": true,
	"with": true, "about": true, "xkcd": true, "comic": true, "there": true, "one": true,
}

// ftsTokens splits free text into FTS-safe bare tokens.
func ftsTokens(q string) []string {
	raw := ftsTokenRe.FindAllString(strings.ToLower(q), -1)
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		t = strings.Trim(t, "'")
		if t == "" {
			continue
		}
		out = append(out, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
	}
	return out
}

// buildFTSQuery joins tokens with AND (all terms) or OR (any term).
func buildFTSQuery(q string, any bool) string {
	toks := ftsTokens(q)
	if any {
		// Any-word ranking: drop filler words that would match most comics.
		kept := make([]string, 0, len(toks))
		for _, t := range toks {
			if !rankStopwords[strings.Trim(t, `"`)] {
				kept = append(kept, t)
			}
		}
		if len(kept) > 0 {
			toks = kept
		}
	}
	if len(toks) == 0 {
		return ""
	}
	sep := " AND "
	if any {
		sep = " OR "
	}
	return strings.Join(toks, sep)
}

// ftsSearch runs a weighted bm25 query and returns hits, best first.
// Weights are per column: num (unindexed), title, safe_title, alt, transcript.
func ftsSearch(ctx context.Context, db *store.Store, match string, weights [4]float64, limit int) ([]searchHit, error) {
	if limit <= 0 {
		limit = 10
	}
	q := fmt.Sprintf(`SELECT f.num, bm25(xkcd_comics_fts, 0.0, %g, %g, %g, %g) AS score,
		snippet(xkcd_comics_fts, -1, '[', ']', '…', 12)
		FROM xkcd_comics_fts f
		WHERE xkcd_comics_fts MATCH ?
		ORDER BY score
		LIMIT ?`, weights[0], weights[1], weights[2], weights[3])
	rows, err := db.DB().QueryContext(ctx, q, match, limit)
	if err != nil {
		return nil, fmt.Errorf("searching local archive: %w", err)
	}
	type hitKey struct {
		num     int
		score   float64
		snippet string
	}
	keys := make([]hitKey, 0)
	for rows.Next() {
		var k hitKey
		if err := rows.Scan(&k.num, &k.score, &k.snippet); err != nil {
			_ = rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	hits := make([]searchHit, 0, len(keys))
	for _, k := range keys {
		rec, ok, err := getLocalComic(ctx, db, k.num)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		// bm25 is lower-is-better and negative; flip it so higher is better.
		hits = append(hits, searchHit{comicRec: rec, Score: -k.score, Snippet: cleanText(k.snippet)})
	}
	return hits, nil
}

func printHits(cmd *cobra.Command, flags *rootFlags, hits []searchHit) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), hits, flags)
	}
	if len(hits) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No matching comics found.")
		return nil
	}
	for _, h := range hits {
		fmt.Fprintf(cmd.OutOrStdout(), "#%d  %s  (%s)\n    %s\n    %s\n", h.Num, h.Title, h.Date, h.Snippet, h.URL)
	}
	return nil
}

func newXkcdSearchCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	var limit int
	var anyTerm bool
	cmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Full-text search the local archive (title, alt text, transcript)",
		Long: strings.Trim(`
Search the synced archive with SQLite FTS5. By default every word must
match somewhere in the title, alt text or transcript; --any matches any word.
Run 'xkcd-pp-cli sync' first.

Use this command for raw keyword lookup across all fields.
Do NOT use it to pick the single best comic for a topic; use 'relevant' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli search woodpecker
  xkcd-pp-cli search "regular expressions" --limit 5 --agent --select num,title,url`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "query=woodpecker"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "search local xkcd archive")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			match := buildFTSQuery(query, anyTerm)
			if match == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a search query is required, e.g. xkcd-pp-cli search woodpecker"))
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
			hits, err := ftsSearch(ctx, db, match, [4]float64{3, 3, 2, 1}, limit)
			if err != nil {
				return err
			}
			return printHits(cmd, flags, hits)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum results to return")
	cmd.Flags().BoolVar(&anyTerm, "any", false, "Match any word instead of all words")
	return cmd
}
