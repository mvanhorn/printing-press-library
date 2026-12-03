// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/spf13/cobra"
)

func newNovelAnnotationsTopCmd(flags *rootFlags) *cobra.Command {
	var weight string
	var limit, maxLive int
	var refresh bool
	cmd := &cobra.Command{Use: "top <keyword>...", Short: "See which Pinterest interest annotations the top pins share across several keywords at once.", Example: "  pinclicks-pp-cli annotations top 'self care' 'self care routine' --agent", Long: "Use this command to find the annotations shared across several keywords' top pins. Do NOT use it to profile one keyword's whole top-pin set; use 'pins brief' instead. Do NOT use it to check one existing pin; use 'annotations gap' instead.", Annotations: map[string]string{"pp:no-error-path-probe": "true", "mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "keywords=self care,self care routine"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "annotations top")
		}
		if len(args) == 0 {
			return usageErr(fmt.Errorf("at least one keyword is required"))
		}
		if weight != "count" && weight != "position" && weight != "saves" {
			return usageErr(fmt.Errorf("--weight must be count, position, or saves"))
		}
		if maxLive < 0 {
			return usageErr(fmt.Errorf("--max-live must be non-negative"))
		}
		if limit < 0 {
			return usageErr(fmt.Errorf("--limit must be non-negative"))
		}
		ctx := cmd.Context()
		capLive := maxLive
		if cliutil.IsDogfoodEnv() && capLive > 2 {
			capLive = 2
		}
		live := 0
		kw := append([]string{}, args...)
		sets := make([][]map[string]any, 0, len(kw))
		fail := make([]map[string]any, 0)
		for _, k := range kw {
			itemCtx, itemCancel := perItemCtx(ctx, flags)
			itemCmd := *cmd
			itemCmd.SetContext(itemCtx)
			var pins []map[string]any
			var src string
			ds, err := capLiveDataSource(flags.dataSource, live, capLive)
			if err == nil {
				pins, _, src, err = loadOrFetchTopPins(&itemCmd, flags, nil, k, refresh, ds)
			}
			itemCancel()
			if err != nil {
				fail = append(fail, map[string]any{"keyword": k, "reason": err.Error()})
				sets = append(sets, []map[string]any{})
				continue
			}
			if src == "live" {
				live++
			}
			if len(pins) == 0 {
				fail = append(fail, map[string]any{"keyword": k, "reason": "no top-pin data available"})
			}
			sets = append(sets, pins)
		}
		validKw := make([]string, 0, len(kw))
		validSets := make([][]map[string]any, 0, len(kw))
		for i, s := range sets {
			if len(s) > 0 {
				validKw = append(validKw, kw[i])
				validSets = append(validSets, s)
			}
		}
		n := 0
		for _, s := range validSets {
			n += len(s)
		}
		if len(fail) > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d keywords had no top-pin data; shares computed over the remaining %d\n", len(fail), len(kw), n)
		}
		out := map[string]any{"keywords": kw, "pins_considered": n, "annotations": aggregateAnnotations(validKw, validSets, weight, limit), "fetch_failures": fail}
		if wantsHumanTable(cmd.OutOrStdout(), flags) {
			return printAutoTable(cmd.OutOrStdout(), mapsFromAny(out["annotations"]))
		}
		if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
			return err
		}
		if n == 0 {
			// Nothing to rank: tell agents and scripts this was a miss, not an empty success.
			return notFoundErr(fmt.Errorf("no top-pin data for %s", strings.Join(kw, ", ")))
		}
		return nil
	}}
	cmd.Flags().StringVar(&weight, "weight", "count", "annotation score weight: count, position, or saves")
	cmd.Flags().IntVar(&limit, "limit", 30, "maximum annotations to return")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "force live top-pin fetches")
	cmd.Flags().IntVar(&maxLive, "max-live", 10, "maximum live top-pin fetches")
	return cmd
}
func mapsFromAny(v any) []map[string]any {
	if a, ok := v.([]map[string]any); ok {
		return a
	}
	return make([]map[string]any, 0)
}
