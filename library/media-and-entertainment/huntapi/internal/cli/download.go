// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/store"
)

// downloadResult is the outcome of one URL in download and batch.
type downloadResult struct {
	URL          string  `json:"url"`
	CanonicalURL string  `json:"canonical_url"`
	Endpoint     string  `json:"endpoint"`
	JobID        string  `json:"job_id,omitempty"`
	Status       string  `json:"status"`
	Reused       bool    `json:"reused"`
	CreditsSpent int     `json:"credits_spent"`
	Title        string  `json:"title,omitempty"`
	Channel      string  `json:"channel,omitempty"`
	Duration     float64 `json:"duration,omitempty"`
	ResponseURL  string  `json:"response_url,omitempty"`
	LocalPath    string  `json:"local_path,omitempty"`
	SHA256       string  `json:"sha256,omitempty"`
	Bytes        int64   `json:"bytes,omitempty"`
	Error        string  `json:"error,omitempty"`
	Note         string  `json:"note,omitempty"`
}

// downloadRun holds what one download needs beyond the URL.
type downloadRun struct {
	Opts        downloadOptions
	SaveDir     string
	Force       bool
	NoWait      bool
	WaitTimeout time.Duration
	Quiet       bool
}

func resultFromJob(r *downloadResult, j huntJob) {
	r.JobID = j.ID
	r.Status = firstNonEmpty(j.Status, r.Status)
	r.Title = firstNonEmpty(j.Title, r.Title)
	r.Channel = firstNonEmpty(j.Channel, r.Channel)
	if j.Duration > 0 {
		r.Duration = j.Duration
	}
	r.ResponseURL = firstNonEmpty(j.ResponseURL, r.ResponseURL)
	r.LocalPath = firstNonEmpty(j.LocalPath, r.LocalPath)
	r.SHA256 = firstNonEmpty(j.SHA256, r.SHA256)
	if j.Bytes > 0 {
		r.Bytes = j.Bytes
	}
	if j.Error != "" && j.Status != "CompletedJob" {
		r.Error = j.Error
	}
}

func jsonMarshalString(v any) (string, error) {
	raw, err := json.Marshal(v)
	return string(raw), err
}

// planDownload returns the job local history can reuse for rawURL with the
// same download options, or nil when a new paid submit is needed.
func planDownload(ctx context.Context, db *store.Store, rawURL string, run downloadRun, stderr io.Writer) *huntJob {
	if run.Force {
		return nil
	}
	prior, ok, err := findReusableJob(ctx, db, canonicalMediaURL(rawURL), run.Opts.kind(), run.Opts.key())
	if err != nil {
		warnf(stderr, "local history lookup failed: %v", err)
	}
	if !ok {
		return nil
	}
	return &prior
}

// downloadOne reuses prior (when set) or submits, then waits and saves one
// URL. A new paid submit happens only when allowSubmit is true, so callers
// that budget credits (batch) decide every spend in one place. db may be nil.
// The returned error carries the typed exit code; the result is always
// filled in as far as the run got.
func downloadOne(ctx context.Context, c *client.Client, db *store.Store, rawURL string, run downloadRun, prior *huntJob, allowSubmit bool, stderr io.Writer) (downloadResult, error) {
	kind := run.Opts.kind()
	res := downloadResult{URL: rawURL, CanonicalURL: canonicalMediaURL(rawURL), Endpoint: kind, Status: "Pending"}

	var job huntJob
	submit := func() error {
		if !allowSubmit {
			res.Status, res.Note = "Skipped", "credit budget reached"
			return nil
		}
		id, err := submitDownload(ctx, c, rawURL, run.Opts)
		if errors.Is(err, errVerifySynthetic) {
			res.Status, res.Note = "NotSubmitted", "verify harness: no download submitted"
			return nil
		}
		if err != nil {
			res.Status = "SubmitFailed"
			res.Error = apiErrorText(err)
			return err
		}
		res.CreditsSpent = 1
		job = huntJob{ID: id, Endpoint: kind, Query: rawURL, CanonicalURL: res.CanonicalURL, Status: "Queued", SubmittedAt: nowUTC()}
		if raw, mErr := jsonMarshalString(run.Opts.body(rawURL)); mErr == nil {
			job.ArgsJSON = raw
		}
		if err := upsertHuntJob(ctx, db, job); err != nil {
			warnf(stderr, "%v", err)
		}
		return nil
	}

	if prior != nil {
		job = *prior
		res.Reused = true
		res.Note = "reused job " + prior.ID + " from local history; pass --force to pay for a new download"
	} else {
		if err := submit(); err != nil || job.ID == "" {
			return res, err
		}
	}
	resultFromJob(&res, job)

	if !isTerminalStatus(job.Status) {
		if run.NoWait {
			res.Note = firstNonEmpty(res.Note, "submitted; follow it with: huntapi-pp-cli wait "+job.ID)
			return res, nil
		}
		final, err := waitForJob(ctx, c, job.ID, waitOptions{Timeout: run.WaitTimeout, Quiet: run.Quiet}, stderr)
		if err != nil && res.Reused && httpStatusOf(err) == http.StatusNotFound {
			// The reused in-flight job expired on HuntAPI: forget it and start over.
			if mErr := markJobGone(ctx, db, job.ID); mErr != nil {
				warnf(stderr, "%v", mErr)
			}
			res.Reused, res.Note = false, ""
			job = huntJob{}
			if sErr := submit(); sErr != nil || job.ID == "" {
				if res.Status == "Skipped" {
					res.Note = "earlier job expired on HuntAPI and the credit budget is used up; run again to submit it"
				}
				return res, sErr
			}
			resultFromJob(&res, job)
			final, err = waitForJob(ctx, c, job.ID, waitOptions{Timeout: run.WaitTimeout, Quiet: run.Quiet}, stderr)
		}
		if final.ID != "" {
			final.CanonicalURL = firstNonEmpty(final.CanonicalURL, res.CanonicalURL)
			final.Query = firstNonEmpty(final.Query, rawURL)
			if uErr := upsertHuntJob(ctx, db, final); uErr != nil {
				warnf(stderr, "%v", uErr)
			}
			job = final
			resultFromJob(&res, final)
		}
		if errors.Is(err, errJobWaitTimeout) {
			res.Note = "still " + firstNonEmpty(job.Status, "pending") + "; resume with: huntapi-pp-cli wait " + job.ID
			if cliutil.IsDogfoodEnv() {
				return res, nil
			}
			return res, apiErr(fmt.Errorf("job %s did not finish within %s; resume with: huntapi-pp-cli wait %s", job.ID, run.WaitTimeout, job.ID))
		}
		if err != nil {
			res.Error = apiErrorText(err)
			return res, classifyAPIErrorOnly(err)
		}
	}
	if err := jobOutcomeErr(job); err != nil {
		res.Error = firstNonEmpty(res.Error, err.Error())
		return res, err
	}

	if run.SaveDir != "" {
		if res.LocalPath != "" {
			absDir, _ := filepath.Abs(run.SaveDir)
			if _, err := os.Stat(res.LocalPath); err == nil && filepath.Dir(res.LocalPath) == absDir {
				return res, nil
			}
		}
		if !canDialMediaHost() {
			res.Note = "verify harness: file not saved"
			return res, nil
		}
		saved, err := saveJobFile(ctx, job, run.SaveDir)
		if err != nil {
			res.Error = err.Error()
			hint := ""
			if res.Reused {
				hint = "; the hosted link of a reused job may have expired, retry with --force"
			}
			return res, apiErr(fmt.Errorf("%w%s", err, hint))
		}
		res.LocalPath, res.SHA256, res.Bytes = saved.Path, saved.SHA256, saved.Bytes
		job.LocalPath, job.SHA256, job.Bytes = saved.Path, saved.SHA256, saved.Bytes
		if err := upsertHuntJob(ctx, db, job); err != nil {
			warnf(stderr, "%v", err)
		}
	}
	return res, nil
}

// openHuntStoreForWrite opens the local store unless local data is disabled.
// A failure is a warning: downloads still work without history.
func openHuntStoreForWrite(ctx context.Context, stderr io.Writer) *store.Store {
	if localDataDisabled() {
		return nil
	}
	db, err := openHuntStore(ctx)
	if err != nil {
		warnf(stderr, "local history unavailable: %v", err)
		return nil
	}
	return db
}

func resolveDownloadRun(run *downloadRun, maxDuration, waitTimeout string) error {
	md, err := parseSecondsFlag("max-duration", maxDuration)
	if err != nil {
		return err
	}
	run.Opts.MaxDuration = md
	wt, err := parseLooseDuration(firstNonEmpty(waitTimeout, "30m"))
	if err != nil {
		return usageErr(fmt.Errorf("invalid --wait-timeout %q", waitTimeout))
	}
	run.WaitTimeout = wt
	if cliutil.IsDogfoodEnv() && run.WaitTimeout > 25*time.Second {
		run.WaitTimeout = 25 * time.Second
	}
	if t := strings.TrimSpace(run.Opts.DownloadType); t != "" && t != "audio_video" && t != "audio" && t != "video" {
		return usageErr(fmt.Errorf("invalid --download-type %q: use audio_video, audio or video", t))
	}
	return nil
}

func newNovelDownloadCmd(flags *rootFlags) *cobra.Command {
	var run downloadRun
	var flagMaxDuration, flagWaitTimeout string

	cmd := &cobra.Command{
		Use:   "download <url>",
		Short: "Turn a media URL into a saved video or audio file in one command: submit, wait with progress, save",
		Long: `Submit a video or audio download, wait for the job with progress on stderr, and
save the hosted file into --save (or print its URL). Every job is recorded in
local history, and a URL already downloaded is reused instead of paying again
(pass --force to download it anew).

Use this command to turn one media URL into a local file (or its hosted URL) in
a single call. Do NOT use it to submit without waiting; use 'video' or 'audio'
instead. Do NOT use it for many URLs; use 'batch' instead.

Costs 1 credit per new download; reused URLs cost nothing.`,
		Example: `  huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --save ./media
  huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --quality 720p --json
  huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --max-duration 1800 --save ./audio`,
		Annotations: map[string]string{
			"mcp:read-only":      "false",
			"mcp:write-flags":    "save",
			"pp:live-happy-path": "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "url=https://www.youtube.com/watch?v=Z5YP8kznWZs;--audio;--max-duration=30",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "download")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("download takes exactly one media URL"))
			}
			if err := resolveDownloadRun(&run, flagMaxDuration, flagWaitTimeout); err != nil {
				return err
			}
			run.Quiet = flags.quiet
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := jobCtx(cmd, flags)
			defer cancel()
			db := openHuntStoreForWrite(ctx, cmd.ErrOrStderr())
			if db != nil {
				defer db.Close()
			}
			prior := planDownload(ctx, db, args[0], run, cmd.ErrOrStderr())
			res, runErr := downloadOne(ctx, c, db, args[0], run, prior, true, cmd.ErrOrStderr())
			if res.Note != "" && wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintln(cmd.ErrOrStderr(), res.Note)
			}
			if runErr != nil && res.JobID == "" {
				return classifyAPIError(cmd.ErrOrStderr(), runErr, flags)
			}
			runErr = classifyAPIErrorOnly(runErr)
			if err := emitResult(cmd, flags, res, []map[string]any{toRow(res, "status", "job_id", "title", "duration", "reused", "local_path", "response_url")}, ""); err != nil {
				return err
			}
			return runErr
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
	return cmd
}
