// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var band = regexp.MustCompile(`^(?:(Less than) |[0-9]+ to )?([0-9]+)$`)

func upperBound(label string) (int, bool) {
	m := band.FindStringSubmatch(strings.TrimSpace(label))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[2])
	if m[1] != "" {
		n--
	}
	return n, err == nil && n >= 0
}

func newNovelShortlistCmd(flags *rootFlags) *cobra.Command {
	var query string
	var maxProposals int
	cmd := &cobra.Command{Use: "shortlist", Short: "Rank recent jobs by proposal ceiling and explain exclusions", Example: "upwork-pp-cli shortlist --query wordpress --max-proposals 20 --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shortlist")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/listings/find", map[string]string{"query": query})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var page struct{ Jobs []map[string]any }
			if err = json.Unmarshal(raw, &page); err != nil {
				return err
			}
			matches, over, unbounded := []map[string]any{}, []map[string]any{}, []map[string]any{}
			for _, job := range page.Jobs {
				label, _ := job["proposals"].(string)
				n, ok := upperBound(label)
				if !ok {
					unbounded = append(unbounded, job)
					continue
				}
				job["proposalCeiling"] = n
				if n > maxProposals {
					over = append(over, job)
				} else {
					matches = append(matches, job)
				}
			}
			sort.SliceStable(matches, func(i, j int) bool { return matches[i]["proposalCeiling"].(int) < matches[j]["proposalCeiling"].(int) })
			return flags.printJSON(cmd, map[string]any{"matches": matches, "overLimit": over, "unknownOrOpenEnded": unbounded, "maxProposals": maxProposals, "query": query})
		}}
	cmd.Flags().StringVar(&query, "query", "wordpress", "Job search terms")
	cmd.Flags().IntVar(&maxProposals, "max-proposals", 20, "Largest acceptable upper bound")
	return cmd
}
