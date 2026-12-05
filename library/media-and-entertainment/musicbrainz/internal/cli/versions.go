// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/cliutil"

	"github.com/spf13/cobra"
)

type versionRow struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Artist           string   `json:"artist"`
	Length           string   `json:"length"`
	FirstReleaseDate string   `json:"first_release_date"`
	Disambiguation   string   `json:"disambiguation,omitempty"`
	Attributes       []string `json:"attributes"`
}

type versionsView struct {
	Input      string            `json:"input"`
	Work       map[string]string `json:"work"`
	Total      int               `json:"total_upstream"`
	Scanned    int               `json:"scanned"`
	Count      int               `json:"count"`
	Recordings []versionRow      `json:"recordings"`
}

func newNovelVersionsCmd(flags *rootFlags) *cobra.Command {
	var limit, maxPages int
	var coversOnly bool

	cmd := &cobra.Command{
		Use:   "versions [recording-work-or-song]",
		Short: "Find covers, live takes and other recordings of the same song.",
		Long: strings.Trim(`
Use this command to find covers and other recordings of the same song. Do NOT use
it for who wrote or performed one recording; use 'credits' instead.

Pass a recording MBID, a work MBID, or "Artist - Title". The song's work is
resolved first, then every recording linked to that work is listed with its
cover/live/instrumental attributes.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli versions 9f9cf187-d6f9-437f-9d98-d59cdbd52757
  musicbrainz-pp-cli versions "Radiohead - Creep" --covers --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "song=9f9cf187-d6f9-437f-9d98-d59cdbd52757;--limit=10"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "versions")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a recording MBID, work MBID, or \"Artist - Title\" is required"))
			}
			if limit < 1 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			input := strings.TrimSpace(args[0])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			workID, workTitle := "", ""
			findWork := func(recID string) error {
				rec, err := mbGetObject(ctx, c, "/recording/"+recID, map[string]string{"inc": "work-rels"})
				if err != nil {
					return err
				}
				for _, rel := range objs(rec, "relations") {
					if str(rel, "target-type") == "work" {
						w := obj(rel, "work")
						workID, workTitle = str(w, "id"), str(w, "title")
						return nil
					}
				}
				return notFoundErr(fmt.Errorf("recording %s is not linked to a work yet, so its other versions cannot be found", recID))
			}
			if isMBID(input) {
				err = findWork(strings.ToLower(input))
				if err != nil && isNotFound(err) {
					w, werr := mbGetObject(ctx, c, "/work/"+strings.ToLower(input), nil)
					if werr != nil {
						if isNotFound(werr) {
							return notFoundErr(fmt.Errorf("%s is not a recording or work MBID", input))
						}
						return classifyAPIError(cmd.OutOrStdout(), werr, flags)
					}
					workID, workTitle, err = str(w, "id"), str(w, "title"), nil
				}
			} else {
				artist, title, ok := splitArtistTitle(input)
				query := fmt.Sprintf(`recording:"%s"`, luceneEscape(input))
				if ok {
					query = fmt.Sprintf(`recording:"%s" AND artist:"%s"`, luceneEscape(title), luceneEscape(artist))
				}
				res, serr := mbGetObject(ctx, c, "/recording", map[string]string{"query": query, "limit": "1"})
				if serr != nil {
					return classifyAPIError(cmd.OutOrStdout(), serr, flags)
				}
				hits := objs(res, "recordings")
				if len(hits) == 0 {
					return notFoundErr(fmt.Errorf("no recording matches %q", input))
				}
				err = findWork(str(hits[0], "id"))
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// Without --covers one page of --limit rows is enough. With --covers the
			// filter is applied client-side, so page through (100 per call, up to
			// --max-pages) until --limit covers are found or the work is exhausted.
			pageSize, pages := limit, 1
			if coversOnly {
				pageSize, pages = 100, maxPages
				if pages < 1 {
					pages = 1
				}
				if cliutil.IsDogfoodEnv() {
					pages = 1
				}
			}
			total, scanned := 0, 0
			rows := make([]versionRow, 0)
			for page := 0; page < pages && len(rows) < limit; page++ {
				res, err := mbGetObject(ctx, c, "/recording", map[string]string{
					"work": workID, "inc": "artist-credits+work-rels", "limit": strconv.Itoa(pageSize), "offset": strconv.Itoa(scanned),
				})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if n, ok := num(res, "recording-count"); ok {
					total = int(n)
				}
				batch := objs(res, "recordings")
				scanned += len(batch)
				for _, r := range batch {
					attrs := []string{}
					for _, rel := range objs(r, "relations") {
						if str(obj(rel, "work"), "id") == workID {
							attrs = strs(rel, "attributes")
							break
						}
					}
					if coversOnly && !containsFold(attrs, "cover") {
						continue
					}
					length, _ := num(r, "length")
					rows = append(rows, versionRow{
						ID: str(r, "id"), Title: str(r, "title"), Artist: artistCreditString(r), Length: formatLength(length),
						FirstReleaseDate: str(r, "first-release-date"), Disambiguation: str(r, "disambiguation"), Attributes: attrs,
					})
				}
				if len(batch) == 0 || scanned >= total {
					break
				}
			}
			// Oldest first; recordings with no release date go last.
			sort.SliceStable(rows, func(i, j int) bool {
				a, b := rows[i].FirstReleaseDate, rows[j].FirstReleaseDate
				if (a == "") != (b == "") {
					return b == ""
				}
				return a < b
			})
			if len(rows) > limit {
				rows = rows[:limit]
			}
			if coversOnly && scanned < total && len(rows) < limit {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: scanned %d of %d recordings of this work; raise --max-pages to look further\n", scanned, total)
			}
			view := versionsView{Input: input, Work: map[string]string{"id": workID, "title": workTitle}, Total: total, Scanned: scanned, Count: len(rows), Recordings: rows}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum recordings to return (1-100); without --covers this is one API call")
	cmd.Flags().IntVar(&maxPages, "max-pages", 3, "With --covers, maximum 100-recording pages to scan for covers")
	cmd.Flags().BoolVar(&coversOnly, "covers", false, "Only show recordings flagged as covers")
	return cmd
}

func containsFold(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(s, want) {
			return true
		}
	}
	return false
}
