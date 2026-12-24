// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil"
)

const freshCursorKey = "fresh_seen_max"

type freshReport struct {
	Latest    int        `json:"latest"`
	SeenMax   int        `json:"seen_max"`
	New       []comicRec `json:"new"`
	Marked    bool       `json:"marked_seen"`
	Truncated bool       `json:"truncated,omitempty"`
	Note      string     `json:"note,omitempty"`
}

func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	var markSeen bool
	var exitCode bool
	var maxNew int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "fresh",
		Short: "Show only comics you have not seen yet, filling gaps when several came out; --exit-code returns 2 when nothing is new.",
		Long: strings.Trim(`
Compare the live current comic with a seen cursor stored in the local
archive and list every comic newer than it, oldest first (comic 404 is
skipped). With no cursor yet, only the current comic is reported. Add
--mark-seen to advance the cursor so the next run reports only newer comics.
New comics are also stored in the local archive.

Use this command in cron/bot loops to get only comics not yet seen.
Do NOT use it to just show the current comic; use 'comics latest' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli fresh --agent
  xkcd-pp-cli fresh --mark-seen --exit-code --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live", "pp:preview-happy-path": "true", "pp:happy-args": "--max=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "check for unseen xkcd comics")
			}
			if maxNew <= 0 {
				return usageErr(fmt.Errorf("--max must be at least 1"))
			}
			if localDataDisabled() {
				return usageErr(fmt.Errorf("fresh stores new comics and its seen cursor locally; unset %s to use it", noLocalDataEnvVar))
			}
			if markSeen && flags.deliverSpec != "" && flags.deliverSpec != "stdout" {
				// --deliver sends output after the command returns, so the cursor
				// could advance for output that never arrived.
				return usageErr(fmt.Errorf("--mark-seen cannot be combined with --deliver %s; deliver without --mark-seen, then advance the cursor with a separate fresh --mark-seen run", flags.deliverSpec))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			latest, ok, err := fetchComic(ctx, c, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !ok {
				return apiErr(fmt.Errorf("xkcd.com did not return a current comic"))
			}
			path := xkcdDBPath(dbPath)
			var report freshReport
			// One lock spans reading the cursor, choosing comics, printing and
			// saving the cursor, so overlapping runs never report the same
			// comics or move the cursor backward.
			// The lock file sits beside the store, so its directory must exist
			// before the lock is taken (e.g. --db /new/dir/data.db).
			if err := ensureParentDir(path); err != nil {
				return fmt.Errorf("creating archive directory: %w", err)
			}
			lockErr := cliutil.WithFileLock(path+".fresh.lock", func() error {
				db, err := openXkcdStore(ctx, path)
				if err != nil {
					return err
				}
				defer func() { _ = db.Close() }()
				seenMax := latest.Num - 1
				if v, found, err := metaGet(ctx, db, freshCursorKey); err != nil {
					return err
				} else if found {
					if n, convErr := strconv.Atoi(v); convErr == nil {
						seenMax = n
					}
				}
				report = freshReport{Latest: latest.Num, SeenMax: seenMax, New: make([]comicRec, 0)}
				start := seenMax + 1
				end := latest.Num
				if end-start+1 > maxNew {
					// Show the oldest unseen comics first so --mark-seen never
					// skips anything; the next run picks up where this one stopped.
					end = start + maxNew - 1
					report.Truncated = true
					report.Note = fmt.Sprintf("more than %d comics are new; showing the oldest %d unseen (run again or raise --max to see more)", maxNew, maxNew)
				}
				for n := start; n <= end; n++ {
					if n == xkcdMissingComic || n <= 0 {
						continue
					}
					if n == latest.Num {
						report.New = append(report.New, latest)
						continue
					}
					rec, found, err := fetchComic(ctx, c, n)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					if found {
						report.New = append(report.New, rec)
					}
				}
				if err := upsertComics(ctx, db, report.New); err != nil {
					return err
				}
				report.Marked = markSeen && end > seenMax
				if len(report.New) == 0 && report.Note == "" {
					report.Note = fmt.Sprintf("nothing new since #%d", seenMax)
				}
				var printErr error
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					printErr = printJSONFiltered(cmd.OutOrStdout(), report, flags)
				} else if len(report.New) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "Nothing new since #%d.\n", seenMax)
				} else {
					for _, r := range report.New {
						fmt.Fprintf(cmd.OutOrStdout(), "#%d  %s  (%s)  %s\n", r.Num, r.Title, r.Date, r.URL)
					}
					if report.Note != "" {
						fmt.Fprintln(cmd.OutOrStdout(), report.Note)
					}
				}
				if printErr != nil {
					return printErr
				}
				// The cursor moves only after the output was written, and only forward.
				if report.Marked {
					if err := metaSet(ctx, db, freshCursorKey, strconv.Itoa(end)); err != nil {
						return fmt.Errorf("saving seen cursor: %w", err)
					}
				}
				return nil
			})
			if lockErr != nil {
				return lockErr
			}
			if exitCode && len(report.New) == 0 {
				return &cliError{code: 2, err: fmt.Errorf("no new comics since #%d", report.SeenMax)}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&markSeen, "mark-seen", false, "Advance the seen cursor to the newest comic shown after reporting")
	cmd.Flags().BoolVar(&exitCode, "exit-code", false, "Exit with code 2 when nothing is new (for scripts)")
	cmd.Flags().IntVar(&maxNew, "max", 10, "Maximum new comics to report in one run")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
