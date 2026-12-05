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

type discographyRow struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	PrimaryType      string   `json:"primary_type"`
	SecondaryTypes   []string `json:"secondary_types"`
	FirstReleaseDate string   `json:"first_release_date"`
}

type discographyView struct {
	Artist        map[string]string `json:"artist"`
	Count         int               `json:"count"`
	TotalUpstream int               `json:"total_upstream"`
	ScannedPages  int               `json:"scanned_pages"`
	ReleaseGroups []discographyRow  `json:"release_groups"`
	Note          string            `json:"note,omitempty"`
}

func newNovelDiscographyCmd(flags *rootFlags) *cobra.Command {
	var flagType, flagSecondary, flagSince string
	var allStatuses bool
	var maxPages int

	cmd := &cobra.Command{
		Use:   "discography [artist]",
		Short: "Get an artist's albums, EPs and singles the way the website shows them, sorted by first release date.",
		Long: strings.Trim(`
Use this command to list an artist's albums, EPs and singles. Do NOT use it for
the tracks or editions of one album; use 'tracklist' instead.

Pass an artist name or MBID. Release groups are paged 100 at a time, filtered by
primary type (--type) and secondary types (--secondary), and sorted by first
release date. By default only release groups the musicbrainz.org overview shows
are included (bootleg/promo-only groups are hidden); pass --all-statuses to
include everything.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli discography radiohead --type album --secondary none
  musicbrainz-pp-cli discography a74b1b7f-71a5-4011-9441-d0b5e4122711 --type album,ep --since 2000 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "artist=radiohead;--type=album"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "discography")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("artist name or MBID is required"))
			}
			sinceYear := 0
			if flagSince != "" {
				y, err := strconv.Atoi(strings.TrimSpace(flagSince))
				if err != nil || y < 1000 || y > 9999 {
					return usageErr(fmt.Errorf("--since must be a four-digit year, got %q", flagSince))
				}
				sinceYear = y
			}
			if maxPages < 1 {
				maxPages = 1
			}
			if cliutil.IsDogfoodEnv() && maxPages > 1 {
				maxPages = 1
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			artistID, artistName, err := resolveEntityID(ctx, c, "artist", args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			params := map[string]string{"artist": artistID, "limit": "100"}
			if t := strings.TrimSpace(flagType); t != "" {
				parts := []string{}
				for _, p := range strings.Split(strings.ToLower(t), ",") {
					if p = strings.TrimSpace(p); p != "" {
						parts = append(parts, p)
					}
				}
				params["type"] = strings.Join(parts, "|")
			}
			if !allStatuses {
				params["release-group-status"] = "website-default"
			}
			wantSecondary := map[string]bool{}
			secondaryNone := false
			for _, s := range strings.Split(strings.ToLower(flagSecondary), ",") {
				s = strings.TrimSpace(s)
				switch s {
				case "":
				case "none":
					secondaryNone = true
				default:
					wantSecondary[s] = true
				}
			}
			rows := make([]discographyRow, 0)
			total, scanned := 0, 0
			for page := 0; page < maxPages; page++ {
				params["offset"] = strconv.Itoa(page * 100)
				res, err := mbGetObject(ctx, c, "/release-group", params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				scanned++
				if n, ok := num(res, "release-group-count"); ok {
					total = int(n)
				}
				groups := objs(res, "release-groups")
				for _, g := range groups {
					sec := strs(g, "secondary-types")
					if secondaryNone && len(sec) > 0 {
						continue
					}
					if len(wantSecondary) > 0 {
						match := false
						for _, s := range sec {
							if wantSecondary[strings.ToLower(s)] {
								match = true
							}
						}
						if !match {
							continue
						}
					}
					date := str(g, "first-release-date")
					if sinceYear > 0 {
						y, _ := strconv.Atoi(firstN(date, 4))
						if y < sinceYear {
							continue
						}
					}
					rows = append(rows, discographyRow{
						ID: str(g, "id"), Title: str(g, "title"), PrimaryType: str(g, "primary-type"),
						SecondaryTypes: sec, FirstReleaseDate: date,
					})
				}
				if len(groups) < 100 || (page+1)*100 >= total {
					break
				}
			}
			sort.SliceStable(rows, func(i, j int) bool {
				di, dj := rows[i].FirstReleaseDate, rows[j].FirstReleaseDate
				if di == "" {
					return false
				}
				if dj == "" {
					return true
				}
				return di < dj
			})
			view := discographyView{
				Artist: map[string]string{"id": artistID, "name": artistName},
				Count:  len(rows), TotalUpstream: total, ScannedPages: scanned, ReleaseGroups: rows,
			}
			if scanned*100 < total {
				view.Note = fmt.Sprintf("scanned %d of %d release groups; raise --max-pages to include the rest", scanned*100, total)
			}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().StringVar(&flagType, "type", "", "Primary types to include, comma-separated: album, single, ep, broadcast, other")
	cmd.Flags().StringVar(&flagSecondary, "secondary", "", "Secondary-type filter: 'none' for studio releases only, or comma-separated types such as live,compilation,remix")
	cmd.Flags().StringVar(&flagSince, "since", "", "Only include release groups first released in or after this year (e.g. 2000)")
	cmd.Flags().BoolVar(&allStatuses, "all-statuses", false, "Include bootleg, promotional and pseudo-release-only groups the website overview hides")
	cmd.Flags().IntVar(&maxPages, "max-pages", 5, "Maximum 100-item pages to fetch (each page is one API call at 1 req/s)")
	return cmd
}

func firstN(s string, n int) string {
	if len(s) < n {
		return s
	}
	return s[:n]
}
