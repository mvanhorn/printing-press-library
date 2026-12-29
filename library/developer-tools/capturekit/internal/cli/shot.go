// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// shotResult is what shot reports for the saved file.
type shotResult struct {
	URL        string `json:"url"`
	File       string `json:"file"`
	Format     string `json:"format"`
	Device     string `json:"device,omitempty"`
	Bytes      int64  `json:"bytes"`
	SHA256     string `json:"sha256"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Reused     bool   `json:"reused"`
	Credits    int    `json:"credits"`
	CapturedAt string `json:"captured_at"`
	CaptureID  int64  `json:"capture_id,omitempty"`
}

func newNovelShotCmd(flags *rootFlags) *cobra.Command {
	var opts captureFlagSet
	var flagOutput, flagDir, flagReuse string

	cmd := &cobra.Command{
		Use:   "shot [url]",
		Short: "Save a screenshot or PDF of one URL to a well-named file, reusing an identical recent capture instead of paying again.",
		Long: `Save a screenshot or PDF of one URL to a file named after the page and options
(capturekit-dev_pricing-<hash>_iphone-14-pro.png), or to --output. When the local
history holds a capture of the same URL with the same options younger than
--reuse-within, its bytes are copied for free; otherwise one capture is made
(1 credit) and kept for later reuse, diff and history.

Use this command to save a screenshot or PDF of ONE URL to a file with
automatic naming and reuse of an identical recent capture. Do NOT use this
command for many URLs; use 'batch' instead. Do NOT use it for several devices
of one URL; use 'matrix' instead. Do NOT use it to detect changes; use 'diff'
instead.

--data-source local only reuses (exit 3 when nothing is stored); live always
captures.`,
		Example: strings.Trim(`
  capturekit-pp-cli shot https://capturekit.dev --device iphone_14_pro --reuse-within 24h --json
  capturekit-pp-cli shot https://capturekit.dev/blog --format pdf --full-page
  capturekit-pp-cli shot https://capturekit.dev --viewport 1440x900 --remove-cookie-banners -o home.png`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":      "auto",
			"pp:happy-args":       "url=https://capturekit.dev;--reuse-within=24h",
			"pp:live-happy-path":  "true",
			"mcp:write-flags":     "dir",
			"pp:typed-exit-codes": "0,3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shot")
			}
			pageURL, err := singleURLArg(cmd, args, "shot")
			if err != nil {
				return err
			}
			params, err := opts.params(cmd, pageURL)
			if err != nil {
				return err
			}
			maxAge, err := parseReuseWindow(flagReuse, flags.noCache)
			if err != nil {
				return err
			}
			local := flags.dataSource == "local"
			if flags.dataSource == "live" {
				maxAge = 0
			} else if local && maxAge == 0 {
				maxAge = anyAge
			}
			copts := canonicalCaptureOptions(params)
			hash := captureOptionsHash(pageURL, copts)
			target := flagOutput
			if target == "" {
				target = filepath.Join(flagDir, captureFileName(pageURL, copts, extForContent("", captureFormat(copts))))
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			res := shotResult{URL: pageURL, File: target, Format: captureFormat(copts), Device: copts["device"]}
			if hit, ok := findReusableCapture(ctx, ckStore(ctx), hash, maxAge); ok {
				n, err := copyFile(hit.BlobPath, target)
				if err != nil {
					return err
				}
				res.Bytes, res.SHA256, res.Width, res.Height = n, hit.SHA256, hit.Width, hit.Height
				res.Reused, res.CapturedAt, res.CaptureID = true, hit.At, hit.ID
				logReuse(ctx, "/v1/capture", params, "shot", n)
				return emitShot(cmd, flags, res)
			}
			if local {
				return notFoundErr(fmt.Errorf("no stored capture of %s with these options; run without --data-source local to capture it", pageURL))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			sink := &artifactSink{}
			raw, ct, err := ckCaptureBytes(withSink(ctx, sink), c, params, "shot")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if flagOutput == "" {
				target = filepath.Join(flagDir, captureFileName(pageURL, copts, extForContent(ct, captureFormat(copts))))
			}
			if err := writeOutputFile(target, raw); err != nil {
				return err
			}
			res.File, res.Bytes, res.SHA256, res.Credits, res.CapturedAt = target, int64(len(raw)), sha256Hex(raw), 1, nowTS()
			if cr := sink.lastCapture(); cr != nil {
				res.Width, res.Height, res.CaptureID, res.CapturedAt = cr.Width, cr.Height, cr.ID, cr.At
			}
			return emitShot(cmd, flags, res)
		},
	}
	addCaptureFlags(cmd, &opts, true)
	cmd.Flags().StringVarP(&flagOutput, "output", "o", "", "File to write (default: a name built from the URL and options)")
	cmd.Flags().StringVar(&flagDir, "dir", "", "Folder for the auto-named file (default: current folder)")
	cmd.Flags().StringVar(&flagReuse, "reuse-within", "24h", "Reuse an identical stored capture this recent, e.g. 6h or 7d (0 always captures)")
	return cmd
}

func emitShot(cmd *cobra.Command, flags *rootFlags, res shotResult) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), res, flags)
	}
	how := "captured (1 credit)"
	if res.Reused {
		how = "reused capture from " + res.CapturedAt + " (0 credits)"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s  %d bytes  %s\n", res.File, res.Bytes, how)
	return nil
}
