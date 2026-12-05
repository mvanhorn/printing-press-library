// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil"
)

type blastRow struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Downloads int64  `json:"downloads"`
}

type blastReport struct {
	Gem               string           `json:"gem"`
	TotalDependents   int              `json:"total_dependents"`
	ScannedDependents int              `json:"scanned_dependents"`
	MaxScan           int              `json:"max_scan"`
	Ranked            []blastRow       `json:"ranked"`
	TopDownloadsSum   int64            `json:"top_downloads_sum"`
	Note              string           `json:"note,omitempty"`
	FetchFailures     []rgFetchFailure `json:"fetch_failures,omitempty"`
}

func rankBlast(rows []blastRow, limit int) []blastRow {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Downloads != rows[j].Downloads {
			return rows[i].Downloads > rows[j].Downloads
		}
		return rows[i].Name < rows[j].Name
	})
	if limit >= 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func newNovelBlastRadiusCmd(flags *rootFlags) *cobra.Command {
	var limit, maxScan int
	cmd := &cobra.Command{
		Use:   "blast-radius <gem>",
		Short: "Rank a gem's dependents by downloads (the first --max-scan, default 50) to see who a breaking change would hit",
		Long: `Use this command to rank a gem's dependents by impact. Do NOT use it for the plain unranked name list; use 'gems reverse-dependencies' instead.

RubyGems returns dependents as bare names. This command looks up at most
--max-scan of them (10 requests per second) and ranks those by total
downloads. When a gem has more dependents than --max-scan, the ranking covers
only the scanned subset and the output says so.`,
		Example: strings.Trim(`
  rubygems-pp-cli blast-radius rack --limit 10
  rubygems-pp-cli blast-radius rake --max-scan 100 --agent --select ranked.name,ranked.downloads`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "gem=rack;--max-scan=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if limit < 1 || maxScan < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit and --max-scan must be at least 1")))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "blast-radius")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("gem name is required")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "blast-radius")
			}
			if cliutil.IsDogfoodEnv() && maxScan > 10 {
				maxScan = 10
			}
			gem := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var names []string
			if err := rgGet(ctx, c, "/api/v1/gems/"+rgEscape(gem)+"/reverse_dependencies.json", nil, &names); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			toScan := len(names)
			if toScan > maxScan {
				toScan = maxScan
			}
			rep := blastReport{Gem: gem, TotalDependents: len(names), MaxScan: maxScan, Ranked: []blastRow{}}
			rows := make([]blastRow, 0)
			attempted := 0
			var canceledErr error
			var firstErr error
			for i, name := range names {
				if i >= maxScan {
					break
				}
				if ctx.Err() != nil {
					canceledErr = ctx.Err()
					rep.Note = fmt.Sprintf("stopped after %d of %d lookups: %v", len(rows), toScan, canceledErr)
					break
				}
				attempted++
				var info rgGem
				if err := rgGet(ctx, c, rgGemPath(name), nil, &info); err != nil {
					if firstErr == nil {
						firstErr = err
					}
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: name, Error: err.Error()})
					if cerr := rgContextCancelErr(ctx, err); cerr != nil {
						canceledErr = cerr
						rep.Note = fmt.Sprintf("stopped after %d of %d lookups: %v", len(rows), toScan, canceledErr)
						break
					}
					continue
				}
				rows = append(rows, blastRow{Name: info.Name, Version: info.Version, Downloads: info.Downloads})
			}
			rep.ScannedDependents = len(rows)
			rep.Ranked = rankBlast(rows, limit)
			for _, r := range rep.Ranked {
				rep.TopDownloadsSum += r.Downloads
			}
			if rep.Note == "" && rep.TotalDependents > attempted {
				rep.Note = fmt.Sprintf("ranked %d of %d dependents (in API order); raise --max-scan to widen the ranking", attempted, rep.TotalDependents)
			}
			if len(rep.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d dependent lookups failed; ranking covers the remaining %d\n", len(rep.FetchFailures), attempted, len(rows))
			}
			var printErr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if rep.TotalDependents > attempted {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: sampled %d of %d dependents in API order; ranking is not global (raise --max-scan to widen)\n", attempted, rep.TotalDependents)
				}
				printErr = printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s: %d dependents, ranked %d by downloads\n", terminalText(w, gem), rep.TotalDependents, len(rep.Ranked))
				if len(rep.Ranked) == 0 {
					if rep.TotalDependents == 0 {
						fmt.Fprintln(w, "No dependents found.")
					} else {
						fmt.Fprintf(w, "All %d dependent lookups failed; see fetch_failures in --json output.\n", len(rep.FetchFailures))
					}
				} else {
					for i, r := range rep.Ranked {
						fmt.Fprintf(w, "%3d. %-40s %-12s %d\n", i+1, terminalText(w, r.Name), terminalText(w, r.Version), r.Downloads)
					}
				}
				if rep.Note != "" {
					fmt.Fprintln(w, "note: "+terminalText(w, rep.Note))
				}
			}
			if printErr != nil {
				return printErr
			}
			if canceledErr != nil {
				return classifyAPIErrorOnly(fmt.Errorf("blast-radius interrupted after %d of %d dependent lookups: %w", len(rows), toScan, canceledErr))
			}
			if toScan > 0 && len(rows) == 0 {
				return classifyAPIErrorOnly(fmt.Errorf("blast-radius failed: all %d dependent lookups failed: %w", len(rep.FetchFailures), firstErr))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 25, "Number of ranked dependents to return")
	cmd.Flags().IntVar(&maxScan, "max-scan", 50, "Maximum dependents to look up before ranking (each is one request)")
	return cmd
}
