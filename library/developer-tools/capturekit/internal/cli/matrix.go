// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil"
)

type matrixVariant struct {
	Variant string `json:"variant"`
	File    string `json:"file,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Reused  bool   `json:"reused"`
	Credits int    `json:"credits"`
	Error   string `json:"error,omitempty"`
	params  map[string]string
}

type matrixView struct {
	URL           string          `json:"url"`
	Dir           string          `json:"dir"`
	Manifest      string          `json:"manifest"`
	Captured      int             `json:"captured"`
	Reused        int             `json:"reused"`
	Failed        int             `json:"failed"`
	Credits       int             `json:"credits"`
	Variants      []matrixVariant `json:"variants"`
	FetchFailures []fetchFailure  `json:"fetch_failures,omitempty"`
}

func newNovelMatrixCmd(flags *rootFlags) *cobra.Command {
	var opts captureFlagSet
	var flagDevices, flagViewports, flagDir, flagReuse string
	var flagConcurrency int

	cmd := &cobra.Command{
		Use:   "matrix [url]",
		Short: "Screenshot one URL across several device presets and viewports at once into a dated folder with a manifest.",
		Long: `Capture one URL once per device preset (--devices) and per viewport
(--viewports WIDTHxHEIGHT), --concurrency at a time, into
<dir>/<host>/<date>/ with one file per variant and a manifest.json. A
variant with an identical stored capture younger than --reuse-within is
copied for free; each other variant costs 1 credit.

Use this command to screenshot ONE URL across several device presets or
viewports at once. Do NOT use this command for many different URLs; use
'batch' instead. Do NOT use it for a single screenshot; use 'shot' instead.`,
		Example: strings.Trim(`
  capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad --viewports 1280x800 --json
  capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad,pixel_7_pro
  capturekit-pp-cli matrix https://capturekit.dev/pricing --viewports 375x812,768x1024,1440x900 --full-page --dir qa`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":     "live",
			"pp:happy-args":      "url=https://capturekit.dev;--devices=iphone_14_pro",
			"pp:live-happy-path": "true",
			"mcp:write-flags":    "dir",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "matrix")
			}
			pageURL, err := singleURLArg(cmd, args, "matrix")
			if err != nil {
				return err
			}
			base, err := opts.params(cmd, pageURL)
			if err != nil {
				return err
			}
			variants := make([]matrixVariant, 0)
			seen := map[string]bool{}
			for _, d := range splitList(flagDevices) {
				dev, err := normalizeDevice(d)
				if err != nil {
					return err
				}
				if seen[dev] {
					continue
				}
				seen[dev] = true
				p := map[string]string{}
				for k, v := range base {
					p[k] = v
				}
				p["device"] = dev
				variants = append(variants, matrixVariant{Variant: dev, params: p})
			}
			for _, v := range splitList(flagViewports) {
				w, h, err := parseViewport(v)
				if err != nil {
					return err
				}
				name := fmt.Sprintf("%dx%d", w, h)
				if seen[name] {
					continue
				}
				seen[name] = true
				p := map[string]string{}
				for k, val := range base {
					p[k] = val
				}
				p["viewport_width"], p["viewport_height"] = strconv.Itoa(w), strconv.Itoa(h)
				variants = append(variants, matrixVariant{Variant: name, params: p})
			}
			if len(variants) == 0 {
				return usageErr(fmt.Errorf("matrix needs --devices and/or --viewports, e.g. --devices iphone_14_pro,ipad"))
			}
			if len(variants) > 40 {
				return usageErr(fmt.Errorf("%d variants: matrix takes at most 40 per run", len(variants)))
			}
			if flagConcurrency < 1 || flagConcurrency > 10 {
				return usageErr(fmt.Errorf("--concurrency must be between 1 and 10"))
			}
			maxAge, err := parseReuseWindow(flagReuse, flags.noCache)
			if err != nil {
				return err
			}
			if cliutil.IsDogfoodEnv() && len(variants) > 1 {
				variants = variants[:1]
			}
			dir := filepath.Join(firstNonEmpty(flagDir, "captures"), firstNonEmpty(slugify(hostOf(pageURL), 60), "page"), time.Now().Format("2006-01-02"))
			view := matrixView{URL: pageURL, Dir: dir, Manifest: filepath.Join(dir, "manifest.json")}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := ckStore(ctx)
			for _, v := range variants {
				copts := canonicalCaptureOptions(v.params)
				if _, ok := findReusableCapture(ctx, db, captureOptionsHash(pageURL, copts), maxAge); !ok {
					// Fail fast on a missing key before any work starts.
					if _, err := flags.newClient(); err != nil {
						return err
					}
					break
				}
			}
			// Built on first use: a reusable capture can age out or lose its
			// file between planning and its turn.
			getClient := sync.OnceValues(func() (*client.Client, error) { return flags.newClient() })
			runCtx, stop := context.WithCancel(ctx)
			defer stop()
			var fatalOnce sync.Once
			var fatal error
			work := func(v matrixVariant) matrixVariant {
				copts := canonicalCaptureOptions(v.params)
				if hit, ok := findReusableCapture(runCtx, db, captureOptionsHash(pageURL, copts), maxAge); ok {
					target := filepath.Join(dir, captureFileName(pageURL, copts, extForContent(hit.ContentType, captureFormat(copts))))
					n, err := copyFile(hit.BlobPath, target)
					if err != nil {
						v.Error = err.Error()
						return v
					}
					v.File, v.Bytes, v.SHA256, v.Width, v.Height, v.Reused = target, n, hit.SHA256, hit.Width, hit.Height, true
					logReuse(runCtx, "/v1/capture", v.params, "matrix", n)
					return v
				}
				if runCtx.Err() != nil {
					v.Error = "matrix stopped before this variant"
					return v
				}
				cl, err := getClient()
				if err != nil {
					v.Error = err.Error()
					fatalOnce.Do(func() { fatal = err; stop() })
					return v
				}
				sink := &artifactSink{}
				raw, ct, err := ckCaptureBytes(withSink(runCtx, sink), cl, v.params, "matrix")
				if err != nil {
					v.Error = apiErrorText(err)
					if isFatalAPIError(err) {
						fatalOnce.Do(func() { fatal = err; stop() })
					}
					return v
				}
				v.Credits = 1
				target := filepath.Join(dir, captureFileName(pageURL, copts, extForContent(ct, captureFormat(copts))))
				if err := writeOutputFile(target, raw); err != nil {
					v.Error = err.Error()
					return v
				}
				v.File, v.Bytes, v.SHA256 = target, int64(len(raw)), sha256Hex(raw)
				if cr := sink.lastCapture(); cr != nil {
					v.Width, v.Height = cr.Width, cr.Height
				}
				return v
			}
			results := make([]matrixVariant, len(variants))
			runPool(flagConcurrency, len(variants), func(i int) { results[i] = work(variants[i]) })
			view.Variants = results
			for _, r := range results {
				view.Credits += r.Credits
				switch {
				case r.Error != "":
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.Variant, Error: r.Error})
				case r.Reused:
					view.Reused++
				default:
					view.Captured++
				}
			}
			if view.Captured+view.Reused > 0 {
				raw, _ := json.MarshalIndent(map[string]any{"url": storeURL(pageURL), "created_at": nowTS(), "options": canonicalCaptureOptions(base), "variants": results}, "", "  ")
				if err := writeOutputFile(view.Manifest, raw); err != nil {
					warnf(cmd.ErrOrStderr(), "%v", err)
				}
			} else {
				view.Manifest = ""
			}
			if view.Failed > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d variants failed; %d captured, %d reused", view.Failed, len(variants), view.Captured, view.Reused)
			}
			rows := make([]map[string]any, 0, len(results))
			for _, r := range results {
				rows = append(rows, map[string]any{"variant": r.Variant, "file": r.File, "bytes": r.Bytes, "reused": r.Reused, "error": truncate(r.Error, 60)})
			}
			if err := emitResult(cmd, flags, view, rows, ""); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if view.Captured+view.Reused == 0 {
				return apiErr(fmt.Errorf("no variant was captured"))
			}
			return nil
		},
	}
	addCaptureFlags(cmd, &opts, false)
	cmd.Flags().StringVar(&flagDevices, "devices", "", "Comma-separated device presets, e.g. iphone_14_pro,ipad,pixel_7_pro")
	cmd.Flags().StringVar(&flagViewports, "viewports", "", "Comma-separated viewports as WIDTHxHEIGHT, e.g. 375x812,1440x900")
	cmd.Flags().StringVar(&flagDir, "dir", "captures", "Base folder; files go to <dir>/<host>/<date>/")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 3, "Captures in flight at once (1-10)")
	cmd.Flags().StringVar(&flagReuse, "reuse-within", "24h", "Reuse an identical stored capture this recent (0 always captures)")
	return cmd
}
