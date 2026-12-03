// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"net/url"
	"strings"
)

func newNovelAnnotationsGapCmd(flags *rootFlags) *cobra.Command {
	var keyword string
	var minShare float64
	cmd := &cobra.Command{Use: "gap <pin-url-or-id>", Short: "List the winning annotations one of your pins is missing for a target keyword.", Example: "  pinclicks-pp-cli annotations gap 191051209189753405 --keyword 'self care' --agent", Long: "Use this command to audit one of your pins against a keyword's winners. Do NOT use it for aggregate annotation rankings; use 'annotations top' instead.", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "pin=191051209189753405;--keyword=self care"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "annotations gap")
		}
		if len(args) == 0 {
			return usageErr(fmt.Errorf("pin URL or id is required"))
		}
		if strings.TrimSpace(keyword) == "" {
			return usageErr(fmt.Errorf("--keyword is required"))
		}
		if minShare < 0 || minShare > 1 {
			return usageErr(fmt.Errorf("--min-share must be between 0 and 1"))
		}
		pinURL, err := normalizePinInput(args[0])
		if err != nil {
			return usageErr(err)
		}
		ctx, cancel := boundCtx(cmd.Context(), flags)
		defer cancel()
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		pins, err := fetchPinStats(ctx, c, []string{pinURL})
		if err != nil {
			return err
		}
		if len(pins) == 0 {
			return fmt.Errorf("pin not found")
		}
		p := pins[0]
		id := p["id"]
		if id == nil {
			id = p["numeric_pin_id"]
		}
		tp, _, _, err := loadOrFetchTopPins(cmd, flags, c, keyword, false, flags.dataSource)
		if err != nil {
			return err
		}
		shares := aggregateAnnotations([]string{keyword}, [][]map[string]any{tp}, "count", -1)
		shared, missing := pinAnnotationsGap(annotationStrings(p["visual_annotation"]), shares, minShare)
		out := map[string]any{"pin_id": id, "pin_title": p["title"], "keyword": keyword, "pin_annotations": annotationStrings(p["visual_annotation"]), "shared": shared, "missing": missing, "top_pins_considered": len(tp)}
		if len(annotationStrings(p["visual_annotation"])) == 0 {
			out["note"] = "pin has no annotations"
		}
		return printJSONFiltered(cmd.OutOrStdout(), out, flags)
	}}
	cmd.Flags().StringVar(&keyword, "keyword", "", "keyword to compare against")
	cmd.Flags().Float64Var(&minShare, "min-share", .05, "minimum top-pin annotation share")
	_ = url.URL{}
	return cmd
}
