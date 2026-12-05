// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
)

type reconcileEntry struct {
	JobID     string `json:"job_id"`
	URL       string `json:"url"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Title     string `json:"title,omitempty"`
	LocalPath string `json:"local_path,omitempty"`
	NewJobID  string `json:"new_job_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

type reconcileOutput struct {
	Refreshed     []reconcileEntry `json:"refreshed"`
	Saved         []reconcileEntry `json:"saved"`
	Retried       []reconcileEntry `json:"retried"`
	FetchFailures []fetchFailure   `json:"fetch_failures"`
	Summary       struct {
		Checked      int `json:"checked"`
		Finished     int `json:"finished"`
		StillRunning int `json:"still_running"`
		Saved        int `json:"saved"`
		Retried      int `json:"retried"`
		CreditsSpent int `json:"credits_spent"`
	} `json:"summary"`
}

var terminalStatusList = []string{"CompletedJob", "Error", "NotFound", "BadRequest"}

func newNovelReconcileCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagSave, flagMaxCredits string
	var flagRetryFailed bool
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "reconcile",
		Short: "Refresh every unfinished job at once, save finished files and optionally retry failures under a credit cap.",
		Long: `Poll every job that local history still shows as unfinished (one request each,
no waiting) and record the new status. With --save, finished jobs that have no
local file yet are downloaded into that directory. With --retry-failed, jobs
that ended in Error are resubmitted, at most --max-credits of them (required)
and never more than the live credit balance; a URL that later completed is
not retried.

Use this command to refresh all unfinished or lost jobs at once. Do NOT use it
to block on a single job; use 'wait' instead.`,
		Example: `  huntapi-pp-cli reconcile --since 2d --json
  huntapi-pp-cli reconcile --save ./media --retry-failed --max-credits 5`,
		Annotations: map[string]string{
			"mcp:read-only":   "false",
			"mcp:write-flags": "save",
			"pp:data-source":  "live",
			// Without --save or --retry-failed it only re-polls jobs and
			// updates the local store, so live dogfood may run it for real.
			"pp:preview-happy-path": "true",
			"pp:happy-args":         "--since=2d",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "reconcile")
			}
			since, err := parseSinceFlag(flagSince)
			if err != nil {
				return err
			}
			maxCredits, capSet, err := parseCreditsFlag(flagMaxCredits)
			if err != nil {
				return err
			}
			if flagRetryFailed && !capSet {
				return usageErr(fmt.Errorf("--retry-failed spends credits: also pass --max-credits N"))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			limit := flagLimit
			if cliutil.IsDogfoodEnv() && limit > 5 {
				limit = 5
			}
			out := reconcileOutput{Refreshed: make([]reconcileEntry, 0), Saved: make([]reconcileEntry, 0), Retried: make([]reconcileEntry, 0), FetchFailures: make([]fetchFailure, 0)}
			stderr := cmd.ErrOrStderr()

			ctx, cancel := jobCtx(cmd, flags)
			defer cancel()
			db, err := openHuntStoreIfPresent(ctx)
			if err != nil {
				return err
			}
			if db == nil {
				fmt.Fprintf(stderr, "no local history yet at %s; nothing to reconcile\n", huntDBPath())
				return emitResult(cmd, flags, out, make([]map[string]any, 0), "")
			}
			defer db.Close()
			c, err := flags.newClient()
			if err != nil {
				return err
			}

			pending, err := listHuntJobs(ctx, db, huntJobFilter{NotStatuses: terminalStatusList, Since: since, Limit: limit})
			if err != nil {
				return err
			}
			for _, j := range pending {
				out.Summary.Checked++
				fresh, _, ferr := fetchJob(ctx, c, j.ID)
				if ferr != nil && httpStatusOf(ferr) == http.StatusNotFound {
					if err := markJobGone(ctx, db, j.ID); err != nil {
						warnf(stderr, "%v", err)
					}
					out.Summary.Finished++
					out.Refreshed = append(out.Refreshed, reconcileEntry{JobID: j.ID, URL: j.Query, Before: firstNonEmpty(j.Status, "unknown"), After: "NotFound", Error: "job is no longer known to HuntAPI"})
					continue
				}
				if ferr != nil {
					out.FetchFailures = append(out.FetchFailures, fetchFailure{URL: j.Query, Error: j.ID + ": " + apiErrorText(ferr)})
					continue
				}
				fresh.Query = firstNonEmpty(fresh.Query, j.Query)
				fresh.CanonicalURL = firstNonEmpty(fresh.CanonicalURL, j.CanonicalURL)
				if err := upsertHuntJob(ctx, db, fresh); err != nil {
					warnf(stderr, "%v", err)
				}
				if isTerminalStatus(fresh.Status) {
					out.Summary.Finished++
				} else {
					out.Summary.StillRunning++
				}
				out.Refreshed = append(out.Refreshed, reconcileEntry{JobID: j.ID, URL: j.Query, Before: firstNonEmpty(j.Status, "unknown"), After: fresh.Status, Title: fresh.Title, Error: fresh.Error})
			}

			if flagSave != "" {
				// Unsaved is filtered in SQL before the limit, so older unsaved jobs are
				// reached once the newest ones have local files.
				done, err := listHuntJobs(ctx, db, huntJobFilter{Statuses: []string{"CompletedJob"}, Unsaved: true, Since: since, Limit: limit})
				if err != nil {
					return err
				}
				for _, j := range done {
					if j.LocalPath != "" || j.ResponseURL == "" || !canDialMediaHost() {
						continue
					}
					saved, serr := saveJobFile(ctx, j, flagSave)
					entry := reconcileEntry{JobID: j.ID, URL: j.Query, Before: j.Status, After: j.Status, Title: j.Title}
					if serr != nil {
						entry.Error = serr.Error()
					} else {
						j.LocalPath, j.SHA256, j.Bytes = saved.Path, saved.SHA256, saved.Bytes
						entry.LocalPath = saved.Path
						out.Summary.Saved++
						if err := upsertHuntJob(ctx, db, j); err != nil {
							warnf(stderr, "%v", err)
						}
					}
					out.Saved = append(out.Saved, entry)
				}
			}

			if flagRetryFailed && maxCredits > 0 {
				failed, err := listHuntJobs(ctx, db, huntJobFilter{Statuses: []string{"Error"}, Since: since, Limit: limit})
				if err != nil {
					return err
				}
				budget := maxCredits
				if u, uErr := fetchUsage(ctx, c, db); uErr == nil {
					if u.Remaining < budget {
						budget = u.Remaining
					}
				} else {
					warnf(stderr, "could not read the credit balance (%s); relying on --max-credits", apiErrorText(uErr))
				}
				seen := map[string]bool{}
				attempts := int64(0) // counted before each submit, so an ambiguous failure never overspends
				for _, j := range failed {
					if attempts >= budget {
						break
					}
					key := j.Endpoint + " " + j.CanonicalURL
					if j.Query == "" || seen[key] {
						continue
					}
					seen[key] = true
					opts := downloadOptionsFromArgs(j)
					if _, ok, _ := findReusableJob(ctx, db, j.CanonicalURL, j.Endpoint, opts.key()); ok {
						continue
					}
					attempts++
					id, serr := submitDownload(ctx, c, j.Query, opts)
					entry := reconcileEntry{JobID: j.ID, URL: j.Query, Before: j.Status}
					if serr != nil {
						entry.Error = apiErrorText(serr)
						out.Retried = append(out.Retried, entry)
						if isOutOfCredits(serr) {
							break
						}
						if isAPIRefusal(serr) {
							attempts-- // refused outright: no credit spent
						}
						continue
					}
					entry.NewJobID, entry.After = id, "Queued"
					out.Summary.Retried++
					out.Summary.CreditsSpent++
					args, _ := jsonMarshalString(opts.body(j.Query))
					if err := upsertHuntJob(ctx, db, huntJob{ID: id, Endpoint: opts.kind(), Query: j.Query, CanonicalURL: j.CanonicalURL, ArgsJSON: args, Status: "Queued", SubmittedAt: nowUTC()}); err != nil {
						warnf(stderr, "%v", err)
					}
					out.Retried = append(out.Retried, entry)
				}
			}

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(stderr, "%d checked: %d finished, %d still running, %d saved, %d retried (%d credits)\n",
					out.Summary.Checked, out.Summary.Finished, out.Summary.StillRunning, out.Summary.Saved, out.Summary.Retried, out.Summary.CreditsSpent)
			}
			rows := make([]map[string]any, 0)
			for _, group := range [][]reconcileEntry{out.Refreshed, out.Saved, out.Retried} {
				for _, e := range group {
					rows = append(rows, toRow(e, "job_id", "before", "after", "title", "local_path", "new_job_id", "error"))
				}
			}
			for _, f := range out.FetchFailures {
				rows = append(rows, map[string]any{"job_id": "", "before": "", "after": "poll_failed", "title": f.URL, "local_path": "", "new_job_id": "", "error": f.Error})
			}
			if err := emitResult(cmd, flags, out, rows, "nothing to reconcile"); err != nil {
				return err
			}
			// The report is printed first; the exit code then tells scripts
			// that some requested work failed and can be retried.
			if failed, first := reconcileFailures(out); failed > 0 {
				return apiErr(fmt.Errorf("%d reconcile step(s) failed; first error: %s", failed, first))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only jobs submitted in this window: 2d, 12h or a date")
	cmd.Flags().StringVar(&flagSave, "save", "", "Download finished jobs that have no local file yet into this directory")
	cmd.Flags().BoolVar(&flagRetryFailed, "retry-failed", false, "Resubmit jobs that ended in Error (needs --max-credits)")
	cmd.Flags().StringVar(&flagMaxCredits, "max-credits", "", "Spend at most this many credits on retries")
	cmd.Flags().IntVar(&flagLimit, "limit", 100, "Look at most at this many jobs per group")
	return cmd
}

// reconcileFailures counts poll failures, failed saves and refused retries.
func reconcileFailures(out reconcileOutput) (int, string) {
	n, first := 0, ""
	note := func(msg string) {
		n++
		if first == "" {
			first = strings.TrimSpace(msg)
		}
	}
	for _, f := range out.FetchFailures {
		note(f.Error)
	}
	for _, group := range [][]reconcileEntry{out.Saved, out.Retried} {
		for _, e := range group {
			if e.Error != "" {
				note(e.JobID + ": " + e.Error)
			}
		}
	}
	return n, first
}

// downloadOptionsFromArgs rebuilds submit options from a recorded job.
func downloadOptionsFromArgs(j huntJob) downloadOptions {
	o := downloadOptions{Audio: j.Endpoint == "audio"}
	a := map[string]any(j.Args)
	if a == nil {
		return o
	}
	o.DownloadType = jsonString(a, "download_type")
	o.MaxDuration = jsonFloat(a, "max_duration")
	if o.Audio {
		o.Quality, o.Format = jsonString(a, "audio_quality"), jsonString(a, "audio_format")
	} else {
		o.Quality, o.Format = jsonString(a, "video_quality"), jsonString(a, "video_format")
	}
	return o
}
