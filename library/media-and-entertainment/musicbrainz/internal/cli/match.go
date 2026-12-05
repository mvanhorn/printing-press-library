// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type matchRow struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	Artist          string            `json:"artist"`
	Length          string            `json:"length"`
	LengthDeltaS    *float64          `json:"length_delta_s,omitempty"`
	ISRCs           []string          `json:"isrcs"`
	BestRelease     map[string]string `json:"best_release,omitempty"`
	ReleaseCount    int               `json:"release_count"`
	APIScore        int               `json:"api_score"`
	RankScore       float64           `json:"rank_score"`
	WithinTolerance bool              `json:"within_tolerance"`
}

// rankRecording scores a recording search hit: the API relevance score, minus
// one point per second of duration mismatch (capped at 60), plus a bonus when
// the recording appears on an official release and a bonus (capped at 15) that
// grows with the number of releases carrying it, so the canonical studio take
// outranks one-off live or bootleg versions.
func rankRecording(apiScore float64, lengthMS float64, targetS float64, official bool, releaseCount int) (rank float64, delta *float64) {
	rank = apiScore
	if targetS > 0 && lengthMS > 0 {
		d := math.Abs(lengthMS/1000 - targetS)
		d = math.Round(d*10) / 10
		delta = &d
		rank -= math.Min(d, 60)
	} else if targetS > 0 {
		rank -= 30
	}
	if official {
		rank += 5
	}
	if releaseCount > 0 {
		rank += math.Min(15, 3*math.Log2(float64(1+releaseCount)))
	}
	return rank, delta
}

func newNovelMatchCmd(flags *rootFlags) *cobra.Command {
	var duration, album, tolerance string
	var limit int

	cmd := &cobra.Command{
		Use:   "match [artist] [title]",
		Short: "Find the right recording MBID from just an artist and title, optionally a duration.",
		Long: strings.Trim(`
Use this command when you only have free-text artist and title (plus optional
duration or album). Do NOT use it when you hold an ISRC, ISWC, disc ID, MBID or
URL; use 'resolve' instead.

Runs one fielded search and re-ranks the hits by API score, duration difference
(--duration) and whether the recording appears on an official release.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli match "Radiohead" "Paranoid Android" --duration 6:23
  musicbrainz-pp-cli match "Radiohead" "Creep" --album "Pablo Honey" --limit 3 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "artist=Radiohead;title=Paranoid Android;--duration=6:23"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "match")
			}
			if len(args) < 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("both artist and title are required: match \"<artist>\" \"<title>\""))
			}
			targetS, err := parseDuration(duration)
			if err != nil {
				return usageErr(err)
			}
			tolS, err := parseDuration(tolerance)
			if err != nil {
				return usageErr(fmt.Errorf("--tolerance: %w", err))
			}
			if limit < 1 || limit > 25 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 25"))
			}
			query := fmt.Sprintf(`artist:"%s" AND recording:"%s"`, luceneEscape(args[0]), luceneEscape(args[1]))
			if strings.TrimSpace(album) != "" {
				query += fmt.Sprintf(` AND release:"%s"`, luceneEscape(album))
			}
			if targetS > 0 {
				// Server-side duration window (milliseconds) so the canonical take
				// is not crowded out of the result page by mismatched versions.
				window := math.Max(tolS, 5)
				query += fmt.Sprintf(" AND dur:[%d TO %d]", int((targetS-window)*1000), int((targetS+window)*1000))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := mbGetObject(ctx, c, "/recording", map[string]string{"query": query, "limit": "100"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := make([]matchRow, 0)
			for _, r := range objs(res, "recordings") {
				score, _ := num(r, "score")
				length, _ := num(r, "length")
				var best mbObject
				official := false
				releases := objs(r, "releases")
				for _, rel := range releases {
					if strings.EqualFold(str(rel, "status"), "official") {
						official = true
					}
					if best == nil || betterRelease(rel, best) {
						best = rel
					}
				}
				rank, delta := rankRecording(score, length, targetS, official, len(releases))
				row := matchRow{
					ID: str(r, "id"), Title: str(r, "title"), Artist: artistCreditString(r), Length: formatLength(length),
					LengthDeltaS: delta, ISRCs: strs(r, "isrcs"), APIScore: int(score), RankScore: math.Round(rank*10) / 10,
					WithinTolerance: targetS == 0 || (delta != nil && *delta <= tolS), ReleaseCount: len(releases),
				}
				if best != nil {
					row.BestRelease = map[string]string{"id": str(best, "id"), "title": str(best, "title"), "date": str(best, "date"), "country": str(best, "country"), "status": str(best, "status")}
				}
				rows = append(rows, row)
			}
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].RankScore > rows[j].RankScore })
			if len(rows) > limit {
				rows = rows[:limit]
			}
			view := map[string]any{"query": query, "count": len(rows), "matches": rows}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().StringVar(&duration, "duration", "", "Expected track length (m:ss or seconds) used to re-rank candidates")
	cmd.Flags().StringVar(&album, "album", "", "Album title to narrow the search")
	cmd.Flags().StringVar(&tolerance, "tolerance", "3", "Seconds of length difference still flagged as within_tolerance")
	cmd.Flags().IntVar(&limit, "limit", 5, "Maximum ranked candidates to return (1-25)")
	return cmd
}

// betterRelease reports whether release a is a better "best_release" pick than
// b: official beats unofficial, a plain studio album beats compilations and
// singles, then the earlier year wins, then a full date beats a year-only one
// (a bare "1997" must not outrank the real album's "1997-05-21").
func betterRelease(a, b mbObject) bool {
	off := func(m mbObject) bool { return strings.EqualFold(str(m, "status"), "official") }
	studio := func(m mbObject) bool {
		rg := obj(m, "release-group")
		return strings.EqualFold(str(rg, "primary-type"), "album") && len(strs(rg, "secondary-types")) == 0
	}
	year := func(m mbObject) string {
		d := str(m, "date")
		if len(d) < 4 {
			return "9999"
		}
		return d[:4]
	}
	if off(a) != off(b) {
		return off(a)
	}
	if studio(a) != studio(b) {
		return studio(a)
	}
	if ya, yb := year(a), year(b); ya != yb {
		return ya < yb
	}
	if la, lb := len(str(a, "date")), len(str(b, "date")); la != lb {
		return la > lb
	}
	return str(a, "date") < str(b, "date")
}
