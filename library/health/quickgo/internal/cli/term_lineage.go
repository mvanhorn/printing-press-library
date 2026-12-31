// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type termLineageRow struct {
	Term     string `json:"term"`
	Ancestor string `json:"ancestor"`
	Name     string `json:"name"`
	Aspect   string `json:"aspect"`
	Depth    int    `json:"depth"`
	Shared   bool   `json:"shared,omitempty"`
}

func newNovelTermLineageCmd(flags *rootFlags) *cobra.Command {
	var flagRelations, flagCommonWith string

	cmd := &cobra.Command{
		Use:   "lineage <GO-ID>",
		Short: "List a term's named ancestors from the root down with depth, or only the ancestors two terms share.",
		Long: "Lists every ancestor of a GO term with its name, ordered from the root down, with depth measured as " +
			"the number of the term's own ancestors each ancestor has. With --common-with, only ancestors shared by both " +
			"terms are listed; the deepest shared ancestor is the lowest common ancestor.",
		Example:     "  quickgo-pp-cli term lineage GO:0006915 --agent\n  quickgo-pp-cli term lineage GO:0006915 --common-with GO:0006954",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "go-id=GO:0006915"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageErr(fmt.Errorf("a GO term ID is required\nUsage: %s", cmd.UseLine()))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "term lineage")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			suffix := "/ancestors"
			if flagRelations != "" {
				suffix += "?relations=" + url.QueryEscape(flagRelations)
			}
			ancestorsOf := func(id string) (string, []string, error) {
				ts, err := qgTerms(ctx, c, []string{id}, suffix)
				if err != nil {
					return "", nil, err
				}
				if len(ts) == 0 {
					return "", nil, fmt.Errorf("GO term %s not found", id)
				}
				return ts[0].ID, ts[0].Ancestors, nil
			}
			term := strings.TrimSpace(args[0])
			primary, anc, err := ancestorsOf(term)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			keep := anc
			if flagCommonWith != "" {
				_, other, err := ancestorsOf(flagCommonWith)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				set := map[string]bool{}
				for _, a := range other {
					set[a] = true
				}
				keep = nil
				for _, a := range anc {
					if set[a] {
						keep = append(keep, a)
					}
				}
			}
			// Depth: how many of the term's ancestors are themselves ancestors of this node.
			ancSet := map[string]bool{}
			for _, a := range anc {
				ancSet[a] = true
			}
			details, err := qgTerms(ctx, c, qgUnique(keep), suffix)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			names, err := qgTermNames(ctx, c, keep)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := []termLineageRow{}
			for _, d := range details {
				if flagCommonWith == "" && qgLineageIsSelf(d.ID, term, primary) {
					continue // QuickGO lists a term as its own ancestor
				}
				depth := 0
				for _, a := range d.Ancestors {
					if a != d.ID && ancSet[a] {
						depth++
					}
				}
				rows = append(rows, termLineageRow{Term: term, Ancestor: d.ID, Name: names[d.ID].Name, Aspect: names[d.ID].Aspect, Depth: depth, Shared: flagCommonWith != ""})
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Depth != rows[j].Depth {
					return rows[i].Depth < rows[j].Depth
				}
				return rows[i].Ancestor < rows[j].Ancestor
			})
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(rows) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "No results.")
					return nil
				}
				for _, r := range rows {
					fmt.Fprintf(cmd.OutOrStdout(), "%s%s  %s\n", strings.Repeat("  ", r.Depth), r.Ancestor, r.Name)
				}
				return nil
			}
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagRelations, "relations", "", "Comma-separated relationships to follow (default is_a,part_of,occurs_in,regulates)")
	cmd.Flags().StringVar(&flagCommonWith, "common-with", "", "Second GO term; list only ancestors both terms share")
	return cmd
}

// qgLineageIsSelf reports whether an ancestor row is the queried term itself.
// A secondary-ID input resolves to its primary ID, so compare against both.
func qgLineageIsSelf(ancestorID, input, primary string) bool {
	return ancestorID == input || (primary != "" && ancestorID == primary)
}
