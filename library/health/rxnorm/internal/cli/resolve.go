// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var file string
	var noApprox bool
	cmd := &cobra.Command{
		Use:   "resolve [drug-or-ndc...]",
		Short: "Turn any drug string, misspelling, or NDC into the best RXCUI with match method and confidence.",
		Long: strings.Trim(`
Use this command to turn messy drug strings or NDCs into one best RXCUI with match method and confidence.
Do NOT use this command for a full drug profile; use 'card' instead.

The cascade is: exact/normalized name match, then approximate match, then
spelling suggestions. NDC-shaped input (4-4-2, 5-3-2, 5-4-1 or 11 digits) is
normalized to NDC11 and mapped through RxNorm, falling back to NDC history.
Calls are capped at NLM's 20 requests per second. Output is one object for a
single positional input and an array otherwise (including any --file input).`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli resolve 'lipitor 20 mg' --agent
  rxnorm-pp-cli resolve aspirin ambienn 0071-0155-23
  rxnorm-pp-cli resolve --file meds.txt --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "drug=lipitor 20 mg"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			inputs, err := collectInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("provide at least one drug name or NDC as an argument or via --file"))
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			// --timeout bounds each lookup, not the whole batch, so long
			// --file inputs are not cut off partway by a single deadline.
			results := make([]resolveResult, 0, len(inputs))
			for _, in := range inputs {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				results = append(results, resolveInput(ctx, c, in, !noApprox))
				cancel()
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([][]string, 0, len(results))
				for _, r := range results {
					note := r.Note
					if r.Error != "" {
						note = r.Error
					}
					rows = append(rows, []string{r.Input, r.RxCUI, r.Name, r.TTY, r.Method, r.Confidence, note})
				}
				if err := flags.printTable(cmd, []string{"INPUT", "RXCUI", "NAME", "TTY", "METHOD", "CONFIDENCE", "NOTE"}, rows); err != nil {
					return err
				}
				errs := make([]string, 0, len(results))
				for _, r := range results {
					errs = append(errs, r.Error)
				}
				return allRowsFailed(errs)
			}
			errs := make([]string, 0, len(results))
			for _, r := range results {
				errs = append(errs, r.Error)
			}
			var perr error
			if len(args) == 1 && file == "" {
				perr = printJSONFilteredKeep(cmd.OutOrStdout(), results[0], flags, "error")
			} else {
				perr = printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, "error")
			}
			if perr != nil {
				return perr
			}
			return allRowsFailed(errs)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read one drug name or NDC per line from this file ('-' for stdin)")
	cmd.Flags().BoolVar(&noApprox, "exact-only", false, "Skip the approximate and spelling fallbacks")
	return cmd
}
