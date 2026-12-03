// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"github.com/spf13/cobra"
)

func newNovelPinsBriefCmd(flags *rootFlags) *cobra.Command {
	var refresh bool
	cmd := &cobra.Command{Use: "brief <keyword>", Short: "Get a compact profile of what wins for a keyword: annotations, median saves, Pin Score, grades, formats, title lengths", Example: "  pinclicks-pp-cli pins brief 'self care' --agent", Long: "Use this command to profile what wins for one keyword before writing pins. Do NOT use it to compare annotations across several keywords; use 'annotations top' instead.", Annotations: map[string]string{"pp:no-error-path-probe": "true", "mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "keyword=self care"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "pins brief")
		}
		if len(args) != 1 {
			return usageErr(fmt.Errorf("exactly one keyword is required"))
		}
		itemCtx, cancel := perItemCtx(cmd.Context(), flags)
		defer cancel()
		itemCmd := *cmd
		itemCmd.SetContext(itemCtx)
		pins, at, src, e := loadOrFetchTopPins(&itemCmd, flags, nil, args[0], refresh, flags.dataSource)
		if e != nil {
			return e
		}
		if pins == nil {
			pins = make([]map[string]any, 0)
		}
		metrics := briefMetrics(pins)
		out := map[string]any{"keyword": args[0], "captured_at": at, "source": src, "pins_considered": len(pins)}
		for k, v := range metrics {
			if k != "top_annotations" {
				out[k] = v
			}
		}
		anns := aggregateAnnotations([]string{args[0]}, [][]map[string]any{pins}, "count", 10)
		out["top_annotations"] = anns
		if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
			return err
		}
		if len(pins) == 0 {
			return notFoundErr(fmt.Errorf("no top pins found for %q", args[0]))
		}
		return nil
	}}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "force live top-pin fetch")
	return cmd
}
