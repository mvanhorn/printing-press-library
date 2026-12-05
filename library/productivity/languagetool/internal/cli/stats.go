// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelStatsCmd(flags *rootFlags) *cobra.Command {
	var by, since, file string
	var limit int
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "See which rules, categories, issue types or files produce the most matches across every stored check run.",
		Long: strings.Trim(`
Use this command to see which LanguageTool rules, categories, issue types or files
produce the most matches across stored check runs. Do NOT use it for generic store
row counts or command usage; use the built-in analytics instead.

Every check, fix, baseline and changed run is stored locally; stats groups those
matches and reports counts, runs, files, matches per 1,000 checked words and a
sample message.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli stats --by rule
  languagetool-pp-cli stats --by category --since 30d --agent
  languagetool-pp-cli stats --by file --limit 5`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			switch by {
			case "rule", "category", "issue-type", "file":
			default:
				return usageErr(fmt.Errorf("%w %q (want rule, category, issue-type or file)", lt.ErrUnknownGroup, by))
			}
			var sinceT time.Time
			if since != "" {
				d, err := parseLTDuration(since)
				if err != nil {
					return usageErr(err)
				}
				sinceT = time.Now().Add(-d)
			}
			if limit <= 0 {
				return usageErr(fmt.Errorf("--limit must be positive"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stats")
			}
			dbPath := defaultDBPath("languagetool-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history at %s\nrun: languagetool-pp-cli check <file> first\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]lt.StatRow, 0), flags)
				}
				return nil
			}
			st, err := openLTStore(cmd.Context())
			if err != nil {
				return err
			}
			defer st.Close()
			rows, words, err := lt.StatsBy(cmd.Context(), st.DB(), by, sinceT, file, limit)
			if errors.Is(err, lt.ErrUnknownGroup) {
				return usageErr(err)
			}
			if err != nil {
				return storeErr(err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No stored matches yet. Run 'languagetool-pp-cli check <file>' first.")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-36s %8s %5s %6s %9s  %s\n", strings.ToUpper(by), "MATCHES", "RUNS", "FILES", "PER-1K", "SAMPLE")
			for _, r := range rows {
				sample := r.SampleMessage
				if r := []rune(sample); len(r) > 60 {
					sample = string(r[:57]) + "..."
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-36s %8d %5d %6d %9.2f  %s\n",
					terminalText(cmd.OutOrStdout(), r.Key), r.Matches, r.Runs, r.Files, r.PerThousand, terminalText(cmd.OutOrStdout(), sample))
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "%d words checked in matching runs\n", words)
			return nil
		},
	}
	cmd.Flags().StringVar(&by, "by", "rule", "Group by: rule, category, issue-type or file")
	cmd.Flags().StringVar(&since, "since", "", "Only runs newer than this duration, e.g. 7d, 24h, 30m")
	cmd.Flags().StringVar(&file, "file", "", "Only matches from this file path (matches_per_1k_words is 0 with --file: word counts are per run)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum groups to return")
	return cmd
}

// parseLTDuration accepts Go durations plus a d (day) and w (week) suffix.
func parseLTDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	mult := time.Duration(0)
	switch {
	case strings.HasSuffix(s, "d"):
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "w"):
		mult = 7 * 24 * time.Hour
	}
	if mult > 0 {
		var n int
		if _, err := fmt.Sscanf(strings.TrimRight(s, "dw"), "%d", &n); err != nil || n < 0 {
			return 0, fmt.Errorf("invalid duration %q (use e.g. 7d, 24h, 2w)", s)
		}
		return time.Duration(n) * mult, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (use e.g. 7d, 24h, 2w)", s)
	}
	return d, nil
}
