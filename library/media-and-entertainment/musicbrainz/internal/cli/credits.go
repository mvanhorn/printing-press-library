// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type creditsView struct {
	Entity  map[string]string `json:"entity"`
	Count   int               `json:"count"`
	Credits []relationRow     `json:"credits"`
}

// collectArtistRels flattens artist relationships on m (and, recursively, on
// any related work) into rows tagged with level and track.
func collectArtistRels(m mbObject, level, track string, seen map[string]bool, out *[]relationRow) {
	for _, rel := range objs(m, "relations") {
		target := str(rel, "target-type")
		switch target {
		case "artist":
			a := obj(rel, "artist")
			attrs := strs(rel, "attributes")
			row := relationRow{
				Level: level, Role: str(rel, "type"), Artist: str(a, "name"), ArtistID: str(a, "id"),
				Attributes: attrs, Track: track, TargetType: target, Begin: str(rel, "begin"), End: str(rel, "end"),
			}
			key := strings.Join([]string{row.Level, row.Role, row.ArtistID, row.Track, strings.Join(attrs, ",")}, "|")
			if seen[key] {
				continue
			}
			seen[key] = true
			*out = append(*out, row)
		case "work":
			if w := obj(rel, "work"); w != nil {
				collectArtistRels(w, "work", track, seen, out)
			}
		}
	}
}

func newNovelCreditsCmd(flags *rootFlags) *cobra.Command {
	var role string

	cmd := &cobra.Command{
		Use:   "credits [recording-or-release]",
		Short: "See who performed on, produced, engineered or wrote a recording or release.",
		Long: strings.Trim(`
Use this command for who performed on, produced, engineered or wrote a specific
recording or release. Do NOT use it for a band's lineup over time; use 'members'
instead.

Pass a recording MBID or a release MBID. Release-, recording- and work-level
artist relationships are merged into one role table (role, artist, attributes
such as the instrument played, and the track it applies to).`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli credits 9f9cf187-d6f9-437f-9d98-d59cdbd52757
  musicbrainz-pp-cli credits 52709206-8816-3c12-9ff6-f957f2f1eecf --role producer --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "mbid=9f9cf187-d6f9-437f-9d98-d59cdbd52757"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "credits")
			}
			if len(args) == 0 || !isMBID(args[0]) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a recording or release MBID is required"))
			}
			id := strings.ToLower(strings.TrimSpace(args[0]))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			rows := make([]relationRow, 0)
			seen := map[string]bool{}
			entity := map[string]string{"id": id}
			rec, err := mbGetObject(ctx, c, "/recording/"+id, map[string]string{"inc": "artist-rels+work-rels+artist-credits"})
			switch {
			case err == nil:
				entity["type"], entity["title"], entity["artist"] = "recording", str(rec, "title"), artistCreditString(rec)
				collectArtistRels(rec, "recording", str(rec, "title"), seen, &rows)
				// Every linked work is fetched (a medley can link many); requests
				// go through the client's shared 1 req/s pacing.
				fetchedWorks := map[string]bool{}
				for _, rel := range objs(rec, "relations") {
					workID := str(obj(rel, "work"), "id")
					if str(rel, "target-type") != "work" || workID == "" || fetchedWorks[workID] {
						continue
					}
					fetchedWorks[workID] = true
					w, werr := mbGetObject(ctx, c, "/work/"+workID, map[string]string{"inc": "artist-rels"})
					if werr != nil {
						return classifyAPIError(cmd.OutOrStdout(), werr, flags)
					}
					collectArtistRels(w, "work", str(rec, "title"), seen, &rows)
				}
			case isNotFound(err):
				rel, rerr := mbGetObject(ctx, c, "/release/"+id, map[string]string{"inc": "recordings+artist-credits+artist-rels+recording-level-rels+work-rels+work-level-rels"})
				if rerr != nil {
					if isNotFound(rerr) {
						return notFoundErr(fmt.Errorf("%s is not a recording or release MBID", id))
					}
					return classifyAPIError(cmd.OutOrStdout(), rerr, flags)
				}
				entity["type"], entity["title"], entity["artist"] = "release", str(rel, "title"), artistCreditString(rel)
				collectArtistRels(rel, "release", "", seen, &rows)
				for _, medium := range objs(rel, "media") {
					for _, t := range objs(medium, "tracks") {
						collectArtistRels(obj(t, "recording"), "recording", str(t, "title"), seen, &rows)
					}
				}
			default:
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if r := strings.ToLower(strings.TrimSpace(role)); r != "" {
				filtered := make([]relationRow, 0, len(rows))
				for _, row := range rows {
					if strings.Contains(strings.ToLower(row.Role), r) {
						filtered = append(filtered, row)
					}
				}
				rows = filtered
			}
			order := map[string]int{"release": 0, "recording": 1, "work": 2}
			sort.SliceStable(rows, func(i, j int) bool { return order[rows[i].Level] < order[rows[j].Level] })
			return emitRows(cmd, flags, creditsView{Entity: entity, Count: len(rows), Credits: rows}, rows)
		},
	}
	cmd.Flags().StringVar(&role, "role", "", "Only show credits whose role contains this text (e.g. producer, engineer, composer, instrument)")
	return cmd
}
