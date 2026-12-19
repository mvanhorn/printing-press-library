// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newXkcdRandomCmd(flags))
	})
}

func printComic(cmd *cobra.Command, flags *rootFlags, rec comicRec) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rec, flags)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "#%d  %s  (%s)\n%s\nAlt: %s\nImage: %s\n", rec.Num, rec.Title, rec.Date, rec.URL, rec.Alt, rec.Img)
	return nil
}

func newXkcdRandomCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "random",
		Short: "Show a random comic (from the local archive when synced, otherwise live)",
		Long: strings.Trim(`
Pick a random comic. With --data-source auto (default) a synced local
archive is used first and the live API is the fallback; live mode picks a
random number up to the current comic and skips comic 404.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli random
  xkcd-pp-cli random --agent --select num,title,url,alt`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pick a random xkcd comic")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if flags.dataSource != "live" {
				db, err := openXkcdStoreIfExists(ctx, xkcdDBPath(dbPath))
				if err != nil {
					return err
				}
				if db != nil {
					recs, qerr := queryComics(ctx, db, `ORDER BY RANDOM() LIMIT 1`)
					_ = db.Close()
					if qerr != nil {
						return qerr
					}
					if len(recs) == 1 {
						return printComic(cmd, flags, recs[0])
					}
				}
				if flags.dataSource == "local" {
					fmt.Fprintln(cmd.ErrOrStderr(), "hint: the local xkcd archive is empty; run: xkcd-pp-cli sync")
					if !wantsHumanTable(cmd.OutOrStdout(), flags) {
						return printJSONFiltered(cmd.OutOrStdout(), map[string]any{}, flags)
					}
					return nil
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			latest, ok, err := fetchComic(ctx, c, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !ok || latest.Num < 2 {
				return printComic(cmd, flags, latest)
			}
			for attempt := 0; attempt < 5; attempt++ {
				n := rand.IntN(latest.Num) + 1 // #nosec G404 -- picks a comic to show, not a security value
				if n == xkcdMissingComic {
					continue
				}
				if n == latest.Num {
					return printComic(cmd, flags, latest)
				}
				rec, found, err := fetchComic(ctx, c, n)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if found {
					return printComic(cmd, flags, rec)
				}
			}
			return printComic(cmd, flags, latest)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
