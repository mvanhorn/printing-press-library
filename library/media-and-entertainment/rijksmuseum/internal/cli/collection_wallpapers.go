// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

// iiifLimiter paces calls to the IIIF image host (iiif.micr.io), which is
// separate from the data.rijksmuseum.nl client.
var iiifLimiter = cliutil.NewAdaptiveLimiter(5)

var iiifHTTP = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		return checkImageURL(req.URL.String())
	},
}

type iiifInfo struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

func fetchIIIFInfo(ctx context.Context, imageURL string) (iiifInfo, error) {
	base := iiifBase(imageURL)
	if base == "" {
		return iiifInfo{}, fmt.Errorf("not a IIIF image URL: %s", imageURL)
	}
	if err := checkImageURL(base + "/info.json"); err != nil {
		return iiifInfo{}, err
	}
	if err := iiifLimiter.Wait(ctx); err != nil {
		return iiifInfo{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/info.json", nil)
	if err != nil {
		return iiifInfo{}, err
	}
	resp, err := iiifHTTP.Do(req)
	if err != nil {
		return iiifInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		iiifLimiter.OnRateLimit()
		return iiifInfo{}, &cliutil.RateLimitError{URL: base + "/info.json"}
	}
	if resp.StatusCode != http.StatusOK {
		return iiifInfo{}, fmt.Errorf("IIIF info HTTP %d", resp.StatusCode)
	}
	iiifLimiter.OnSuccess()
	var info iiifInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return iiifInfo{}, fmt.Errorf("parsing IIIF info.json: %w", err)
	}
	return info, nil
}

type wallpaper struct {
	ObjectNumber string `json:"object_number"`
	Title        string `json:"title"`
	Maker        string `json:"maker"`
	Date         string `json:"date"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Orientation  string `json:"orientation"`
	ImageURL     string `json:"image_url"`
	DownloadURL  string `json:"download_url"`
	Rights       string `json:"rights"`
	SavedTo      string `json:"saved_to,omitempty"`
}

type wallpapersView struct {
	Items          []wallpaper    `json:"items"`
	ScannedObjects int            `json:"scanned_objects"`
	MaxScan        int            `json:"max_scan"`
	TotalMatches   int            `json:"total_search_matches"`
	FetchFailures  []FetchFailure `json:"fetch_failures,omitempty"`
	Note           string         `json:"note,omitempty"`
}

func orientationOf(w, h int) string {
	switch {
	case w > h:
		return "landscape"
	case h > w:
		return "portrait"
	}
	return "square"
}

func newNovelCollectionWallpapersCmd(flags *rootFlags) *cobra.Command {
	var f searchFilters
	var minWidth, minHeight, limit, maxScan, downloadWidth, concurrency int
	var orientation, out string
	var publicDomain bool
	cmd := &cobra.Command{
		Use:   "wallpapers",
		Short: "Find public-domain images that meet a minimum pixel size and orientation, and optionally download them.",
		Long: "Search objects with images, resolve them, read real pixel sizes from IIIF info.json, and keep those that meet " +
			"--min-width/--min-height/--orientation and rights. Use this command to find and download many images filtered by " +
			"real pixel size, orientation, or rights. Do NOT use this command for the image of one known object; use 'object image' instead.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli collection wallpapers --creator Ruisdael --type painting --min-width 3000 --orientation landscape --limit 5 --agent
  rijksmuseum-pp-cli collection wallpapers --creator Ruisdael --type painting --min-width 3840 --orientation landscape --limit 5 --out ./frame`, "\n"),
		// --out writes image files; mcp:write-flags drops it from the MCP schema so
		// the MCP tool stays a pure read.
		Annotations: map[string]string{"mcp:read-only": "true", "mcp:write-flags": "out", "pp:data-source": "live", "pp:happy-args": "--creator=Ruisdael;--type=painting;--min-width=2000;--limit=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := f.validate(); err != nil {
				return err
			}
			switch orientation {
			case "", "any", "landscape", "portrait", "square":
			default:
				return usageErr(fmt.Errorf("--orientation must be landscape, portrait, square, or any"))
			}
			if limit < 1 || maxScan < 1 {
				return usageErr(fmt.Errorf("--limit and --max-scan must be >= 1"))
			}
			if cliutil.IsDogfoodEnv() && maxScan > 10 {
				maxScan = 10
			}
			params := f.params()
			params["imageAvailable"] = "true"
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "collection wallpapers")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if out != "" {
				if err := os.MkdirAll(out, 0o750); err != nil {
					return err
				}
			}
			view := wallpapersView{Items: make([]wallpaper, 0), MaxScan: maxScan}
			// Pixel size and rights are only known after resolving each record,
			// so resolve candidates in small batches and stop as soon as --limit
			// images qualify, the search ends, or --max-scan is reached.
			keep := func(r ObjectSummary) bool {
				if r.ImageURL == "" || (publicDomain && !isPublicDomain(r.Rights)) {
					return false
				}
				if cliutil.IsVerifyEnv() {
					return false // never dial the real IIIF host from the mock verifier
				}
				wp, ok, fail := qualifyWallpaper(ctx, r, minWidth, minHeight, orientation, downloadWidth)
				if fail != nil {
					view.FetchFailures = append(view.FetchFailures, *fail)
				}
				if !ok {
					return false
				}
				if out != "" {
					dest, err := downloadImage(cmd, flags, wp.DownloadURL, out, firstNonEmpty(r.ObjectNumber, r.ID))
					if err != nil {
						view.FetchFailures = append(view.FetchFailures, FetchFailure{ID: r.ObjectNumber, Error: err.Error()})
						return false
					}
					wp.SavedTo = dest
				}
				view.Items = append(view.Items, wp)
				return true
			}
			cur := newSearchCursor(c, params)
			scan, err := scanCandidates(ctx, cur.next, func(ids []string) ([]ObjectSummary, []FetchFailure) {
				return hydrateObjects(ctx, c, ids, concurrency)
			}, keep, limit, maxScan, wallpaperBatch(limit, concurrency))
			searchErr := ""
			if err != nil {
				if len(view.Items) == 0 {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				// Keep images already found (and downloaded) but say the scan
				// was cut short.
				searchErr = err.Error()
			}
			view.ScannedObjects, view.TotalMatches = scan.Scanned, cur.total
			view.FetchFailures = append(scan.Failures, view.FetchFailures...)
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed out of %d scanned objects\n", len(view.FetchFailures), scan.Scanned)
			}
			switch {
			case searchErr != "":
				view.Note = fmt.Sprintf("search stopped early after %d objects (%s); results are partial", scan.Scanned, searchErr)
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+view.Note)
			case scan.Capped:
				view.Note = fmt.Sprintf("stopped after resolving %d of %d matches because of --max-scan %d; found %d of %d requested images; raise --max-scan to look further", scan.Scanned, cur.total, maxScan, len(view.Items), limit)
				// stderr in every output mode, so human tables show the cap too
				// and JSON stdout stays clean.
				fmt.Fprintln(cmd.ErrOrStderr(), "note: "+view.Note)
			case len(view.Items) == 0:
				view.Note = fmt.Sprintf("scanned %d objects without a match; relax --min-width/--orientation or the search filters", scan.Scanned)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			table := make([]map[string]any, 0, len(view.Items))
			for _, w := range view.Items {
				table = append(table, map[string]any{"object_number": w.ObjectNumber, "title": truncateText(w.Title, 50), "size": fmt.Sprintf("%dx%d", w.Width, w.Height), "saved": w.SavedTo})
			}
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
	cmd.Flags().IntVar(&minWidth, "min-width", 0, "Minimum full-resolution width in pixels, e.g. 3840 for a 4K frame")
	cmd.Flags().IntVar(&minHeight, "min-height", 0, "Minimum full-resolution height in pixels")
	cmd.Flags().StringVar(&orientation, "orientation", "any", "landscape, portrait, square, or any")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum matching images to return")
	cmd.Flags().IntVar(&maxScan, "max-scan", 60, "Maximum search results to inspect before giving up")
	cmd.Flags().IntVar(&downloadWidth, "download-width", 0, "Width of the download/size URL in pixels (0 = full size)")
	cmd.Flags().StringVar(&out, "out", "", "Directory to download matching images into")
	cmd.Flags().BoolVar(&publicDomain, "public-domain", true, "Keep only public-domain images")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel resolve calls")
	return cmd
}

// wallpaperBatch sizes each resolve batch: small enough that --limit 1 stops
// after a handful of lookups, large enough to keep --concurrency busy.
func wallpaperBatch(limit, concurrency int) int {
	return max(min(limit*2, searchPageSize), concurrency, 1)
}

// qualifyWallpaper reads the real pixel size from IIIF info.json and reports
// whether r meets the size and orientation filters. fail is set when the
// IIIF lookup failed.
func qualifyWallpaper(ctx context.Context, r ObjectSummary, minWidth, minHeight int, orientation string, downloadWidth int) (wallpaper, bool, *FetchFailure) {
	wp := wallpaper{ObjectNumber: r.ObjectNumber, Title: r.Title, Maker: r.Maker, Date: r.Date, ImageURL: r.ImageURL, Rights: r.Rights}
	info, err := fetchIIIFInfo(ctx, r.ImageURL)
	if err != nil {
		return wp, false, &FetchFailure{ID: r.ObjectNumber, Error: err.Error()}
	}
	wp.Width, wp.Height = info.Width, info.Height
	wp.Orientation = orientationOf(info.Width, info.Height)
	if wp.Width < minWidth || wp.Height < minHeight {
		return wp, false, nil
	}
	if orientation != "" && orientation != "any" && wp.Orientation != orientation {
		return wp, false, nil
	}
	wp.DownloadURL = iiifSized(r.ImageURL, downloadWidth)
	return wp, true, nil
}
