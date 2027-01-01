// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/cliutil"

	"github.com/spf13/cobra"
)

// coverArtBaseURL is the Cover Art Archive API root. Overridable in tests.
var coverArtBaseURL = "https://coverartarchive.org"

// coverArtLimiter paces Cover Art Archive requests politely (it is a separate
// host from the MusicBrainz web service and is not covered by its limiter).
var coverArtLimiter = cliutil.NewAdaptiveLimiter(1.0)

type coverImage struct {
	ID         string            `json:"id"`
	Front      bool              `json:"front"`
	Back       bool              `json:"back"`
	Types      []string          `json:"types"`
	Image      string            `json:"image"`
	Thumbnails map[string]string `json:"thumbnails"`
	Comment    string            `json:"comment,omitempty"`
}

type coverView struct {
	Entity string       `json:"entity"`
	ID     string       `json:"id"`
	Source string       `json:"source"`
	Count  int          `json:"count"`
	Images []coverImage `json:"images"`
}

// fetchCoverArt GETs the Cover Art Archive JSON listing. A 404 returns
// (nil, nil) so callers can fall back to the release group.
func fetchCoverArt(ctx context.Context, entity, id string) ([]coverImage, error) {
	if err := coverArtLimiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coverArtBaseURL+"/"+entity+"/"+id, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "musicbrainz-pp-cli/0.1.0 ( https://github.com/mvanhorn/printing-press-library )")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("cover art archive: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable:
		coverArtLimiter.OnRateLimit()
		return nil, &cliutil.RateLimitError{URL: req.URL.String(), Body: string(body)}
	case resp.StatusCode >= 400:
		return nil, fmt.Errorf("cover art archive returned HTTP %d for %s %s", resp.StatusCode, entity, id)
	}
	var payload struct {
		Images []struct {
			ID         json.Number       `json:"id"`
			Front      bool              `json:"front"`
			Back       bool              `json:"back"`
			Types      []string          `json:"types"`
			Image      string            `json:"image"`
			Thumbnails map[string]string `json:"thumbnails"`
			Comment    string            `json:"comment"`
		} `json:"images"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decoding cover art response: %w", err)
	}
	out := make([]coverImage, 0, len(payload.Images))
	for _, im := range payload.Images {
		types := im.Types
		if types == nil {
			types = []string{}
		}
		out = append(out, coverImage{
			ID: im.ID.String(), Front: im.Front, Back: im.Back, Types: types,
			Image: im.Image, Thumbnails: im.Thumbnails, Comment: im.Comment,
		})
	}
	return out, nil
}

func newCoverCmd(flags *rootFlags) *cobra.Command {
	var group, frontOnly bool

	cmd := &cobra.Command{
		Use:   "cover [release-or-group-mbid]",
		Short: "List Cover Art Archive images (front, back, booklet) for a release or release group.",
		Long: strings.Trim(`
Look up cover art from the Cover Art Archive for a release MBID. When the release
has no art, the release group's chosen front cover is tried automatically; pass
--group when the MBID is a release group.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli cover 52709206-8816-3c12-9ff6-f957f2f1eecf
  musicbrainz-pp-cli cover b1392450-e666-3926-a536-22c65f834433 --group --front --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "mbid=b1392450-e666-3926-a536-22c65f834433;--group"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cover")
			}
			if len(args) == 0 || !isMBID(args[0]) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a release or release-group MBID is required"))
			}
			id := strings.ToLower(strings.TrimSpace(args[0]))
			entity := "release"
			if group {
				entity = "release-group"
			}
			view := coverView{Entity: entity, ID: id, Source: "coverartarchive.org", Images: []coverImage{}}
			if cliutil.IsVerifyEnv() {
				// Verify's mock probe must not reach the real Cover Art Archive.
				return emitRows(cmd, flags, view, view.Images)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			images, err := fetchCoverArt(ctx, entity, id)
			if err == nil && images == nil && entity == "release" {
				// No release-level art: fall back to the release group that
				// contains this release via its MusicBrainz lookup.
				c, cerr := flags.newClient()
				if cerr != nil {
					return cerr
				}
				rel, lerr := mbGetObject(ctx, c, "/release/"+id, map[string]string{"inc": "release-groups"})
				if lerr == nil {
					if gid := str(obj(rel, "release-group"), "id"); gid != "" {
						view.Entity, view.ID = "release-group", gid
						images, err = fetchCoverArt(ctx, "release-group", gid)
					}
				} else if !isNotFound(lerr) {
					return classifyAPIError(cmd.OutOrStdout(), lerr, flags)
				}
			}
			if err != nil {
				var rl *cliutil.RateLimitError
				if errors.As(err, &rl) {
					return rateLimitErr(err)
				}
				return apiErr(err)
			}
			if images == nil {
				return notFoundErr(fmt.Errorf("no cover art in the Cover Art Archive for %s %s", entity, id))
			}
			for _, im := range images {
				if frontOnly && !im.Front {
					continue
				}
				view.Images = append(view.Images, im)
			}
			view.Count = len(view.Images)
			rows := make([]map[string]any, 0, len(view.Images))
			for _, im := range view.Images {
				rows = append(rows, map[string]any{"types": strings.Join(im.Types, ","), "front": im.Front, "image": im.Image, "thumb_500": im.Thumbnails["500"]})
			}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().BoolVar(&group, "group", false, "Treat the MBID as a release group instead of a release")
	cmd.Flags().BoolVar(&frontOnly, "front", false, "Only return the front cover")
	return cmd
}
