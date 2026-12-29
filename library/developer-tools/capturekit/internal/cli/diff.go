// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type diffSide struct {
	CaptureID  int64  `json:"capture_id"`
	CapturedAt string `json:"captured_at"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

type diffResult struct {
	URL          string            `json:"url"`
	Options      map[string]string `json:"options"`
	Baseline     bool              `json:"baseline"`
	Changed      bool              `json:"changed"`
	ChangedRatio float64           `json:"changed_ratio"`
	Threshold    float64           `json:"threshold"`
	Method       string            `json:"method"`
	Previous     *diffSide         `json:"previous,omitempty"`
	Current      *diffSide         `json:"current,omitempty"`
	DiffFile     string            `json:"diff_file,omitempty"`
	Credits      int               `json:"credits"`
	Note         string            `json:"note,omitempty"`
}

func sideOf(r captureRow) *diffSide {
	return &diffSide{CaptureID: r.ID, CapturedAt: r.At, SHA256: r.SHA256, Bytes: r.Bytes, Width: r.Width, Height: r.Height}
}

// compareCaptures fills the verdict for two captures of the same options.
func compareCaptures(res *diffResult, prev captureRow, prevBytes []byte, cur captureRow, curBytes []byte, tolerance uint8, diffOut string) error {
	res.Previous, res.Current = sideOf(prev), sideOf(cur)
	if prev.SHA256 == cur.SHA256 {
		res.Method, res.ChangedRatio, res.Changed = "sha256", 0, false
		return nil
	}
	ratio, mask, note, ok := pixelDiff(prevBytes, curBytes, tolerance)
	if !ok {
		res.Method, res.ChangedRatio, res.Changed, res.Note = "sha256", 1, true, note
		return nil
	}
	res.Method, res.ChangedRatio, res.Note = "pixels", ratio, note
	res.Changed = ratio > res.Threshold
	if diffOut != "" && mask != nil {
		png, err := encodePNG(mask)
		if err != nil {
			return err
		}
		if err := writeOutputFile(diffOut, png); err != nil {
			return err
		}
		res.DiffFile = diffOut
	}
	return nil
}

func newNovelDiffCmd(flags *rootFlags) *cobra.Command {
	var opts captureFlagSet
	var flagThreshold float64
	var flagTolerance int
	var flagFailOnChange bool
	var flagDiffOut string

	cmd := &cobra.Command{
		Use:   "diff [url]",
		Short: "Re-capture a page and see whether it looks different from its last screenshot, with a changed-pixel ratio.",
		Long: `Capture a URL again with the options of its last stored capture (or the
capture flags you pass) and compare it with that previous capture: equal
file hashes mean no change, otherwise the share of changed pixels is
measured (PNG and JPEG; WebP and PDF compare hashes only). A ratio above
--threshold counts as a change and is recorded in history; --diff-out writes
a PNG with changed pixels in red. The first run of a URL stores a baseline.

Use this command to check whether a page LOOKS different from its last
screenshot (pixels and image hash). Do NOT use this command for changes in
title, description, og:image or links; use 'page-diff' instead. Do NOT use
it just to save a screenshot; use 'shot' instead.

--data-source local compares the last two stored captures without a new
capture (free). Exit code 6 with --fail-on-change when a change is found.`,
		Example: strings.Trim(`
  capturekit-pp-cli diff https://capturekit.dev --threshold 0.01 --json
  capturekit-pp-cli diff https://capturekit.dev/pricing --device iphone_14_pro --diff-out pricing-diff.png
  capturekit-pp-cli diff https://capturekit.dev --data-source local --fail-on-change`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":      "auto",
			"pp:happy-args":       "url=https://capturekit.dev",
			"pp:live-happy-path":  "true",
			"mcp:write-flags":     "diff-out",
			"pp:typed-exit-codes": "0,6",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "diff")
			}
			pageURL, err := singleURLArg(cmd, args, "diff")
			if err != nil {
				return err
			}
			if flagThreshold < 0 || flagThreshold > 1 {
				return usageErr(fmt.Errorf("--threshold must be between 0 and 1 (share of changed pixels)"))
			}
			if flagTolerance < 0 || flagTolerance > 255 {
				return usageErr(fmt.Errorf("--tolerance must be between 0 and 255"))
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := ckStore(ctx)
			if db == nil && flags.dataSource != "local" {
				return configErr(fmt.Errorf("diff compares with earlier captures in the local store, which is off (CAPTUREKIT_NO_LOCAL_DATA) or could not be opened; nothing was captured"))
			}
			res := diffResult{URL: pageURL, Threshold: flagThreshold}
			// Options: the flags when given, else those of the URL's last capture.
			var params map[string]string
			lastProxyID := ""
			if opts.changed(cmd) {
				if params, err = opts.params(cmd, pageURL); err != nil {
					return err
				}
			} else if last, err := recentCaptures(ctx, db, pageURL, "", 1); err == nil && len(last) == 1 {
				params = optionsToParams(pageURL, last[0].Options)
				lastProxyID = last[0].Options[proxyIDKey]
			} else {
				params = map[string]string{"url": pageURL}
			}
			copts := canonicalCaptureOptions(params)
			// The last capture went through a proxy this run does not use: a new
			// capture would fetch another view of the page and file it under the
			// old proxy's identity. Comparing the stored captures is fine (no
			// request); capturing again is refused.
			if lastProxyID != "" && copts[proxyIDKey] != lastProxyID {
				if flags.dataSource != "local" {
					return usageErr(fmt.Errorf("the last capture of %s was made through a proxy, and diff does not send one: "+
						"compare the stored proxy captures with --data-source local, or pass capture flags (such as --full-page or --device ipad) "+
						"to diff the page without a proxy as a separate baseline", pageURL))
				}
				copts[proxyIDKey] = lastProxyID
			}
			hash := captureOptionsHash(pageURL, copts)
			res.Options = copts
			if flags.dataSource == "local" {
				pair, err := recentCaptures(ctx, db, pageURL, hash, 2)
				if err != nil {
					return fmt.Errorf("reading local captures: %w", err)
				}
				if len(pair) < 2 {
					res.Baseline = len(pair) == 1
					res.Note = fmt.Sprintf("%d stored capture(s) of %s with these options; diff needs two (run without --data-source local to capture)", len(pair), pageURL)
					return emitDiff(cmd, flags, res, false)
				}
				cur, prev := pair[0], pair[1]
				curBytes, err1 := os.ReadFile(cur.BlobPath)
				prevBytes, err2 := os.ReadFile(prev.BlobPath)
				if err1 != nil || err2 != nil {
					return fmt.Errorf("stored capture files are missing from %s", blobDir())
				}
				if err := compareCaptures(&res, prev, prevBytes, cur, curBytes, uint8(flagTolerance), flagDiffOut); err != nil {
					return err
				}
				return emitDiff(cmd, flags, res, flagFailOnChange)
			}
			prevList, err := recentCaptures(ctx, db, pageURL, hash, 1)
			if err != nil {
				return fmt.Errorf("reading local captures: %w", err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			sink := &artifactSink{}
			raw, ct, err := ckCaptureBytes(withSink(ctx, sink), c, params, "diff")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res.Credits = 1
			cur := captureRow{At: nowTS(), SHA256: sha256Hex(raw), Bytes: int64(len(raw)), ContentType: ct}
			if cr := sink.lastCapture(); cr != nil {
				cur = *cr
			}
			if len(prevList) == 0 {
				res.Baseline, res.Current = true, sideOf(cur)
				res.Note = "first capture of this URL with these options: stored as the baseline for the next diff"
				return emitDiff(cmd, flags, res, false)
			}
			prev := prevList[0]
			prevBytes, err := os.ReadFile(prev.BlobPath)
			if err != nil {
				res.Baseline, res.Current = true, sideOf(cur)
				res.Note = "the previous capture file is gone from the local store; this capture is the new baseline"
				return emitDiff(cmd, flags, res, false)
			}
			if err := compareCaptures(&res, prev, prevBytes, cur, raw, uint8(flagTolerance), flagDiffOut); err != nil {
				return err
			}
			if res.Changed {
				recordChange(ctx, db, "visual", pageURL, prev.ID, cur.ID, res.ChangedRatio, map[string]any{
					"method": res.Method, "changed_ratio": res.ChangedRatio, "threshold": res.Threshold,
					"previous_sha256": prev.SHA256, "current_sha256": cur.SHA256, "note": res.Note})
			}
			return emitDiff(cmd, flags, res, flagFailOnChange)
		},
	}
	addCaptureFlags(cmd, &opts, true)
	cmd.Flags().Float64Var(&flagThreshold, "threshold", 0.01, "Share of changed pixels (0-1) above which the page counts as changed")
	cmd.Flags().IntVar(&flagTolerance, "tolerance", 16, "Per-channel color difference (0-255) ignored as noise")
	cmd.Flags().BoolVar(&flagFailOnChange, "fail-on-change", false, "Exit with code 6 when a change is found (for CI)")
	cmd.Flags().StringVar(&flagDiffOut, "diff-out", "", "Write a PNG with changed pixels in red to this file")
	return cmd
}

func emitDiff(cmd *cobra.Command, flags *rootFlags, res diffResult, failOnChange bool) error {
	var err error
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		err = printJSONFiltered(cmd.OutOrStdout(), res, flags)
	} else {
		w := cmd.OutOrStdout()
		switch {
		case res.Baseline && res.Previous == nil:
			fmt.Fprintf(w, "%s: baseline stored\n", res.URL)
		case res.Changed:
			fmt.Fprintf(w, "%s: CHANGED, %.2f%% of pixels differ (threshold %.2f%%)\n", res.URL, res.ChangedRatio*100, res.Threshold*100)
		case res.Current != nil:
			fmt.Fprintf(w, "%s: no visual change (%.2f%% of pixels differ, by %s)\n", res.URL, res.ChangedRatio*100, res.Method)
		}
		if res.Note != "" {
			fmt.Fprintln(w, "note: "+res.Note)
		}
		if res.DiffFile != "" {
			fmt.Fprintln(w, "diff image: "+res.DiffFile)
		}
	}
	if err != nil {
		return err
	}
	if failOnChange && res.Changed {
		return &cliError{code: 6, err: fmt.Errorf("%s changed: %.2f%% of pixels differ", res.URL, res.ChangedRatio*100)}
	}
	return nil
}
