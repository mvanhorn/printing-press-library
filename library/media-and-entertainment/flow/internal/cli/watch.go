// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: wait on every in-flight generation at once.
// pp:data-source live

package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// defaultWatchWait bounds a watch when root --timeout was not given.
const defaultWatchWait = 15 * time.Minute

type watchItem struct {
	ID          string `json:"id"`
	WorkflowID  string `json:"workflow_id"`
	ProjectID   string `json:"project_id,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Model       string `json:"model,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
	StatusStart string `json:"status_start"`
	Status      string `json:"status"`
	InFlightFor string `json:"in_flight_for,omitempty"`
	Stale       bool   `json:"stale"`
	LastError   string `json:"last_error,omitempty"`
}

type watchTransition struct {
	At         string `json:"at"`
	WorkflowID string `json:"workflow_id"`
	From       string `json:"from"`
	To         string `json:"to"`
}

type watchFailure struct {
	WorkflowID string `json:"workflow_id"`
	Round      int    `json:"round"`
	Error      string `json:"error"`
}

type watchReport struct {
	StartedAt     string            `json:"started_at"`
	EndedAt       string            `json:"ended_at"`
	Ended         string            `json:"ended"`
	Rounds        int               `json:"rounds"`
	InFlightStart int               `json:"in_flight_at_start"`
	StillInFlight int               `json:"still_in_flight"`
	Done          int               `json:"done"`
	Failed        int               `json:"failed"`
	Stale         int               `json:"stale"`
	Items         []watchItem       `json:"items"`
	Transitions   []watchTransition `json:"transitions"`
	PollFailures  []watchFailure    `json:"poll_failures"`
	Note          string            `json:"note,omitempty"`
}

// watchOutcome classifies a polled status: in_flight keeps polling, done
// and failed are terminal.
func watchOutcome(status string) string {
	switch statusClass(status) {
	case "in_flight", "unknown":
		return "in_flight"
	case "done":
		return "done"
	}
	return "failed"
}

// polledStatus is the status a successful as29s poll moves an item to. An
// image (Kind image or an image URL) with no status is finished: image
// records never carry one. Otherwise an empty status keeps the last one.
func polledStatus(m flowrpc.Media, last string) string {
	if m.Status != "" {
		return m.Status
	}
	if m.Kind == "image" || m.ImageURL != "" {
		return "done"
	}
	return last
}

// markStale flags items still in flight longer than stale.
func markStale(items []watchItem, now time.Time, stale time.Duration) {
	for i := range items {
		it := &items[i]
		t, ok := parseFlowTime(it.CreatedAt)
		if !ok {
			continue
		}
		age := now.Sub(t)
		if watchOutcome(it.Status) == "in_flight" {
			it.InFlightFor = humanDuration(age)
			it.Stale = stale > 0 && age > stale
		} else {
			it.Stale = false
		}
	}
}

// summarizeWatch fills the counters from the items.
func summarizeWatch(r *watchReport) {
	r.StillInFlight, r.Done, r.Failed, r.Stale = 0, 0, 0, 0
	for _, it := range r.Items {
		switch watchOutcome(it.Status) {
		case "in_flight":
			r.StillInFlight++
		case "done":
			r.Done++
		default:
			r.Failed++
		}
		if it.Stale {
			r.Stale++
		}
	}
}

// pollError says whether a status poll error means the generation record
// is gone (terminal "missing") or the whole watch must stop (auth).
func pollError(err error) (missing, fatal bool) {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 404:
			return true, false
		case 401, 403:
			return false, true
		}
	}
	return false, false
}

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {
	var flagStale string
	var flagInterval string
	var flagProject string
	var flagQueue string
	var flagMaxItems int

	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Wait on every running generation at once and see which finish, fail, or stay in flight longer than --stale (flagged as stuck).",
		Long: strings.Trim(`
Wait on every running generation at once and see which finish, fail, or stay
in flight longer than --stale (flagged as stuck).

The in-flight set is every media record the local store last saw as
submitted or running (optionally one --project), plus the workflow ids of a
--queue file. Each round polls every item's status (as29s), prints status
changes as they happen, and drops finished items. Items in flight longer than
--stale are flagged as stuck. The watch ends when nothing is in flight or when
the root --timeout runs out (15m when --timeout is not given). With nothing in
flight it exits 0 at once with an empty result.

Use this command to wait on generations that are still running and see which
finish, fail, or stall. Do NOT use it to attach finished media to queue items;
use 'queue collect' instead. Do NOT use it to audit charges; use 'reconcile'
instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli watch --stale 30m --timeout 20m --agent
  flow-pp-cli watch --project 4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f --interval 15s
  flow-pp-cli watch --queue shots.json --json --select done,failed,stale,items`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("watch takes no arguments (got %q); use --project or --queue", strings.Join(args, " ")))
			}
			stale, err := cliDuration("--stale", flagStale)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			interval, err := cliDuration("--interval", flagInterval)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			if interval < 2*time.Second {
				interval = 2 * time.Second
			}
			if flagMaxItems <= 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--max-items must be positive"))
			}
			wait := defaultWatchWait
			if flags.timeoutExplicit && flags.timeout > 0 {
				wait = flags.timeout
			}
			start := time.Now().UTC()
			report := watchReport{StartedAt: start.Format(time.RFC3339), Items: make([]watchItem, 0), Transitions: make([]watchTransition, 0), PollFailures: make([]watchFailure, 0)}

			items, note, err := watchInFlightSet(cmd, flagProject, flagQueue, flagMaxItems)
			if err != nil {
				return err
			}
			report.Items = items
			report.InFlightStart = len(items)
			if len(items) == 0 {
				report.Ended = "nothing_in_flight"
				report.EndedAt = report.StartedAt
				report.Note = firstNonEmpty(note, "nothing is in flight in the local store; run `flow-pp-cli sync` or `flow-pp-cli media list <project-id>` to refresh statuses")
				return printWatch(cmd, flags, report)
			}
			if note != "" {
				report.Note = note
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			c.NoCache = true
			ctx, cancel := context.WithTimeout(cmd.Context(), wait)
			defer cancel()
			human := wantsHumanTable(cmd.OutOrStdout(), flags)
			if human {
				fmt.Fprintf(cmd.OutOrStdout(), "Watching %d generation(s); polling every %s for up to %s.\n", len(items), interval, humanDuration(wait))
			}
			sleep := interval
			for {
				report.Rounds++
				throttled := false
				for i := range report.Items {
					it := &report.Items[i]
					if watchOutcome(it.Status) != "in_flight" {
						continue
					}
					var m flowrpc.Media
					err := flowRPC(ctx, c, "as29s", map[string]string{"workflow_id": it.WorkflowID}, &m)
					now := time.Now().UTC()
					next := it.Status
					switch {
					case err == nil:
						next = polledStatus(m, it.Status)
						if it.CreatedAt == "" {
							it.CreatedAt = m.CreatedAt
						}
						if it.Model == "" {
							it.Model = m.Model
						}
						it.LastError = ""
					default:
						missing, fatal := pollError(err)
						if fatal {
							return classifyAPIError(cmd.OutOrStdout(), err, flags)
						}
						if ctx.Err() != nil {
							break
						}
						if missing {
							next = "missing"
						} else {
							it.LastError = err.Error()
							report.PollFailures = append(report.PollFailures, watchFailure{WorkflowID: it.WorkflowID, Round: report.Rounds, Error: err.Error()})
							if isRateLimited(err) {
								throttled = true
							}
						}
					}
					if next != it.Status {
						tr := watchTransition{At: now.Format(time.RFC3339), WorkflowID: it.WorkflowID, From: it.Status, To: next}
						report.Transitions = append(report.Transitions, tr)
						if human {
							fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s -> %s\n", now.Local().Format("15:04:05"), sanitizeTerm(it.WorkflowID), sanitizeTerm(displayStatus(tr.From)), sanitizeTerm(tr.To))
						}
						it.Status = next
					}
				}
				markStale(report.Items, time.Now().UTC(), stale)
				summarizeWatch(&report)
				if report.StillInFlight == 0 {
					report.Ended = "all_terminal"
					break
				}
				if cliutil.IsDogfoodEnv() {
					report.Ended = "one_round_under_dogfood"
					break
				}
				if throttled {
					sleep = minDuration(sleep*2, 2*time.Minute)
				} else {
					sleep = interval
				}
				if dl, ok := ctx.Deadline(); ok && time.Until(dl) < sleep {
					report.Ended = "timeout"
					break
				}
				select {
				case <-ctx.Done():
					report.Ended = "timeout"
				case <-time.After(sleep):
				}
				if report.Ended != "" {
					break
				}
			}
			markStale(report.Items, time.Now().UTC(), stale)
			summarizeWatch(&report)
			report.EndedAt = time.Now().UTC().Format(time.RFC3339)
			if len(report.PollFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d status poll(s) failed; those items keep their last known status\n", len(report.PollFailures))
			}
			return printWatch(cmd, flags, report)
		},
	}
	cmd.Flags().StringVar(&flagStale, "stale", "30m", "Flag items still in flight longer than this as stuck")
	cmd.Flags().StringVar(&flagInterval, "interval", "10s", "Time between poll rounds (minimum 2s; doubles while Flow throttles)")
	cmd.Flags().StringVar(&flagProject, "project", "", "Only watch generations of this project id")
	cmd.Flags().StringVar(&flagQueue, "queue", "", "Also watch the workflow ids recorded in this queue file")
	cmd.Flags().IntVar(&flagMaxItems, "max-items", 50, "Most generations to poll per round (each is one status call)")
	return cmd
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func displayStatus(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// watchInFlightSet builds the starting set from the local store and an
// optional queue file, capped at max.
func watchInFlightSet(cmd *cobra.Command, project, queuePath string, max int) ([]watchItem, string, error) {
	items := make([]watchItem, 0)
	seen := map[string]bool{}
	var notes []string
	s, path, exists, err := localStore(cmd.Context())
	if err != nil {
		return nil, "", err
	}
	if s != nil {
		defer s.Close()
		media, err := loadLocalMedia(s, mediaFilter{ProjectID: project, Statuses: []string{"submitted", "running"}})
		if err != nil {
			return nil, "", fmt.Errorf("reading in-flight media from %s: %w", path, err)
		}
		for _, m := range media {
			key := mediaKey(m)
			if seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, watchItem{ID: m.ID, WorkflowID: key, ProjectID: m.ProjectID, Kind: m.Kind, Model: m.Model,
				Prompt: shortText(mediaPrompt(m), 80), CreatedAt: m.CreatedAt, StatusStart: m.Status, Status: m.Status})
		}
	} else if !exists && queuePath == "" {
		noLocalMirrorHint(cmd.ErrOrStderr(), path, "run: flow-pp-cli sync (or media list <project-id>) to record generation statuses")
		notes = append(notes, "no local store yet")
	}
	if queuePath != "" {
		q, err := readQueueForCommand(cmd, queuePath)
		if err != nil {
			return nil, "", err
		}
		for _, it := range q.Items {
			for _, w := range it.WorkflowIDs {
				if seen[w] {
					continue
				}
				seen[w] = true
				items = append(items, watchItem{ID: w, WorkflowID: w, ProjectID: q.ProjectID, Kind: it.Kind, Model: it.Model,
					Prompt: shortText(it.Prompt, 80), StatusStart: "", Status: ""})
			}
		}
	}
	if len(items) > max {
		notes = append(notes, fmt.Sprintf("%d generations in flight; watching the first %d (raise --max-items to watch more)", len(items), max))
		items = items[:max]
	}
	return items, strings.Join(notes, "; "), nil
}

func printWatch(cmd *cobra.Command, flags *rootFlags, r watchReport) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), r, flags)
	}
	w := cmd.OutOrStdout()
	if len(r.Items) == 0 {
		fmt.Fprintf(w, "Nothing to watch: %s\n", sanitizeTerm(r.Note))
		return nil
	}
	fmt.Fprintf(w, "\nEnded (%s) after %d round(s): %d done, %d failed, %d still in flight, %d stale\n", r.Ended, r.Rounds, r.Done, r.Failed, r.StillInFlight, r.Stale)
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "WORKFLOW\tSTATUS\tIN FLIGHT\tSTALE\tPROMPT")
	for _, it := range r.Items {
		stale := ""
		if it.Stale {
			stale = "STUCK"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", sanitizeTerm(it.WorkflowID), sanitizeTerm(displayStatus(it.Status)), it.InFlightFor, stale, sanitizeTerm(it.Prompt))
	}
	_ = tw.Flush()
	if r.Note != "" {
		fmt.Fprintf(w, "note: %s\n", sanitizeTerm(r.Note))
	}
	return nil
}
