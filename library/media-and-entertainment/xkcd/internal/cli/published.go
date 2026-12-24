// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// publishedWindow converts the flags into an inclusive ISO date window.
func publishedWindow(year, month int, since, until string) (string, string, error) {
	from, to := "0000-01-01", "9999-12-31"
	if month != 0 && year == 0 {
		return "", "", fmt.Errorf("--month needs --year")
	}
	if month < 0 || month > 12 {
		return "", "", fmt.Errorf("--month must be 1-12, got %d", month)
	}
	if year != 0 {
		if year < 2005 || year > 9999 {
			return "", "", fmt.Errorf("--year must be a four-digit year from 2005, got %d", year)
		}
		if month != 0 {
			start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
			from = start.Format("2006-01-02")
			to = start.AddDate(0, 1, -1).Format("2006-01-02")
		} else {
			from = fmt.Sprintf("%04d-01-01", year)
			to = fmt.Sprintf("%04d-12-31", year)
		}
	}
	if since != "" {
		t, err := time.Parse("2006-01-02", since)
		if err != nil {
			return "", "", fmt.Errorf("--since must be YYYY-MM-DD, got %q", since)
		}
		if s := t.Format("2006-01-02"); s > from {
			from = s
		}
	}
	if until != "" {
		t, err := time.Parse("2006-01-02", until)
		if err != nil {
			return "", "", fmt.Errorf("--until must be YYYY-MM-DD, got %q", until)
		}
		if u := t.Format("2006-01-02"); u < to {
			to = u
		}
	}
	return from, to, nil
}

func newNovelPublishedCmd(flags *rootFlags) *cobra.Command {
	var year, month, limit int
	var since, until, dbPath string

	cmd := &cobra.Command{
		Use:   "published",
		Short: "List comics from a year, month, or date range, sorted by date.",
		Long: strings.Trim(`
List synced comics inside a date window, oldest first. Combine --year and
--month, or use --since/--until (YYYY-MM-DD). With no filters, lists the
most recent comics up to --limit. Run 'xkcd-pp-cli sync' first.

Use this command to list comics in a year, month or date range.
Do NOT use it for same-day-across-years lookups; use 'on-this-day' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli published --year 2009 --agent --select num,title,date
  xkcd-pp-cli published --since 2024-01-01 --until 2024-03-31`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "list comics by publication date")
			}
			from, to, err := publishedWindow(year, month, since, until)
			if err != nil {
				return usageErr(err)
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (no cap) or more"))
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
			unfiltered := year == 0 && since == "" && until == ""
			var recs []comicRec
			if unfiltered {
				// No window: the newest comics, shown oldest first.
				capN := limit
				if capN == 0 {
					capN = -1
				}
				recs, err = queryComics(ctx, db, `WHERE num IN (SELECT num FROM xkcd_comics ORDER BY pub_date DESC, num DESC LIMIT ?) ORDER BY pub_date, num`, capN)
			} else {
				clause := `WHERE pub_date >= ? AND pub_date <= ? AND pub_date != '' ORDER BY pub_date, num`
				if limit > 0 {
					recs, err = queryComics(ctx, db, clause+` LIMIT ?`, from, to, limit)
				} else {
					recs, err = queryComics(ctx, db, clause, from, to)
				}
			}
			if err != nil {
				return err
			}
			return printComicList(cmd, flags, recs, "No comics found in that window.")
		},
	}
	cmd.Flags().IntVar(&year, "year", 0, "Publication year, e.g. 2009")
	cmd.Flags().IntVar(&month, "month", 0, "Publication month 1-12 (requires --year)")
	cmd.Flags().StringVar(&since, "since", "", "Earliest publication date, YYYY-MM-DD")
	cmd.Flags().StringVar(&until, "until", "", "Latest publication date, YYYY-MM-DD")
	cmd.Flags().IntVar(&limit, "limit", 200, "Maximum comics to list (0 = no cap)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
