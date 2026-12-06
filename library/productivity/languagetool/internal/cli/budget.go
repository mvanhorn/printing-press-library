// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelBudgetCmd(flags *rootFlags) *cobra.Command {
	var rate float64
	var bpm, maxBytes int
	var markdown, plain bool
	cmd := &cobra.Command{
		Use:   "budget <file> [file...]",
		Short: "Know how many requests and minutes a batch of files will take under the free-tier limits before sending anything.",
		Long: strings.Trim(`
Plan a batch offline. Runs the same chunker as check (Markdown-aware for .md
files) and reports requests per file, checked bytes and the minimum wall time
under the free-tier limits (20 requests/minute, 75KB/minute, 20KB/request).
No request is sent to LanguageTool.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli budget README.md CHANGELOG.md
  languagetool-pp-cli budget docs/*.md --rate 80 --bytes-per-min 300000`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "computed", "pp:happy-args": "file=README.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if rate < 0 || bpm < 0 || maxBytes <= 0 {
				return usageErr(fmt.Errorf("--rate and --bytes-per-min must be >= 0 and --max-request-bytes > 0"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "budget")
			}
			if len(args) == 0 {
				return usageErr(fmt.Errorf("at least one file is required"))
			}
			files := make([]lt.BudgetFile, 0, len(args))
			checked := 0
			for _, a := range args {
				b, err := os.ReadFile(a) // #nosec G304 -- reading user-named files is the command's purpose
				if err != nil {
					return usageErr(fmt.Errorf("reading %s: %w", a, err))
				}
				md := !plain && (markdown || lt.IsMarkdownFile(a))
				bf, c := lt.PlanFile(a, string(b), md, maxBytes)
				files = append(files, bf)
				checked += c
			}
			plan := lt.Summarize(files, checked, maxBytes, rate, bpm)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), plan, flags)
			}
			w := cmd.OutOrStdout()
			for _, f := range plan.Files {
				fmt.Fprintf(w, "%-40s %8d bytes  %3d request(s)\n", f.File, f.Bytes, f.Requests)
			}
			fmt.Fprintf(w, "total: %d request(s), %d encoded request bytes; minimum %.2f min at %.0f req/min and %d bytes/min (bottleneck: %s)\n",
				plan.TotalRequests, plan.CheckedBytes, plan.MinMinutes, rate, bpm, plan.Bottleneck)
			fmt.Fprintln(w, plan.Advice)
			return nil
		},
	}
	cmd.Flags().Float64Var(&rate, "rate", lt.FreeTierRequestsPerMinute, "Requests per minute allowed (free tier: 20)")
	cmd.Flags().IntVar(&bpm, "bytes-per-min", lt.FreeTierBytesPerMinute, "Encoded request bytes per minute allowed (free tier: 75000)")
	cmd.Flags().IntVar(&maxBytes, "max-request-bytes", lt.DefaultChunkBytes, "Bytes per request the chunker targets (free tier cap: 20000)")
	cmd.Flags().BoolVar(&markdown, "markdown", false, "Treat all inputs as Markdown (auto for .md files)")
	cmd.Flags().BoolVar(&plain, "plain-text", false, "Treat .md files as plain text")
	return cmd
}
