// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/client"

	"github.com/spf13/cobra"
)

type trackRow struct {
	Disc        int      `json:"disc"`
	Position    int      `json:"position"`
	Number      string   `json:"number"`
	Title       string   `json:"title"`
	Length      string   `json:"length"`
	LengthMS    int      `json:"length_ms"`
	Artist      string   `json:"artist"`
	RecordingID string   `json:"recording_id"`
	ISRCs       []string `json:"isrcs"`
}

type tracklistView struct {
	Release        map[string]any `json:"release"`
	ReleaseGroupID string         `json:"release_group_id,omitempty"`
	Resolved       string         `json:"resolved_from"`
	TrackCount     int            `json:"track_count"`
	Tracks         []trackRow     `json:"tracks"`
}

const tracklistInc = "recordings+media+artist-credits+labels+isrcs+release-groups"

// pickEditionForGroup returns the earliest official release in a release group.
// maxEditionPages bounds the release-group browse (100 releases per page); no
// MusicBrainz release group comes close to 2,000 editions.
const maxEditionPages = 20

// browseGroupReleases pages through every release in a release group
// (optionally filtered by status) so the earliest edition is chosen from the
// whole set, not just the first page.
func browseGroupReleases(ctx context.Context, c *client.Client, groupID, status string) ([]mbObject, error) {
	var all []mbObject
	for page := 0; page < maxEditionPages; page++ {
		params := map[string]string{"release-group": groupID, "limit": "100", "offset": strconv.Itoa(len(all))}
		if status != "" {
			params["status"] = status
		}
		res, err := mbGetObject(ctx, c, "/release", params)
		if err != nil {
			return nil, err
		}
		batch := objs(res, "releases")
		all = append(all, batch...)
		total, _ := num(res, "release-count")
		if len(batch) == 0 || float64(len(all)) >= total {
			break
		}
	}
	return all, nil
}

// earlierDate reports whether MusicBrainz date a (YYYY, YYYY-MM or
// YYYY-MM-DD) is earlier than b. It compares year, then month, then day; at
// the first level where one date is missing a part, that part counts as
// unknown and sorts later, so "1997-01" beats "1997-12-01" and "1997-05-21"
// beats a bare "1997". Empty dates sort last.
func earlierDate(a, b string) bool {
	pa, pb := strings.Split(a, "-"), strings.Split(b, "-")
	if a == "" {
		pa = nil
	}
	if b == "" {
		pb = nil
	}
	for i := 0; i < 3; i++ {
		ha, hb := i < len(pa), i < len(pb)
		switch {
		case !ha && !hb:
			return false
		case !ha:
			return false
		case !hb:
			return true
		case pa[i] != pb[i]:
			return pa[i] < pb[i]
		}
	}
	return false
}

func pickEditionForGroup(ctx context.Context, c *client.Client, groupID string) (string, error) {
	releases, err := browseGroupReleases(ctx, c, groupID, "official")
	if err != nil {
		return "", err
	}
	if len(releases) == 0 {
		if releases, err = browseGroupReleases(ctx, c, groupID, ""); err != nil {
			return "", err
		}
	}
	if len(releases) == 0 {
		return "", notFoundErr(fmt.Errorf("release group %s has no releases", groupID))
	}
	sort.SliceStable(releases, func(i, j int) bool {
		return earlierDate(str(releases[i], "date"), str(releases[j], "date"))
	})
	return str(releases[0], "id"), nil
}

func newNovelTracklistCmd(flags *rootFlags) *cobra.Command {
	var releaseOverride string

	cmd := &cobra.Command{
		Use:   "tracklist [release-or-group]",
		Short: "Get the full disc/track listing of an album edition with lengths and ISRCs.",
		Long: strings.Trim(`
Use this command for the track listing of one album edition. Do NOT use it for an
artist's catalog; use 'discography' instead. Do NOT use it for per-track
personnel; use 'credits' instead.

Accepts a release MBID, a release-group MBID (the earliest official edition is
picked), or "Artist - Album" text. Pass --release to pin a specific edition.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli tracklist 52709206-8816-3c12-9ff6-f957f2f1eecf
  musicbrainz-pp-cli tracklist "Radiohead - OK Computer" --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "release=52709206-8816-3c12-9ff6-f957f2f1eecf"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tracklist")
			}
			input := ""
			if len(args) > 0 {
				input = strings.TrimSpace(args[0])
			}
			if input == "" && releaseOverride == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a release MBID, release-group MBID, or \"Artist - Album\" is required"))
			}
			if releaseOverride != "" && !isMBID(releaseOverride) {
				return usageErr(fmt.Errorf("--release must be a release MBID, got %q", releaseOverride))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var release mbObject
			resolved := "release"
			groupID := ""
			switch {
			case releaseOverride != "":
				release, err = mbGetObject(ctx, c, "/release/"+releaseOverride, map[string]string{"inc": tracklistInc})
			case isMBID(input):
				release, err = mbGetObject(ctx, c, "/release/"+input, map[string]string{"inc": tracklistInc})
				if err != nil && isNotFound(err) {
					resolved = "release-group"
					groupID = strings.ToLower(input)
					var rid string
					if rid, err = pickEditionForGroup(ctx, c, groupID); err == nil {
						release, err = mbGetObject(ctx, c, "/release/"+rid, map[string]string{"inc": tracklistInc})
					}
				}
			default:
				artist, album, ok := splitArtistTitle(input)
				query := fmt.Sprintf(`releasegroup:"%s"`, luceneEscape(input))
				if ok {
					query = fmt.Sprintf(`releasegroup:"%s" AND artist:"%s"`, luceneEscape(album), luceneEscape(artist))
				}
				resolved = "search"
				var res mbObject
				res, err = mbGetObject(ctx, c, "/release-group", map[string]string{"query": query, "limit": "1"})
				if err == nil {
					hits := objs(res, "release-groups")
					if len(hits) == 0 {
						return notFoundErr(fmt.Errorf("no release group matches %q", input))
					}
					groupID = str(hits[0], "id")
					var rid string
					if rid, err = pickEditionForGroup(ctx, c, groupID); err == nil {
						release, err = mbGetObject(ctx, c, "/release/"+rid, map[string]string{"inc": tracklistInc})
					}
				}
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if groupID == "" {
				groupID = str(obj(release, "release-group"), "id")
			}
			rows := make([]trackRow, 0)
			for _, medium := range objs(release, "media") {
				disc := 0
				if p, ok := num(medium, "position"); ok {
					disc = int(p)
				}
				for _, t := range objs(medium, "tracks") {
					rec := obj(t, "recording")
					length, _ := num(t, "length")
					if length == 0 {
						length, _ = num(rec, "length")
					}
					pos, _ := num(t, "position")
					artist := artistCreditString(t)
					if artist == "" {
						artist = artistCreditString(rec)
					}
					rows = append(rows, trackRow{
						Disc: disc, Position: int(pos), Number: str(t, "number"), Title: str(t, "title"),
						Length: formatLength(length), LengthMS: int(length), Artist: artist,
						RecordingID: str(rec, "id"), ISRCs: strs(rec, "isrcs"),
					})
				}
			}
			labels := []string{}
			for _, li := range objs(release, "label-info") {
				name := str(obj(li, "label"), "name")
				if cat := str(li, "catalog-number"); cat != "" {
					name = strings.TrimSpace(name + " " + cat)
				}
				if name != "" {
					labels = append(labels, name)
				}
			}
			view := tracklistView{
				Release: map[string]any{
					"id": str(release, "id"), "title": str(release, "title"), "artist": artistCreditString(release),
					"date": str(release, "date"), "country": str(release, "country"), "status": str(release, "status"),
					"barcode": str(release, "barcode"), "labels": labels,
				},
				ReleaseGroupID: groupID, Resolved: resolved, TrackCount: len(rows), Tracks: rows,
			}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().StringVar(&releaseOverride, "release", "", "Pin a specific release (edition) MBID instead of auto-picking the earliest official one")
	return cmd
}
