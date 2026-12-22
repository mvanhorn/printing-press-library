// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

// pp:data-source local

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"

	"github.com/spf13/cobra"
)

// `queue add` appends planned generations to a local queue file and
// `queue handoff` hands the pending ones to the user's browser. Generation
// needs a single-use reCAPTCHA token only Flow's own page can mint, so this
// CLI never submits: handoff prints (or opens) the project page and the
// prompts in submit order, then marks the items handed_off and records one
// handoff_events row per item, which `pace` counts as submits.

// Measured lockout thresholds: more than 8 submits in 120 s trips Flow's
// "unusual activity" refusal for about 20 minutes.
const (
	handoffMaxSubmits    = 8
	handoffWindowSeconds = 120
	handoffDailyImages   = 90
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		queueCmd, _, err := root.Find([]string{"queue"})
		if err != nil || queueCmd == nil || queueCmd == root {
			return
		}
		addNovelCommandIfAbsent(queueCmd, newFlowQueueAddCmd(flags))
		addNovelCommandIfAbsent(queueCmd, newFlowQueueHandoffCmd(flags))
	})
}

// queueAddInput is one item as given on flags or a JSONL stdin line.
type queueAddInput struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Model       string `json:"model"`
	DurationSec int    `json:"duration_s"`
	Count       int    `json:"count"`
	Prompt      string `json:"prompt"`
}

type queueAddView struct {
	File      string      `json:"file"`
	ProjectID string      `json:"project_id,omitempty"`
	Created   bool        `json:"created"`
	Added     []QueueItem `json:"added"`
	Total     int         `json:"total_items"`
	Revision  int         `json:"revision"`
	DryRun    bool        `json:"dry_run,omitempty"`
	Success   bool        `json:"success,omitempty"`
}

// queueAddLoadOrNew reads path, or returns an empty queue when it is missing.
func queueAddLoadOrNew(path string) (*QueueFile, bool, error) {
	q, err := loadQueueFile(path)
	if err == nil {
		return q, false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return &QueueFile{Version: queueFileVersion, Items: []QueueItem{}}, true, nil
	}
	return nil, false, err
}

// validateQueueInput normalizes one item and reports what is wrong with it.
func validateQueueInput(in queueAddInput) (queueAddInput, error) {
	in.ID = strings.TrimSpace(in.ID)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	in.Model = strings.TrimSpace(in.Model)
	in.Prompt = strings.TrimSpace(in.Prompt)
	if in.Prompt == "" {
		return in, fmt.Errorf("prompt is empty")
	}
	if in.Kind != "image" && in.Kind != "video" {
		return in, fmt.Errorf("kind must be image or video, got %q", in.Kind)
	}
	if in.Model == "" {
		return in, fmt.Errorf("model is required (a variant key or family name from 'models list')")
	}
	if in.DurationSec < 0 {
		return in, fmt.Errorf("duration must not be negative")
	}
	if in.Count == 0 {
		in.Count = 1
	}
	if in.Count < 0 {
		return in, fmt.Errorf("count must be at least 1")
	}
	if strings.ContainsAny(in.ID, ", \t") {
		return in, fmt.Errorf("item id %q must not contain commas or spaces", in.ID)
	}
	return in, nil
}

// appendQueueItems validates and adds items, assigning item-NNN ids to the
// ones without an id. Nothing is added when any item is invalid.
func appendQueueItems(q *QueueFile, inputs []queueAddInput) ([]QueueItem, error) {
	used := map[string]bool{}
	for _, it := range q.Items {
		used[it.ID] = true
	}
	next := 1
	nextID := func() string {
		for {
			id := fmt.Sprintf("item-%03d", next)
			next++
			if !used[id] {
				return id
			}
		}
	}
	added := make([]QueueItem, 0, len(inputs))
	for i, raw := range inputs {
		in, err := validateQueueInput(raw)
		if err != nil {
			if len(inputs) > 1 {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			return nil, err
		}
		if in.ID == "" {
			in.ID = nextID()
		} else if used[in.ID] {
			return nil, fmt.Errorf("item id %q already exists in the queue", in.ID)
		}
		used[in.ID] = true
		added = append(added, QueueItem{
			ID: in.ID, Kind: in.Kind, Model: in.Model, DurationSec: in.DurationSec,
			Count: in.Count, Prompt: in.Prompt, Status: QueuePending, WorkflowIDs: []string{},
		})
	}
	q.Items = append(q.Items, added...)
	return added, nil
}

func readQueueJSONL(r io.Reader) ([]queueAddInput, error) {
	var out []queueAddInput
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		var in queueAddInput
		dec := json.NewDecoder(strings.NewReader(text))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return nil, fmt.Errorf("stdin line %d is not a queue item object {\"id\",\"kind\",\"model\",\"duration_s\",\"count\",\"prompt\"}: %v", line, err)
		}
		out = append(out, in)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading stdin: %w", err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--stdin gave no items")
	}
	return out, nil
}

func newFlowQueueAddCmd(flags *rootFlags) *cobra.Command {
	var file, kind, model, prompt, id, project string
	var duration, count int
	var fromStdin bool
	cmd := &cobra.Command{
		Use:   "add [file]",
		Short: "Append planned generations to a local queue file (created if missing)",
		Long: `Append one planned generation (flags) or many (--stdin, JSON Lines) to a
queue file. The file is created when missing; items get ids item-001, item-002,
... unless --id or an "id" field names them. Duplicate ids and empty prompts are
rejected. Prices are not checked here: run 'queue estimate' on the file.

stdin lines look like:
  {"id":"shot-1","kind":"video","model":"veo_3_1_t2v_lite","duration_s":8,"count":1,"prompt":"..."}`,
		Example: strings.Trim(`
  flow-pp-cli queue add --file shots.json --kind video --model veo_3_1_t2v_lite --duration 8 --prompt "Slow dolly over a foggy harbor at dawn"
  flow-pp-cli queue add shots.json --kind video --model macaron_cookie_t2v_6s --duration 6 --prompt "Gulls circling a lighthouse"
  flow-pp-cli queue add shots.json --kind image --model BELUGA --count 4 --prompt "Product shot of a ceramic mug on linen"
  cat shots.jsonl | flow-pp-cli queue add --file shots.json --stdin --project 3f2a9c1e-5b7d-4e8f-a012-6c4d8e9f0b21`, "\n"),
		// No mcp:local-write: these write user-visible files at a path the
		// caller picks (and handoff can open a browser), so MCP hosts must
		// prompt and the read-only MCP mode must not expose them.
		Annotations: map[string]string{
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue add")
			}
			path, err := novelQueuePath(args, file)
			if err != nil {
				return usageErr(err)
			}
			var inputs []queueAddInput
			if fromStdin {
				if prompt != "" || id != "" {
					return usageErr(fmt.Errorf("--stdin reads items from JSON Lines; do not combine it with --prompt or --id"))
				}
				inputs, err = readQueueJSONL(cmd.InOrStdin())
				if err != nil {
					return usageErr(err)
				}
				// Flags fill fields a line leaves out.
				for i := range inputs {
					if inputs[i].Kind == "" {
						inputs[i].Kind = kind
					}
					if inputs[i].Model == "" {
						inputs[i].Model = model
					}
					if inputs[i].DurationSec == 0 {
						inputs[i].DurationSec = duration
					}
					if inputs[i].Count == 0 {
						inputs[i].Count = count
					}
				}
			} else {
				if prompt == "" && kind == "" && model == "" && dryRunOK(flags) {
					return writeDryRun(cmd.OutOrStdout(), flags, "queue add")
				}
				inputs = []queueAddInput{{ID: id, Kind: kind, Model: model, DurationSec: duration, Count: count, Prompt: prompt}}
			}
			if project != "" && !flowrpc.IsUUID(project) {
				return usageErr(fmt.Errorf("--project %q is not a Flow project id (expected a UUID)", project))
			}
			if dryRunOK(flags) {
				return queueAddApply(cmd, flags, path, project, inputs)
			}
			return withQueueLock(path, func() error {
				return queueAddApply(cmd, flags, path, project, inputs)
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Queue file (default "+DefaultQueueFile+"; a positional path works too)")
	cmd.Flags().StringVar(&kind, "kind", "", "image or video")
	cmd.Flags().StringVar(&model, "model", "", "Model variant key or family name (see 'models list')")
	cmd.Flags().IntVar(&duration, "duration", 0, "Video length in seconds")
	cmd.Flags().StringVar(&prompt, "prompt", "", "Prompt text")
	cmd.Flags().StringVar(&id, "id", "", "Item id (default: next item-NNN)")
	cmd.Flags().IntVar(&count, "count", 1, "Outputs requested for this item")
	cmd.Flags().StringVar(&project, "project", "", "Flow project id (UUID) the queue is for")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read items from stdin as JSON Lines")
	return cmd
}

// queueAddApply loads (or starts) the queue, appends the items and saves
// it; the caller holds the queue lock unless this is a dry run.
func queueAddApply(cmd *cobra.Command, flags *rootFlags, path, project string, inputs []queueAddInput) error {
	q, created, err := queueAddLoadOrNew(path)
	if err != nil {
		return usageErr(err)
	}
	if project != "" {
		if q.ProjectID != "" && q.ProjectID != project {
			return usageErr(fmt.Errorf("queue file %s belongs to project %s; --project %s differs", path, q.ProjectID, project))
		}
		q.ProjectID = project
	}
	added, err := appendQueueItems(q, inputs)
	if err != nil {
		_ = cmd.Usage()
		return usageErr(err)
	}
	view := queueAddView{File: path, ProjectID: q.ProjectID, Created: created, Added: added, Total: len(q.Items), Revision: q.Revision}
	if dryRunOK(flags) {
		view.DryRun, view.Success = true, true
		if !wantsHumanTable(cmd.OutOrStdout(), flags) {
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "dry-run: would add %d item(s) to %s (no changes made)\n", len(added), sanitizeTerm(path))
		printQueueItemLines(cmd.OutOrStdout(), added)
		return nil
	}
	if err := saveQueueFile(path, q); err != nil {
		return fmt.Errorf("writing queue file %s: %w", path, err)
	}
	view.Revision = q.Revision
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	verb := "Added"
	if created {
		verb = "Created " + path + "; added"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s %d item(s); %s now has %d item(s)\n", sanitizeTerm(verb), len(added), sanitizeTerm(path), len(q.Items))
	printQueueItemLines(cmd.OutOrStdout(), added)
	return nil
}

func printQueueItemLines(w io.Writer, items []QueueItem) {
	for _, it := range items {
		fmt.Fprintf(w, "  %s  %s  %s  %s\n", sanitizeTerm(it.ID), sanitizeTerm(it.Kind), sanitizeTerm(it.Model), sanitizeTerm(truncate(it.Prompt, 70)))
	}
}

type handoffItem struct {
	Order       int    `json:"order"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Model       string `json:"model"`
	DurationSec int    `json:"duration_s,omitempty"`
	Count       int    `json:"count"`
	Prompt      string `json:"prompt"`
}

type handoffPacing struct {
	MaxSubmits    int    `json:"max_submits"`
	WindowSeconds int    `json:"window_s"`
	MinGapSeconds int    `json:"min_gap_s"`
	MinMinutes    int    `json:"min_minutes"`
	ImageOutputs  int    `json:"image_outputs"`
	Note          string `json:"note"`
}

type handoffView struct {
	File            string        `json:"file"`
	ProjectID       string        `json:"project_id,omitempty"`
	URL             string        `json:"url"`
	Opened          bool          `json:"opened"`
	Submits         int           `json:"submits"`
	Items           []handoffItem `json:"items"`
	Pacing          handoffPacing `json:"pacing"`
	MarkedHandedOff int           `json:"marked_handed_off"`
	HandedOffAt     string        `json:"handed_off_at,omitempty"`
	DryRun          bool          `json:"dry_run,omitempty"`
	Success         bool          `json:"success,omitempty"`
	Note            string        `json:"note,omitempty"`
	// Warnings names items whose model does not resolve to one priced
	// variant in the cached catalog (the same check as queue estimate).
	Warnings    []string `json:"warnings,omitempty"`
	CatalogNote string   `json:"catalog_note,omitempty"`
}

func flowProjectURL(projectID string) string {
	if !flowrpc.IsUUID(projectID) {
		return flowrpc.Origin + "/"
	}
	return flowrpc.Origin + "/project/" + projectID
}

// selectHandoffItems returns the indexes to hand off: the named ids in the
// order given, or every pending item in file order.
func selectHandoffItems(q *QueueFile, ids []string) ([]int, error) {
	if len(ids) == 0 {
		var out []int
		for i, it := range q.Items {
			if it.Status == QueuePending {
				out = append(out, i)
			}
		}
		return out, nil
	}
	pos := map[string]int{}
	for i, it := range q.Items {
		pos[it.ID] = i
	}
	seen := map[string]bool{}
	var out []int
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		i, ok := pos[id]
		if !ok {
			return nil, fmt.Errorf("--items names %q, which is not in the queue", id)
		}
		if q.Items[i].Status == QueueProduced {
			return nil, fmt.Errorf("item %q already produced media; it is not handed off again", id)
		}
		out = append(out, i)
	}
	return out, nil
}

func handoffPlan(q *QueueFile, idx []int) ([]handoffItem, handoffPacing) {
	items := make([]handoffItem, 0, len(idx))
	images := 0
	for n, i := range idx {
		it := q.Items[i]
		items = append(items, handoffItem{Order: n + 1, ID: it.ID, Kind: it.Kind, Model: it.Model, DurationSec: it.DurationSec, Count: it.Count, Prompt: it.Prompt})
		if it.Kind == "image" {
			images += it.Count
		}
	}
	gap := handoffWindowSeconds / handoffMaxSubmits
	p := handoffPacing{MaxSubmits: handoffMaxSubmits, WindowSeconds: handoffWindowSeconds, MinGapSeconds: gap, ImageOutputs: images}
	if len(items) > 1 {
		p.MinMinutes = ((len(items)-1)*gap + 59) / 60
	}
	p.Note = fmt.Sprintf("Do not exceed %d submits in %d s: leave at least %d s between submits. Flow's 'unusual activity' refusal lasts about 20 minutes.", handoffMaxSubmits, handoffWindowSeconds, gap)
	if images > handoffDailyImages {
		p.Note += fmt.Sprintf(" These items ask for %d images; about %d images a day trips the lockout, so split them across days.", images, handoffDailyImages)
	}
	return items, p
}

func newFlowQueueHandoffCmd(flags *rootFlags) *cobra.Command {
	var file, itemList string
	var open bool
	var strict bool
	cmd := &cobra.Command{
		Use:   "handoff [file]",
		Short: "Hand pending queue items to Flow in your browser, in submit order",
		Long: `Generation needs Flow's own page (a single-use reCAPTCHA token), so this
command does not submit anything. It prints the project page URL and the
pending items' prompts in submit order with a pacing note (at most 8 submits
in 120 s), marks those items handed_off in the queue file, and records the
handoff locally so 'pace' can count it. --open also launches the default
browser at the project. --dry-run shows the same plan and changes nothing.
After generating, run 'queue collect' to attach the results.

Before printing, each item is checked against the cached model catalog (the
same check as 'queue estimate'): an unknown model, an ambiguous variant or a
duration the model does not offer gets a warning. --strict refuses the
handoff instead. Without a cached catalog the check is skipped with a note.`,
		Example: strings.Trim(`
  flow-pp-cli queue handoff --file shots.json
  flow-pp-cli queue handoff shots.json --items item-001,item-002 --open
  flow-pp-cli queue handoff --file shots.json --dry-run --json
  flow-pp-cli queue handoff shots.json --strict`, "\n"),
		// No mcp:local-write: these write user-visible files at a path the
		// caller picks (and handoff can open a browser), so MCP hosts must
		// prompt and the read-only MCP mode must not expose them.
		Annotations: map[string]string{
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue handoff")
			}
			path, err := novelQueuePath(args, file)
			if err != nil {
				return usageErr(err)
			}
			if open && !dryRunOK(flags) && (cliutil.IsAnyHarness() || cliutil.IsMCPChildEnv()) {
				// Under a harness or the MCP server, never launch a browser.
				return writeHarnessRefusal(cmd.OutOrStdout(), flags, "launch browser for queue "+path)
			}
			if dryRunOK(flags) {
				return queueHandoffApply(cmd, flags, path, itemList, open, strict)
			}
			return withQueueLock(path, func() error {
				return queueHandoffApply(cmd, flags, path, itemList, open, strict)
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Queue file (default "+DefaultQueueFile+"; a positional path works too)")
	cmd.Flags().StringVar(&itemList, "items", "", "Comma-separated item ids to hand off (default: every pending item)")
	cmd.Flags().BoolVar(&open, "open", false, "Also open the project page in the default browser")
	cmd.Flags().BoolVar(&strict, "strict", false, "Refuse the handoff when any item fails the catalog check")
	return cmd
}

// queueHandoffApply plans the handoff and, unless this is a dry run, marks
// the items and records the events; the caller holds the queue lock.
func queueHandoffApply(cmd *cobra.Command, flags *rootFlags, path, itemList string, open, strict bool) error {
	q, err := loadQueueFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue handoff (queue file "+path+" not found)")
			}
			return usageErr(fmt.Errorf("queue file %s not found; create it with 'flow-pp-cli queue add --file %s ...'", path, path))
		}
		return usageErr(err)
	}
	var ids []string
	if itemList != "" {
		ids = strings.Split(itemList, ",")
	}
	idx, err := selectHandoffItems(q, ids)
	if err != nil {
		return usageErr(err)
	}
	items, pacing := handoffPlan(q, idx)
	view := handoffView{File: path, ProjectID: q.ProjectID, URL: flowProjectURL(q.ProjectID), Submits: len(items), Items: items, Pacing: pacing}
	if q.ProjectID == "" {
		view.Note = "queue has no project id (set one with 'queue add --project'); open the project in Flow yourself"
	}
	if len(items) == 0 {
		view.Note = strings.TrimSpace("nothing pending in " + path + "; " + view.Note)
		view.DryRun, view.Success = flags.dryRun, flags.dryRun
		return printHandoff(cmd, flags, view)
	}
	view.Warnings, view.CatalogNote = checkHandoffItems(cmd.Context(), q, idx, path)
	if strict && len(view.Warnings) > 0 {
		return usageErr(fmt.Errorf("queue handoff --strict: %d item(s) fail the catalog check, nothing was handed off:\n  %s", len(view.Warnings), strings.Join(view.Warnings, "\n  ")))
	}
	if dryRunOK(flags) {
		view.DryRun, view.Success = true, true
		return printHandoff(cmd, flags, view)
	}
	if open {
		if err := flowOpenBrowser(view.URL); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not open the browser (%v); open %s yourself\n", err, view.URL)
		} else {
			view.Opened = true
		}
	}
	now := time.Now().UTC()
	at := now.Format(time.RFC3339Nano)
	for _, i := range idx {
		q.Items[i].Status = QueueHandedOff
		q.Items[i].HandedOffAt = now.Format(time.RFC3339)
	}
	if err := saveQueueFile(path, q); err != nil {
		return fmt.Errorf("writing queue file %s: %w", path, err)
	}
	view.MarkedHandedOff = len(idx)
	view.HandedOffAt = now.Format(time.RFC3339)
	if err := recordHandoffEvents(q, idx, at); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: handoff not recorded in the local store (%v); 'pace' will not count these submits\n", err)
	}
	return printHandoff(cmd, flags, view)
}

// recordHandoffEvents writes one handoff_events row per item; `pace` counts
// them as submits. With FLOW_NO_LOCAL_DATA=1 nothing is written.
func recordHandoffEvents(q *QueueFile, idx []int, at string) error {
	if cliutil.IsVerifyEnv() || localDataDisabled() {
		return nil
	}
	return withFlowStore(func(s *store.Store) error {
		return saveHandoffEvents(s, q, idx, at)
	})
}

func saveHandoffEvents(s *store.Store, q *QueueFile, idx []int, at string) error {
	for _, i := range idx {
		it := q.Items[i]
		b, err := json.Marshal(map[string]any{
			"item_id": it.ID, "project_id": q.ProjectID, "kind": it.Kind,
			"model": it.Model, "count": it.Count, "at": at,
		})
		if err != nil {
			return err
		}
		if err := kvPut(s, handoffEventType, at+"|"+it.ID, b); err != nil {
			return err
		}
	}
	return nil
}

func printHandoff(cmd *cobra.Command, flags *rootFlags, view handoffView) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	w := cmd.OutOrStdout()
	for _, warn := range view.Warnings {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", sanitizeTerm(warn))
	}
	if view.CatalogNote != "" {
		fmt.Fprintf(cmd.ErrOrStderr(), "note: %s\n", sanitizeTerm(view.CatalogNote))
	}
	if view.DryRun {
		fmt.Fprintln(w, "dry-run: nothing marked or recorded")
	}
	fmt.Fprintf(w, "Open: %s\n", view.URL)
	if view.Note != "" {
		fmt.Fprintln(w, sanitizeTerm(view.Note))
	}
	if len(view.Items) == 0 {
		return nil
	}
	fmt.Fprintf(w, "\nSubmit in this order (%d submits):\n", view.Submits)
	for _, it := range view.Items {
		dur := ""
		if it.DurationSec > 0 {
			dur = " " + strconv.Itoa(it.DurationSec) + "s"
		}
		fmt.Fprintf(w, "\n%d. [%s] %s %s%s x%d\n   %s\n", it.Order, sanitizeTerm(it.ID), sanitizeTerm(it.Kind), sanitizeTerm(it.Model), dur, it.Count, sanitizeTerm(it.Prompt))
	}
	fmt.Fprintf(w, "\nPacing: %s\n", view.Pacing.Note)
	if view.MarkedHandedOff > 0 {
		fmt.Fprintf(w, "Marked %d item(s) handed_off in %s. After generating, run: flow-pp-cli queue collect %s\n", view.MarkedHandedOff, sanitizeTerm(view.File), sanitizeTerm(view.File))
	}
	return nil
}

// flowOpenBrowser launches the OS default browser without waiting for it.
func flowOpenBrowser(u string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", u) // #nosec G204 -- u is flowProjectURL: the fixed Flow origin plus a UUID-validated project id
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u) // #nosec G204 -- u is flowProjectURL (fixed Flow origin + UUID-validated id)
	default:
		c = exec.Command("xdg-open", u) // #nosec G204 -- u is flowProjectURL (fixed Flow origin + UUID-validated id)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// checkHandoffItems runs queue estimate's model check on the items about to
// be handed off, against the cached catalog (handoff stays local). It
// returns one warning per item that does not resolve to a single offered
// variant, or a note when no catalog is cached.
func checkHandoffItems(ctx context.Context, q *QueueFile, idx []int, path string) (warnings []string, note string) {
	skipped := "model check skipped: no cached model catalog; run 'flow-pp-cli queue estimate " + path + "' (it caches the catalog and prices the queue)"
	s, _, exists, err := localStore(ctx)
	if err != nil || !exists {
		return nil, skipped
	}
	defer s.Close()
	snap, ok := loadCatalogSnapshot(s)
	if !ok {
		return nil, skipped
	}
	cat := newPriceCatalog(snap.Models)
	for _, i := range idx {
		it := q.Items[i]
		problem := ""
		if strings.TrimSpace(it.Model) == "" {
			problem = "item has no model"
		} else if r := cat.resolveVariant(it.Model, it.DurationSec, "max"); r.Status != resResolved {
			problem = r.Note
		}
		if problem != "" {
			warnings = append(warnings, fmt.Sprintf("%s: %s; run 'flow-pp-cli queue estimate %s'", it.ID, problem, path))
		}
	}
	return warnings, ""
}
