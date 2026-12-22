// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: attach the media Flow produced to handed-off queue items.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// collectOptions tunes matchQueueMedia.
type collectOptions struct {
	Now    time.Time
	Window time.Duration // model/time fallback: media created within this long after handed_off_at
	Grace  time.Duration // an item with nothing after this long is marked missing
}

// promptSkew tolerates clock skew between the handoff record and Flow's
// created_at for prompt matches.
const promptSkew = 10 * time.Minute

type collectItem struct {
	ID           string `json:"id"`
	StatusBefore string `json:"status_before"`
	Status       string `json:"status"`
	// Outcome: produced, partial, matched_not_done, missing or waiting.
	Outcome     string   `json:"outcome"`
	Wanted      int      `json:"wanted"`
	Matched     int      `json:"matched"`
	Added       []string `json:"workflow_ids_added"`
	MatchMethod string   `json:"match_method,omitempty"`
	// MatchedNotDone lists generations that match this item but are not a
	// finished result (failed, still running, or trashed); they are not
	// attached and do not make the item produced.
	MatchedNotDone []collectNotDone `json:"matched_not_done"`
	Note           string           `json:"note,omitempty"`
}

type collectNotDone struct {
	WorkflowID string `json:"workflow_id"`
	Status     string `json:"status"`
}

// collectableMedia reports a generation that can be attached as a result:
// finished (a done video, or an image record, which has no status) and
// not in the trash. Otherwise it returns the status to report.
func collectableMedia(m flowrpc.Media) (bool, string) {
	if isArchived(m) {
		return false, "trashed"
	}
	if mediaFinished(m) {
		return true, ""
	}
	return false, displayStatus(m.Status)
}

type collectMedia struct {
	ID         string `json:"id"`
	WorkflowID string `json:"workflow_id,omitempty"`
	Kind       string `json:"kind"`
	Model      string `json:"model,omitempty"`
	Status     string `json:"status,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
}

type queueCollectReport struct {
	File           string         `json:"file"`
	ProjectID      string         `json:"project_id,omitempty"`
	ScannedMedia   int            `json:"scanned_media"`
	Changed        bool           `json:"changed"`
	Saved          bool           `json:"saved"`
	Revision       int            `json:"revision"`
	Produced       int            `json:"produced"`
	MatchedNotDone int            `json:"matched_not_done"`
	Missing        int            `json:"missing"`
	Waiting        int            `json:"waiting"`
	Pending        int            `json:"pending_not_handed_off"`
	Items          []collectItem  `json:"items"`
	UnmatchedMedia []collectMedia `json:"unmatched_media"`
	Note           string         `json:"note,omitempty"`
}

func mediaCreated(m flowrpc.Media) (time.Time, bool) { return parseFlowTime(m.CreatedAt) }

// modelMatches reports whether a record's model key fits a queue item's
// model: every word of the item's model (a variant key, family key or
// display name) appears in the record's variant key, so veo_3_1_lite fits
// veo_3_1_t2v_lite and macaron_cookie fits macaron_cookie_t2v_8s.
func modelMatches(itemModel, mediaModel string) bool {
	want, have := modelTokens(itemModel), modelTokens(mediaModel)
	if len(want) == 0 || len(have) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, t := range have {
		set[t] = true
	}
	for _, t := range want {
		if !set[t] {
			return false
		}
	}
	return true
}

func modelTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

// matchQueueMedia attaches media to handed-off items in q (mutating it) and
// returns the per-item results plus media nothing claimed. Prompt equality
// is tried first, then same model (or, for images, same kind) inside the
// window after handed_off_at.
func matchQueueMedia(q *QueueFile, media []flowrpc.Media, opts collectOptions) ([]collectItem, []flowrpc.Media) {
	attached := map[string]bool{}
	for _, it := range q.Items {
		for _, w := range it.WorkflowIDs {
			attached[w] = true
		}
	}
	sorted := make([]flowrpc.Media, 0, len(media))
	for _, m := range media {
		if !attached[mediaKey(m)] && !attached[m.ID] {
			sorted = append(sorted, m)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt < sorted[j].CreatedAt })
	claimed := make([]bool, len(sorted))

	type state struct {
		idx     int
		hOff    time.Time
		hasHOff bool
		need    int
		added   []string
		notDone []collectNotDone
		methods map[string]bool
	}
	// related marks media that match an item but are not attachable
	// (failed, running, trashed): never listed as unmatched.
	related := make([]bool, len(sorted))
	var states []*state
	for i, it := range q.Items {
		if it.Status != QueueHandedOff && !(it.Status == QueueProduced && len(it.WorkflowIDs) < it.Count) {
			continue
		}
		st := &state{idx: i, need: it.Count - len(it.WorkflowIDs), methods: map[string]bool{}}
		st.hOff, st.hasHOff = parseFlowTime(it.HandedOffAt)
		states = append(states, st)
	}
	kindOK := func(it QueueItem, m flowrpc.Media) bool {
		return it.Kind == "" || m.Kind == "" || strings.EqualFold(it.Kind, m.Kind)
	}
	// promptMatch: same prompt text, not an older generation of it.
	promptMatch := func(st *state, it QueueItem, m flowrpc.Media) bool {
		want := normalizePrompt(it.Prompt)
		if want == "" || !kindOK(it, m) || normalizePrompt(mediaPrompt(m)) != want {
			return false
		}
		if t, ok := mediaCreated(m); ok && st.hasHOff && t.Before(st.hOff.Add(-promptSkew)) {
			return false // an older generation of the same prompt
		}
		return true
	}
	// timeMatch: same model (or, for images, kind) inside the window after
	// handed_off_at; returns the method name or "".
	timeMatch := func(st *state, it QueueItem, m flowrpc.Media) string {
		if !st.hasHOff || !kindOK(it, m) {
			return ""
		}
		t, ok := mediaCreated(m)
		if !ok || t.Before(st.hOff.Add(-2*time.Minute)) || t.After(st.hOff.Add(opts.Window)) {
			return ""
		}
		switch {
		case modelMatches(it.Model, m.Model):
			return "model_time"
		case m.Model == "" && m.Kind == "image" && strings.EqualFold(it.Kind, "image"):
			return "kind_time"
		}
		return ""
	}
	finished := make([]bool, len(sorted))
	for j, m := range sorted {
		finished[j], _ = collectableMedia(m)
	}
	// Pass 1: prompt text, finished results only.
	for _, st := range states {
		it := q.Items[st.idx]
		for j, m := range sorted {
			if st.need == 0 {
				break
			}
			if claimed[j] || !finished[j] || !promptMatch(st, it, m) {
				continue
			}
			claimed[j] = true
			st.need--
			st.added = append(st.added, mediaKey(m))
			st.methods["prompt"] = true
		}
	}
	// Pass 2: model (or image kind) + time window, finished results only,
	// earliest handoff first.
	sort.SliceStable(states, func(i, j int) bool { return states[i].hOff.Before(states[j].hOff) })
	for _, st := range states {
		it := q.Items[st.idx]
		for j, m := range sorted {
			if st.need == 0 {
				break
			}
			if claimed[j] || !finished[j] {
				continue
			}
			method := timeMatch(st, it, m)
			if method == "" {
				continue
			}
			claimed[j] = true
			st.need--
			st.added = append(st.added, mediaKey(m))
			st.methods[method] = true
		}
	}
	// Pass 3: matches that are not a finished result (failed, running,
	// trashed). They never use up an output and are never attached. A
	// record is reported (in matched_not_done) by at most one item, and
	// only by an item that still lacks outputs; prompt matches go first so
	// a satisfied item's time match cannot take another item's record.
	// Every matched record (related) is kept out of unmatched media.
	reported := make([]bool, len(sorted))
	notDonePass := func(match func(st *state, it QueueItem, m flowrpc.Media) string) {
		for _, st := range states {
			it := q.Items[st.idx]
			for j, m := range sorted {
				if claimed[j] || finished[j] || reported[j] {
					continue
				}
				method := match(st, it, m)
				if method == "" {
					continue
				}
				related[j] = true
				if st.need == 0 {
					continue
				}
				_, status := collectableMedia(m)
				st.notDone = append(st.notDone, collectNotDone{WorkflowID: mediaKey(m), Status: status})
				st.methods[method] = true
				reported[j] = true
			}
		}
	}
	notDonePass(func(st *state, it QueueItem, m flowrpc.Media) string {
		if promptMatch(st, it, m) {
			return "prompt"
		}
		return ""
	})
	notDonePass(timeMatch)
	sort.SliceStable(states, func(i, j int) bool { return states[i].idx < states[j].idx })
	results := make([]collectItem, 0, len(states))
	nowStr := opts.Now.UTC().Format(time.RFC3339)
	for _, st := range states {
		it := &q.Items[st.idx]
		r := collectItem{ID: it.ID, StatusBefore: it.Status, Wanted: it.Count, Added: make([]string, 0), MatchedNotDone: make([]collectNotDone, 0)}
		r.Added = append(r.Added, st.added...)
		r.MatchedNotDone = append(r.MatchedNotDone, st.notDone...)
		it.WorkflowIDs = append(it.WorkflowIDs, st.added...)
		r.Matched = len(it.WorkflowIDs)
		methods := make([]string, 0, len(st.methods))
		for k := range st.methods {
			methods = append(methods, k)
		}
		sort.Strings(methods)
		r.MatchMethod = strings.Join(methods, "+")
		notDoneNote := ""
		if len(st.notDone) > 0 {
			statuses := make([]string, 0, len(st.notDone))
			for _, nd := range st.notDone {
				statuses = append(statuses, nd.WorkflowID+" "+nd.Status)
			}
			notDoneNote = fmt.Sprintf("%d matching generation(s) not done (%s); not attached", len(st.notDone), strings.Join(statuses, ", "))
		}
		switch {
		case len(it.WorkflowIDs) > 0:
			it.Status = QueueProduced
			r.Outcome = QueueProduced
			if len(st.added) > 0 {
				it.CollectedAt = nowStr
			}
			if r.Matched < it.Count {
				r.Outcome = "partial"
				r.Note = fmt.Sprintf("%d of %d outputs found", r.Matched, it.Count)
			}
			if notDoneNote != "" {
				r.Note = strings.TrimPrefix(r.Note+"; "+notDoneNote, "; ")
			}
		case len(st.notDone) > 0:
			r.Outcome = "matched_not_done"
			r.Note = notDoneNote + "; run collect again once they finish, or hand the item off again if they failed"
		case st.hasHOff && opts.Now.Sub(st.hOff) > opts.Grace:
			it.Status = QueueMissing
			it.CollectedAt = nowStr
			r.Outcome = QueueMissing
			r.Note = fmt.Sprintf("nothing produced %s after handoff; retry it with queue handoff", humanDuration(opts.Now.Sub(st.hOff)))
		case st.hasHOff:
			r.Outcome = "waiting"
			r.Note = fmt.Sprintf("handed off %s ago; still within the %s grace period", humanDuration(opts.Now.Sub(st.hOff)), humanDuration(opts.Grace))
		default:
			r.Outcome = "waiting"
			r.Note = "no handed_off_at time recorded and no prompt match; left as handed_off"
		}
		r.Status = it.Status
		results = append(results, r)
	}
	// Unmatched media created around or after the earliest handoff.
	var earliest time.Time
	for _, st := range states {
		if st.hasHOff && (earliest.IsZero() || st.hOff.Before(earliest)) {
			earliest = st.hOff
		}
	}
	unmatched := make([]flowrpc.Media, 0)
	for j, m := range sorted {
		if claimed[j] || related[j] {
			continue
		}
		if !earliest.IsZero() {
			if t, ok := mediaCreated(m); !ok || t.Before(earliest.Add(-promptSkew)) {
				continue
			}
		}
		unmatched = append(unmatched, m)
	}
	return results, unmatched
}

func newNovelQueueCollectCmd(flags *rootFlags) *cobra.Command {
	var flagFile string
	var flagProject string
	var flagWindow string
	var flagGrace string

	cmd := &cobra.Command{
		Use:   "collect [file]",
		Short: "After submitting a queue in the browser, attach each produced clip to its queue item and list items that never produced anything.",
		Long: strings.Trim(`
After submitting a queue in the browser, attach each produced clip to its
queue item and list items that never produced anything.

Reads the live media listing (Zzl0ze) of the queue's project and matches it to
items in state handed_off: first by prompt text, then by model (or, for images,
kind) within --window after the item's handed_off_at. Matched workflow ids are
written back to the queue file and the item becomes produced; an item with no
match older than --grace becomes missing. Media nothing claimed is listed as
unmatched_media. The queue file is saved only when something changed, and
--dry-run writes nothing. Pending items (not handed off yet) are left alone
and need no network call.

Use this command after handing off a queue, to attach the media Flow produced
to each queue item and see which items never produced anything. Do NOT use it
to wait for generations still running; use 'watch' instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli queue collect shots.json --agent
  flow-pp-cli queue collect shots.json --window 45m --grace 2h
  flow-pp-cli queue collect --file flow-queue.json --json --select produced,missing,unmatched_media`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "false",
			"pp:data-source": "live",
			"pp:happy-args":  "file=testdata/dogfood-fixtures/queue-sample.json",
			// Live dogfood runs collect for real in a throwaway dir: it only
			// reads Flow (media listing) and writes the local queue file.
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue collect")
			}
			path, err := novelQueuePath(args, flagFile)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			window, err := cliDuration("--window", flagWindow)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			grace, err := cliDuration("--grace", flagGrace)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			if flagProject != "" && !flowrpc.IsUUID(flagProject) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--project %q is not a Flow project id (expected a UUID)", flagProject))
			}
			if _, statErr := os.Stat(path); statErr != nil {
				_, err := readQueueForCommand(cmd, path)
				return err
			}
			return queueCollectApply(cmd, flags, path, flagProject, window, grace)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "Queue file to collect (alternative to the positional; default flow-queue.json)")
	cmd.Flags().StringVar(&flagProject, "project", "", "Project id to list, overriding the queue file's project_id")
	cmd.Flags().StringVar(&flagWindow, "window", "30m", "Model/time fallback: accept media created up to this long after handed_off_at")
	cmd.Flags().StringVar(&flagGrace, "grace", "1h", "Mark an item missing when nothing matched this long after handoff")
	return cmd
}

// queueCollectApply lists the project's media live without holding the
// queue lock (a slow or throttled listing must not block `queue add` or
// `queue handoff`), then takes the lock, re-reads the queue, matches and
// saves it when something changed. saveQueueFile still refuses when the
// file's revision moved since that locked read.
func queueCollectApply(cmd *cobra.Command, flags *rootFlags, path, flagProject string, window, grace time.Duration) error {
	q, err := readQueueForCommand(cmd, path)
	if err != nil {
		return err
	}
	project := q.ProjectID
	if flagProject != "" {
		project = flagProject
	}
	report := queueCollectReport{File: path, ProjectID: project, Revision: q.Revision, Items: make([]collectItem, 0), UnmatchedMedia: make([]collectMedia, 0)}
	if collectableItems(q, &report) == 0 {
		report.Note = "no handed-off items to collect; run `flow-pp-cli queue handoff` first"
		return printCollect(cmd, flags, report)
	}
	if project == "" {
		_ = cmd.Usage()
		return usageErr(fmt.Errorf("queue file %s has no project_id; pass --project <project-id>", path))
	}
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	var media []flowrpc.Media
	if err := flowRPC(cmd.Context(), c, "Zzl0ze", map[string]string{"project_id": project}, &media); err != nil {
		return classifyAPIError(cmd.OutOrStdout(), err, flags)
	}
	err = withQueueLock(path, func() error {
		q, err := readQueueForCommand(cmd, path)
		if err != nil {
			return err
		}
		if flagProject == "" && q.ProjectID != project {
			return fmt.Errorf("queue file %s changed project while its media was listed; nothing was saved, run the command again", path)
		}
		report = queueCollectReport{File: path, ProjectID: project, Revision: q.Revision, Items: make([]collectItem, 0), UnmatchedMedia: make([]collectMedia, 0)}
		collectableItems(q, &report)
		report.ScannedMedia = len(media)
		before, _ := jsonFingerprint(q)
		results, unmatched := matchQueueMedia(q, media, collectOptions{Now: time.Now().UTC(), Window: window, Grace: grace})
		after, _ := jsonFingerprint(q)
		report.Items = results
		for _, m := range unmatched {
			report.UnmatchedMedia = append(report.UnmatchedMedia, collectMedia{
				ID: m.ID, WorkflowID: m.WorkflowID, Kind: m.Kind, Model: m.Model, Status: m.Status,
				CreatedAt: m.CreatedAt, Prompt: shortText(mediaPrompt(m), 120),
			})
		}
		for _, r := range results {
			switch r.Outcome {
			case QueueProduced, "partial":
				report.Produced++
			case "matched_not_done":
				report.MatchedNotDone++
			case QueueMissing:
				report.Missing++
			default:
				report.Waiting++
			}
		}
		report.Changed = before != after
		if report.Changed {
			if err := saveQueueFile(path, q); err != nil {
				return fmt.Errorf("saving %s: %w", path, err)
			}
			report.Saved = true
			report.Revision = q.Revision
		}
		return nil
	})
	if err != nil {
		return err
	}
	return printCollect(cmd, flags, report)
}

// collectableItems counts pending items into report and returns how many
// items collect can still attach media to.
func collectableItems(q *QueueFile, report *queueCollectReport) int {
	collectable := 0
	for _, it := range q.Items {
		switch {
		case it.Status == QueuePending:
			report.Pending++
		case it.Status == QueueHandedOff || (it.Status == QueueProduced && len(it.WorkflowIDs) < it.Count):
			collectable++
		}
	}
	return collectable
}

// cliDuration parses a duration flag (30m, 2h, 1d).
func cliDuration(name, v string) (time.Duration, error) {
	d, err := parseLooseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s %q: use a duration like 30m, 2h or 1d", name, v)
	}
	return d, nil
}

func printCollect(cmd *cobra.Command, flags *rootFlags, r queueCollectReport) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), r, flags)
	}
	w := cmd.OutOrStdout()
	if r.Note != "" {
		fmt.Fprintf(w, "%s: %s (%d pending)\n", sanitizeTerm(r.File), sanitizeTerm(r.Note), r.Pending)
		return nil
	}
	fmt.Fprintf(w, "%s: %d produced, %d matched but not done, %d missing, %d still waiting; scanned %d media in project %s\n", sanitizeTerm(r.File), r.Produced, r.MatchedNotDone, r.Missing, r.Waiting, r.ScannedMedia, sanitizeTerm(r.ProjectID))
	if len(r.Items) > 0 {
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "ITEM\tBEFORE\tNOW\tMATCHED\tMETHOD\tNOTE")
		for _, it := range r.Items {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d/%d\t%s\t%s\n", sanitizeTerm(it.ID), sanitizeTerm(it.StatusBefore), sanitizeTerm(it.Status), it.Matched, it.Wanted, it.MatchMethod, sanitizeTerm(it.Note))
		}
		_ = tw.Flush()
	}
	if len(r.UnmatchedMedia) > 0 {
		fmt.Fprintf(w, "\n%d media not matched to any item:\n", len(r.UnmatchedMedia))
		for _, m := range r.UnmatchedMedia {
			fmt.Fprintf(w, "  %s %s %s %s %q\n", sanitizeTerm(firstNonEmpty(m.WorkflowID, m.ID)), sanitizeTerm(m.Kind), sanitizeTerm(m.Status), sanitizeTerm(m.CreatedAt), shortText(m.Prompt, 60))
		}
	}
	if r.Saved {
		fmt.Fprintf(w, "\nSaved %s (revision %d).\n", sanitizeTerm(r.File), r.Revision)
	} else if !r.Changed {
		fmt.Fprintln(w, "\nNothing changed; queue file not rewritten.")
	}
	return nil
}
