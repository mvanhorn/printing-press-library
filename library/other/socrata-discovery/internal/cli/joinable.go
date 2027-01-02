// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type joinAsset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Domain  string `json:"domain"`
	Columns int    `json:"columns"`
}

type sharedColumn struct {
	Column       string            `json:"column"`
	Fields       map[string]string `json:"fields"`
	Types        map[string]string `json:"types"`
	TypeMismatch bool              `json:"type_mismatch"`
}

// sharedColumns intersects normalized field names across every asset and
// reports each asset's field name and type for the shared columns.
func sharedColumns(assets []catalogResult) []sharedColumn {
	if len(assets) == 0 {
		return []sharedColumn{}
	}
	type col struct{ field, typ string }
	perAsset := make([]map[string]col, len(assets))
	for i, a := range assets {
		m := map[string]col{}
		for j, f := range a.Resource.ColumnsFieldName {
			key := normalizeColumnKey(f)
			if _, ok := m[key]; ok {
				continue
			}
			typ := ""
			if j < len(a.Resource.ColumnsDatatype) {
				typ = a.Resource.ColumnsDatatype[j]
			}
			m[key] = col{field: f, typ: typ}
		}
		perAsset[i] = m
	}
	out := []sharedColumn{}
	for key := range perAsset[0] {
		shared := true
		for _, m := range perAsset[1:] {
			if _, ok := m[key]; !ok {
				shared = false
				break
			}
		}
		if !shared {
			continue
		}
		sc := sharedColumn{Column: key, Fields: map[string]string{}, Types: map[string]string{}}
		first := ""
		for i, m := range perAsset {
			id := assets[i].Resource.ID
			sc.Fields[id] = m[key].field
			sc.Types[id] = m[key].typ
			if i == 0 {
				first = strings.ToLower(m[key].typ)
			} else if strings.ToLower(m[key].typ) != first {
				sc.TypeMismatch = true
			}
		}
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TypeMismatch != out[j].TypeMismatch {
			return !out[i].TypeMismatch
		}
		return out[i].Column < out[j].Column
	})
	return out
}

func newNovelJoinableCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "joinable <id> <id> [id...]",
		Short: "Check whether two or more known datasets share column names, and flag shared columns whose types differ",
		Long: `Fetch the schemas of two or more catalog assets in one call and list the columns they all share.

Use this command to check whether specific known datasets share join keys. Do NOT use this command to discover datasets by column; use 'columns' instead.`,
		Example:     "  socrata-discovery-pp-cli joinable ijzp-q8t2 x2n5-8w5q --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "id=ijzp-q8t2;id=x2n5-8w5q"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := requireArgsOrHelp(cmd, flags, args, 1, "two or more 4x4 asset ids"); done {
				return err
			}
			ids, err := normalizeAssetIDs(args)
			if err != nil {
				return usageErr(err)
			}
			if len(ids) < 2 {
				return usageErr(fmt.Errorf("joinable needs at least two distinct 4x4 ids"))
			}
			if len(ids) > maxIDsPerLookup {
				return usageErr(fmt.Errorf("joinable accepts at most %d ids", maxIDsPerLookup))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "joinable")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			found, missing, err := fetchCatalogByIDs(ctx, c, ids)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(missing) > 0 {
				return notFoundErr(fmt.Errorf("not found in the catalog: %s", strings.Join(missing, ", ")))
			}
			assets := make([]joinAsset, 0, len(found))
			for _, r := range found {
				assets = append(assets, joinAsset{ID: r.Resource.ID, Name: r.Resource.Name, Domain: r.Metadata.Domain, Columns: len(r.Resource.ColumnsFieldName)})
			}
			shared := sharedColumns(found)
			mismatches := 0
			for _, s := range shared {
				if s.TypeMismatch {
					mismatches++
				}
			}
			if handled, err := emitRows(cmd, flags, shared); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"assets":          assets,
					"shared_count":    len(shared),
					"type_mismatches": mismatches,
					"shared":          shared,
				}, flags)
			}
			w := cmd.OutOrStdout()
			for _, a := range assets {
				fmt.Fprintf(w, "%s  %s (%s, %d columns)\n", terminalText(w, a.ID), terminalText(w, truncate(a.Name, 60)), terminalText(w, a.Domain), a.Columns)
			}
			fmt.Fprintf(w, "\n%d shared columns, %d with differing types\n\n", len(shared), mismatches)
			if len(shared) == 0 {
				return nil
			}
			tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "COLUMN\tTYPES\tMISMATCH")
			for _, s := range shared {
				var parts []string
				for _, id := range ids {
					parts = append(parts, id+"="+s.Types[id])
				}
				flag := ""
				if s.TypeMismatch {
					flag = "yes"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", terminalText(w, s.Column), terminalText(w, strings.Join(parts, " ")), flag)
			}
			return tw.Flush()
		},
	}
	return cmd
}
