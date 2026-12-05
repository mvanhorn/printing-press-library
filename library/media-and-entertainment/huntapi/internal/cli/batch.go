// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
	})
}

type batchSummary struct {
	Total         int    `json:"total"`
	Reused        int    `json:"reused"`
	Submitted     int    `json:"submitted"`
	Completed     int    `json:"completed"`
	Failed        int    `json:"failed"`
	Skipped       int    `json:"skipped"`
	StillRunning  int    `json:"still_running"`
	CreditsSpent  int    `json:"credits_spent"`
	CreditsBefore *int64 `json:"credits_remaining_before"`
}

type batchOutput struct {
	Summary batchSummary     `json:"summary"`
	Results []downloadResult `json:"results"`
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var run downloadRun
	var flagMaxDuration, flagWaitTimeout, flagMaxCredits string
	var flagConcurrency int

	cmd := &cobra.Command{
		Use:   "batch <file|-|url...>",
		Short: "Download a list of URLs with bounded concurrency, skipping ones already downloaded and stopping at a credit cap",
		Long: `Read one URL per line (a file, or - for stdin; or pass the URLs themselves
as arguments; # comments and duplicates are skipped) and download each with download's submit, wait and save flow. URLs
already in local history with the same options are reused for free, unfinished jobs are resumed
instead of resubmitted, and new submissions stop at --max-credits or at the
live credit balance, whichever is lower.

Use this command to download many URLs at once. Do NOT use it to check a list
before paying; use 'preflight' instead. Do NOT use it for one URL; use
'download' instead.`,
		Example: `  huntapi-pp-cli batch urls.txt --audio --save ./audio --max-credits 20
  huntapi-pp-cli preflight urls.txt --out kept.txt && huntapi-pp-cli batch kept.txt --save ./media --concurrency 2
  huntapi-pp-cli batch 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --save ./audio`,
		Annotations: map[string]string{
			"mcp:read-only":   "false",
			"mcp:write-flags": "save",
			"pp:data-source":  "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("batch takes a URL list file, - for stdin, or URLs"))
			}
			if !looksLikeURL(args[0]) && len(args) > 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one URL list file, or URLs starting with http:// or https://"))
			}
			if err := resolveDownloadRun(&run, flagMaxDuration, flagWaitTimeout); err != nil {
				return err
			}
			maxCredits, capSet, err := parseCreditsFlag(flagMaxCredits)
			if err != nil {
				return err
			}
			if flagConcurrency < 1 || flagConcurrency > 10 {
				return usageErr(fmt.Errorf("--concurrency must be between 1 and 10"))
			}
			var urls []string
			if looksLikeURL(args[0]) {
				urls, err = readURLList("-", strings.NewReader(strings.Join(args, "\n")))
			} else {
				urls, err = readURLList(args[0], cmd.InOrStdin())
			}
			if err != nil {
				return err
			}
			if cliutil.IsDogfoodEnv() && len(urls) > 2 {
				urls = urls[:2]
			}
			run.Quiet = true
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := jobCtx(cmd, flags)
			defer cancel()
			var stderr io.Writer = cmd.ErrOrStderr()
			db := openHuntStoreForWrite(ctx, stderr)
			if db != nil {
				defer db.Close()
			}

			out := batchOutput{Results: make([]downloadResult, len(urls))}
			out.Summary.Total = len(urls)

			// One planning pass decides reuse and spend for every URL;
			// downloadOne only submits where this pass allowed it.
			stderr = &syncWriter{w: stderr}
			priors := make([]*huntJob, len(urls))
			newCount := int64(0)
			for i, u := range urls {
				priors[i] = planDownload(ctx, db, u, run, stderr)
				if priors[i] == nil {
					newCount++
				}
			}
			budget := newCount
			if capSet && maxCredits < budget {
				budget = maxCredits
			}
			if newCount > 0 && !cliutil.IsVerifyEnv() {
				if u, uErr := fetchUsage(ctx, c, db); uErr == nil {
					rem := u.Remaining
					out.Summary.CreditsBefore = &rem
					if rem < budget {
						budget = rem
					}
				} else {
					warnf(stderr, "could not read the credit balance (%s); relying on --max-credits", apiErrorText(uErr))
				}
			}
			if budget < newCount {
				fmt.Fprintf(stderr, "credit budget allows %d of %d new downloads; the rest are skipped\n", budget, newCount)
			}
			allow := make([]bool, len(urls))
			spent := int64(0)
			for i := range urls {
				if priors[i] == nil && spent < budget {
					allow[i] = true
					spent++
				}
			}

			type work struct{ idx int }
			jobs := make(chan work)
			var mu sync.Mutex
			var firstErr error
			var outOfCredits atomic.Bool
			var wg sync.WaitGroup
			for w := 0; w < flagConcurrency; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for wk := range jobs {
						i := wk.idx
						var res downloadResult
						var err error
						if outOfCredits.Load() && priors[i] == nil {
							res = downloadResult{URL: urls[i], CanonicalURL: canonicalMediaURL(urls[i]), Endpoint: run.Opts.kind(), Status: "Skipped", Note: "out of credits (HTTP 402)"}
						} else {
							res, err = downloadOne(ctx, c, db, urls[i], run, priors[i], allow[i], stderr)
							if isOutOfCredits(err) {
								outOfCredits.Store(true)
							}
						}
						mu.Lock()
						out.Results[i] = res
						if err != nil && firstErr == nil {
							firstErr = err
						}
						fmt.Fprintf(stderr, "[%d/%d] %s %s\n", i+1, len(urls), firstNonEmpty(res.Status, "?"), urls[i])
						mu.Unlock()
					}
				}()
			}
			for i, u := range urls {
				if ctx.Err() != nil {
					out.Results[i] = downloadResult{URL: u, CanonicalURL: canonicalMediaURL(u), Endpoint: run.Opts.kind(), Status: "Skipped", Note: "stopped: " + ctx.Err().Error()}
					continue
				}
				if priors[i] == nil && !allow[i] {
					out.Results[i] = downloadResult{URL: u, CanonicalURL: canonicalMediaURL(u), Endpoint: run.Opts.kind(), Status: "Skipped", Note: "credit budget reached"}
					continue
				}
				jobs <- work{idx: i}
			}
			close(jobs)
			wg.Wait()

			for _, r := range out.Results {
				switch {
				case r.Status == "Skipped":
					out.Summary.Skipped++
				case r.Status == "CompletedJob" && r.Error == "":
					out.Summary.Completed++
				case r.Status == "NotSubmitted":
				case r.Status == "Queued" || r.Status == "Running" || r.Status == "Pending":
					out.Summary.StillRunning++
				default:
					out.Summary.Failed++
				}
				if r.Reused {
					out.Summary.Reused++
				}
				if r.CreditsSpent > 0 {
					out.Summary.Submitted++
					out.Summary.CreditsSpent += r.CreditsSpent
				}
			}

			rows := make([]map[string]any, 0, len(out.Results))
			for _, r := range out.Results {
				rows = append(rows, toRow(r, "status", "reused", "title", "url", "local_path", "error"))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(stderr, "%d total: %d completed, %d reused, %d failed, %d still running, %d skipped, %d credits spent\n",
					out.Summary.Total, out.Summary.Completed, out.Summary.Reused, out.Summary.Failed, out.Summary.StillRunning, out.Summary.Skipped, out.Summary.CreditsSpent)
			}
			if err := emitResult(cmd, flags, out, rows, "no URLs in the list"); err != nil {
				return err
			}
			if out.Summary.Failed > 0 {
				msg := fmt.Sprintf("%d of %d downloads failed", out.Summary.Failed, out.Summary.Total)
				if firstErr != nil {
					msg += "; first error: " + strings.TrimSpace(firstErr.Error())
				}
				return apiErr(fmt.Errorf("%s", msg))
			}
			if out.Summary.StillRunning > 0 && !run.NoWait && !cliutil.IsDogfoodEnv() {
				return apiErr(fmt.Errorf("%d downloads were still running at --wait-timeout; finish them with: huntapi-pp-cli reconcile --save DIR", out.Summary.StillRunning))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&run.Opts.Audio, "audio", false, "Download audio only (audio endpoint, mp3 by default) instead of video")
	cmd.Flags().StringVar(&run.SaveDir, "save", "", "Directory to save the finished file into; without it only the hosted file URL is printed")
	cmd.Flags().BoolVar(&run.Force, "force", false, "Submit a new paid download even when local history already has this URL")
	cmd.Flags().BoolVar(&run.NoWait, "no-wait", false, "Return right after submitting, with the job id, instead of waiting")
	cmd.Flags().StringVar(&run.Opts.Quality, "quality", "", "Video quality (best, 1080p, 720p, 480p, 360p) or audio quality (best by default)")
	cmd.Flags().StringVar(&run.Opts.Format, "format", "", "Video format (mp4, webm, mkv) or audio format (mp3 by default)")
	cmd.Flags().StringVar(&run.Opts.DownloadType, "download-type", "", "audio_video, audio or video (default: audio_video for video, audio for --audio)")
	cmd.Flags().StringVar(&flagMaxDuration, "max-duration", "", "Keep at most this much of the media: seconds (1800) or a duration (30m)")
	cmd.Flags().StringVar(&flagWaitTimeout, "wait-timeout", "30m", "Give up waiting after this long; the job keeps running and 'wait' can resume it")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 3, "How many downloads run at the same time (1-10)")
	cmd.Flags().StringVar(&flagMaxCredits, "max-credits", "", "Spend at most this many credits on new downloads; reused URLs are free")
	return cmd
}
