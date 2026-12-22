// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

// pp:data-source live

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"

	"github.com/spf13/cobra"
)

// The generated `sync` mirrors projects only: Flow's media listing (Zzl0ze)
// is scoped to one project, which the generated sync cannot fan out over.
// This hook keeps the generated RunE and, after it succeeds, reads each
// stored project's media listing live and stores each listing once: the
// listing call skips the transport's OnResult recorder and this hook writes
// the items (typed media table, status history) and the listing time to the
// store --db names.

const defaultSyncMaxProjects = 50

type mediaSyncFailure struct {
	ProjectID string `json:"project_id"`
	Error     string `json:"error"`
}

type mediaSyncReport struct {
	Projects      int                `json:"projects"`
	Listed        int                `json:"listed"`
	Media         int                `json:"media"`
	Errored       int                `json:"errored"`
	CapHit        bool               `json:"cap_hit,omitempty"`
	FetchFailures []mediaSyncFailure `json:"fetch_failures"`
	DurationMS    int64              `json:"duration_ms"`
	firstErr      error
	// storeErr is the first local store write that failed; sync then exits
	// non-zero with it.
	storeErr error
}

// saveProjectListing stores one project's listed media and its listing
// time, returning how many media rows were saved before any error (a
// variable so a test can make the store fail).
var saveProjectListing = func(pid string, items []flowrpc.Media, now time.Time) (int, error) {
	saved := 0
	err := withFlowStore(func(s *store.Store) error {
		for _, m := range items {
			if m.ProjectID == "" {
				m.ProjectID = pid
			}
			if err := saveMedia(s, m, now); err != nil {
				return err
			}
			saved++
		}
		return saveMediaListing(s, pid, now)
	})
	return saved, err
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		var syncCmd *cobra.Command
		for _, c := range root.Commands() {
			if c.Name() == "sync" {
				syncCmd = c
				break
			}
		}
		if syncCmd == nil || syncCmd.RunE == nil || syncCmd.Flags().Lookup("media") != nil {
			return
		}
		wrapSyncWithMedia(syncCmd, flags)
	})
}

func wrapSyncWithMedia(syncCmd *cobra.Command, flags *rootFlags) {
	orig := syncCmd.RunE
	var withMedia bool
	var maxProjects int
	syncCmd.Flags().BoolVar(&withMedia, "media", true, "After projects, read each stored project's media listing live into the media table (--media=false to skip)")
	syncCmd.Flags().IntVar(&maxProjects, "max-projects", defaultSyncMaxProjects, "Most recent projects whose media listing is read (1 under live dogfood)")
	syncCmd.Example += `

  # Projects only, no per-project media listing
  flow-pp-cli sync --media=false

  # Media of the 10 most recent projects
  flow-pp-cli sync --max-projects 10`
	syncCmd.RunE = func(cmd *cobra.Command, args []string) error {
		// Live reads recorded during this sync (projects and media listings)
		// go to the database --db names, not only the default store; that
		// holds for a projects-only sync (--media=false) too.
		dbPath, _ := cmd.Flags().GetString("db")
		setFlowRecorderDBPath(dbPath)
		defer setFlowRecorderDBPath("")
		if dryRunOK(flags) || !withMedia || cliutil.IsVerifyEnv() {
			return orig(cmd, args)
		}
		if maxProjects < 1 {
			return usageErr(fmt.Errorf("--max-projects must be at least 1 (use --media=false to skip media)"))
		}
		if cliutil.IsDogfoodEnv() {
			maxProjects = 1
		}
		machine := wantsMachineOutput(flags)
		var captured *bytes.Buffer
		realOut := cmd.OutOrStdout()
		if machine {
			// Keep stdout one JSON document: the projects summary gets a
			// "media" member instead of a second object after it.
			captured = &bytes.Buffer{}
			cmd.SetOut(captured)
		}
		err := orig(cmd, args)
		if machine {
			cmd.SetOut(realOut)
		}
		if err != nil {
			if captured != nil {
				_, _ = realOut.Write(captured.Bytes())
			}
			return err
		}
		events := realOut
		if machine {
			events = cmd.ErrOrStderr()
		}
		report, mErr := syncProjectMedia(cmd.Context(), flags, dbPath, maxProjects, events)
		if captured != nil {
			_, _ = realOut.Write(mergeMediaReport(captured.Bytes(), report, flags))
		}
		if mErr != nil {
			return mErr
		}
		if report.storeErr != nil {
			// Same exit as the generated sync's store-integrity failures: the
			// listings were read but the mirror is incomplete.
			return fmt.Errorf("media sync stopped: saving to the local store failed after %d media from %d project(s): %w", report.Media, report.Listed, report.storeErr)
		}
		if report.firstErr != nil && isRunStoppingError(report.firstErr) {
			// Signed out or throttled stops the run even after some projects
			// were listed: the exit code says why, so a script re-authenticates
			// or waits instead of trusting a partial mirror.
			return classifyAPIErrorOnly(fmt.Errorf("media listing stopped after %d of %d projects: %w", report.Listed, report.Projects, report.firstErr))
		}
		if report.Errored > 0 && report.Errored == report.Projects {
			// Keep the first failure's type so the exit code says why
			// (signed out, throttled) instead of a generic API error.
			if report.firstErr != nil {
				return classifyAPIErrorOnly(fmt.Errorf("media listing failed for all %d projects: %w", report.Errored, report.firstErr))
			}
			return apiErr(fmt.Errorf("media listing failed for all %d projects", report.Errored))
		}
		return nil
	}
}

// syncProjectMedia lists media for up to max stored projects, newest first.
func syncProjectMedia(ctx context.Context, flags *rootFlags, dbPath string, max int, events io.Writer) (mediaSyncReport, error) {
	started := time.Now()
	report := mediaSyncReport{FetchFailures: make([]mediaSyncFailure, 0)}
	if dbPath == "" {
		dbPath = defaultDBPath("flow-pp-cli")
	}
	ids, total, err := storedProjectIDs(ctx, dbPath, max)
	if err != nil {
		return report, err
	}
	report.Projects = len(ids)
	report.CapHit = total > len(ids)
	if !humanFriendly {
		fmt.Fprintf(events, `{"event":"sync_start","resource":"media","projects":%d}`+"\n", len(ids))
	}
	if report.CapHit {
		fmt.Fprintln(events, syncWarningJSON("media", "", 0, "max_projects_cap_hit",
			fmt.Sprintf("read media for %d of %d stored projects; raise --max-projects to cover the rest", len(ids), total)))
	}
	if len(ids) == 0 {
		report.DurationMS = time.Since(started).Milliseconds()
		emitMediaSyncComplete(events, report)
		return report, nil
	}
	c, err := flags.newClient()
	if err != nil {
		return report, err
	}
	c.NoCache = true
	// Each listing is stored once, below, in the recorder's store (which the
	// sync wrapper pointed at --db); the call itself skips the recorder.
	listCtx := flowrpc.WithoutResultHook(ctx)
	for _, pid := range ids {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		items, err := listProjectMedia(listCtx, c, pid)
		if err != nil {
			if report.firstErr == nil {
				report.firstErr = err
			}
			report.Errored++
			report.FetchFailures = append(report.FetchFailures, mediaSyncFailure{ProjectID: pid, Error: flowFirstLine(err.Error())})
			fmt.Fprintln(events, syncErrorJSON("media", pid, err))
			if isRunStoppingError(err) {
				// Signed out or throttled: every further call fails the same
				// way, and this error decides the exit code.
				report.firstErr = err
				for _, rest := range ids[report.Listed+report.Errored:] {
					report.Errored++
					report.FetchFailures = append(report.FetchFailures, mediaSyncFailure{ProjectID: rest, Error: "not attempted: " + flowFirstLine(err.Error())})
				}
				break
			}
			continue
		}
		// Media count as synced only once saved.
		saved, err := saveProjectListing(pid, items, time.Now().UTC())
		report.Media += saved
		if err != nil {
			err = fmt.Errorf("saving the media listing to the local store: %w", err)
			report.storeErr = err
			if report.firstErr == nil {
				report.firstErr = err
			}
			report.Errored++
			report.FetchFailures = append(report.FetchFailures, mediaSyncFailure{ProjectID: pid, Error: flowFirstLine(err.Error())})
			fmt.Fprintln(events, syncErrorJSON("media", pid, err))
			// A store that cannot be written fails every later save too:
			// stop instead of spending more live reads.
			for _, rest := range ids[report.Listed+report.Errored:] {
				report.Errored++
				report.FetchFailures = append(report.FetchFailures, mediaSyncFailure{ProjectID: rest, Error: "not attempted: " + flowFirstLine(err.Error())})
			}
			break
		}
		report.Listed++
		if !humanFriendly {
			fmt.Fprintf(events, `{"event":"sync_progress","resource":"media","parent":%q,"fetched":%d}`+"\n", pid, len(items))
		}
	}
	report.DurationMS = time.Since(started).Milliseconds()
	if report.Errored > 0 {
		fmt.Fprintf(os.Stderr, "warning: media listing failed for %d of %d projects; %d media counted from the remaining %d\n", report.Errored, report.Projects, report.Media, report.Listed)
	}
	emitMediaSyncComplete(events, report)
	return report, nil
}

func emitMediaSyncComplete(w io.Writer, r mediaSyncReport) {
	if humanFriendly {
		fmt.Fprintf(os.Stderr, "  media: %d items across %d projects (%d errored)\n", r.Media, r.Listed, r.Errored)
		return
	}
	fmt.Fprintf(w, `{"event":"sync_complete","resource":"media","projects":%d,"listed":%d,"total":%d,"errored":%d,"duration_ms":%d}`+"\n",
		r.Projects, r.Listed, r.Media, r.Errored, r.DurationMS)
}

func listProjectMedia(ctx context.Context, c *client.Client, projectID string) ([]flowrpc.Media, error) {
	var items []flowrpc.Media
	err := flowRPC(ctx, c, "Zzl0ze", map[string]string{"project_id": projectID}, &items)
	return items, err
}

// storedProjectIDs returns up to max project ids, newest first, and how
// many the store holds.
func storedProjectIDs(ctx context.Context, dbPath string, max int) ([]string, int, error) {
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return []string{}, 0, nil
	}
	s, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, 0, fmt.Errorf("opening local database: %w", err)
	}
	defer s.Close()
	var total int
	if err := s.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting stored projects: %w", err)
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT id FROM projects ORDER BY COALESCE(created_at, '') DESC, id LIMIT ?`, max)
	if err != nil {
		return nil, 0, fmt.Errorf("reading stored projects: %w", err)
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		if flowrpc.IsUUID(id) {
			ids = append(ids, id)
		}
	}
	return ids, total, rows.Err()
}

// mergeMediaReport adds the media report to the projects summary the
// generated sync printed. Anything that is not a plain JSON object, or a
// --select projection, is left untouched.
func mergeMediaReport(out []byte, r mediaSyncReport, flags *rootFlags) []byte {
	if flags != nil && (flags.selectFields != "" || flags.csv || flags.quiet) {
		return out
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(bytes.TrimSpace(out), &obj) != nil || obj == nil {
		return out
	}
	rb, err := json.Marshal(r)
	if err != nil {
		return out
	}
	target := obj
	var inner map[string]json.RawMessage
	if res, ok := obj["results"]; ok && json.Unmarshal(res, &inner) == nil && inner != nil {
		target = inner
	}
	target["media"] = rb
	if inner != nil {
		b, err := json.Marshal(inner)
		if err != nil {
			return out
		}
		obj["results"] = b
	}
	merged, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return out
	}
	if flags != nil && (flags.compact || flags.agent) {
		if compactOut, err := json.Marshal(obj); err == nil {
			merged = compactOut
		}
	}
	return append(merged, '\n')
}
