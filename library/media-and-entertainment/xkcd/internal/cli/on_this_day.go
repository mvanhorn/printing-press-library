// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// parseMonthDay parses MM-DD (or M-D) into month and day numbers.
func parseMonthDay(s string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(s), "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("--date must be MM-DD, got %q", s)
	}
	m, err1 := strconv.Atoi(parts[0])
	d, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, 0, fmt.Errorf("--date must be MM-DD, got %q", s)
	}
	return m, d, nil
}

func printComicList(cmd *cobra.Command, flags *rootFlags, recs []comicRec, empty string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), recs, flags)
	}
	if len(recs) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), empty)
		return nil
	}
	for _, r := range recs {
		fmt.Fprintf(cmd.OutOrStdout(), "%s  #%-5d %s\n", r.Date, r.Num, r.Title)
	}
	return nil
}

func newNovelOnThisDayCmd(flags *rootFlags) *cobra.Command {
	var date string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "on-this-day",
		Short: "List comics published on a calendar day across every year.",
		Long: strings.Trim(`
List every synced comic published on a month and day in any year, oldest
first. Defaults to today's date. Run 'xkcd-pp-cli sync' first.

Use this command for anniversary/throwback lookups by calendar day across years.
Do NOT use it for a year or date range; use 'published' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli on-this-day
  xkcd-pp-cli on-this-day --date 04-01 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "list comics published on this day")
			}
			var month, day int
			if strings.TrimSpace(date) == "" {
				now := time.Now()
				month, day = int(now.Month()), now.Day()
			} else {
				m, d, err := parseMonthDay(date)
				if err != nil {
					return usageErr(err)
				}
				month, day = m, d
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
			recs, err := queryComics(ctx, db, `WHERE CAST(month AS INTEGER) = ? AND CAST(day AS INTEGER) = ? ORDER BY num`, month, day)
			if err != nil {
				return err
			}
			return printComicList(cmd, flags, recs, fmt.Sprintf("No comics found for %02d-%02d.", month, day))
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Calendar day as MM-DD (default: today)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
