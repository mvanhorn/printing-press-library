// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

type rowsView struct {
	Query         map[string]string `json:"query"`
	TotalMatches  int               `json:"total_matches"`
	Returned      int               `json:"returned"`
	PagesScanned  int               `json:"pages_scanned"`
	Items         []ObjectSummary   `json:"items"`
	FetchFailures []FetchFailure    `json:"fetch_failures,omitempty"`
	Note          string            `json:"note,omitempty"`
}

func newNovelCollectionRowsCmd(flags *rootFlags) *cobra.Command {
	var f searchFilters
	var limit, concurrency int
	var publicDomain bool
	cmd := &cobra.Command{
		Use:   "rows",
		Short: "Search the collection with any filter and get readable rows (object number, title, maker, date, image URL, rights)",
		Long: "Search the collection with any documented filter, follow pages until --limit, and resolve each Linked Data ID " +
			"into a flat row. Use this command to get readable rows for a filtered search across many objects. " +
			"Do NOT use this command for all works by one maker resolved from a maker PID; use 'maker works' instead.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli collection rows --creator Rembrandt --type painting --limit 5 --agent
  rijksmuseum-pp-cli collection rows --creator Vermeer --type painting --limit 5 --agent --select items.object_number,items.title,items.image_url`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--creator=Vermeer;--type=painting;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "collection rows")
			}
			if err := f.validate(); err != nil {
				return err
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be >= 1"))
			}
			if cliutil.IsDogfoodEnv() && limit > 5 {
				limit = 5
			}
			params := f.params()
			if publicDomain {
				if f.imageAvailable == "false" {
					return usageErr(fmt.Errorf("--public-domain needs images; it cannot be combined with --image-available false"))
				}
				params["imageAvailable"] = "true"
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			maxPages := (limit + searchPageSize - 1) / searchPageSize
			if publicDomain {
				maxPages++
			}
			fetch := limit
			if publicDomain {
				fetch = limit * 2
			}
			ids, total, pages, err := searchIDs(ctx, c, params, fetch, maxPages)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows, failures := hydrateObjects(ctx, c, ids, concurrency)
			if publicDomain {
				kept := make([]ObjectSummary, 0, len(rows))
				for _, r := range rows {
					if isPublicDomain(r.Rights) {
						kept = append(kept, r)
					}
				}
				rows = kept
			}
			if len(rows) > limit {
				rows = rows[:limit]
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d resolves failed; returning %d rows\n", len(failures), len(ids), len(rows))
			}
			view := rowsView{Query: params, TotalMatches: total, Returned: len(rows), PagesScanned: pages, Items: rows, FetchFailures: failures}
			if len(rows) == 0 {
				view.Note = "no matching objects; filters are keyword matches in Dutch or English"
				zeroHitHint(cmd, params)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No matching objects found.")
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, objectRowMap(r))
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "%d of %d matches\n", len(rows), total)
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&f.title, "title", "", "Title keywords, e.g. Nachtwacht (keyword match on actual titles)")
	cmd.Flags().StringVar(&f.creator, "creator", "", "Creator name, e.g. Rembrandt van Rijn")
	cmd.Flags().StringVar(&f.typ, "type", "", "Object type, e.g. painting or schilderij")
	cmd.Flags().StringVar(&f.material, "material", "", "Material, e.g. canvas")
	cmd.Flags().StringVar(&f.technique, "technique", "", "Technique, e.g. etching")
	cmd.Flags().StringVar(&f.creationDate, "creation-date", "", "Creation year or period with wildcards, e.g. 1642 or 16??")
	cmd.Flags().StringVar(&f.description, "description", "", "Keywords in the object's description")
	cmd.Flags().StringVar(&f.aboutActor, "about-actor", "", "Person or group the object depicts or is about")
	cmd.Flags().StringVar(&f.imageAvailable, "image-available", "", "Only objects with (true) or without (false) a digital image")
	cmd.Flags().StringVar(&f.memberOfSetID, "member-of-set-id", "", "Set ID the object belongs to, e.g. https://id.rijksmuseum.nl/260251")
	cmd.Flags().StringVar(&f.objectNumber, "object-number", "", "Object number, e.g. SK-C-5; supports wildcards like SK-C-5*")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum rows to return (each row costs one resolve call)")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel resolve calls")
	cmd.Flags().BoolVar(&publicDomain, "public-domain", false, "Keep only objects whose image is public domain")
	return cmd
}
