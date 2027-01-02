// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
	})
}

// batchKinds maps a batch kind to its renderer path.
var batchKinds = map[string]string{
	"qrcode":  "/v1/qrcode",
	"barcode": "/v1/barcode",
	"chart":   "/v1/chart",
	"diagram": "/v1/diagram",
	"label":   "/v1/label",
}

type batchItem struct {
	Index   int    `json:"index"`
	Input   string `json:"input"`
	Hash    string `json:"hash"`
	Status  string `json:"status"` // done, resumed, failed, skipped
	Output  string `json:"output,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Credits int    `json:"credits"`
	Reused  bool   `json:"reused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Error   string `json:"error,omitempty"`
	body    map[string]any
}

type batchManifest struct {
	Kind      string      `json:"kind"`
	UpdatedAt string      `json:"updated_at"`
	Items     []batchItem `json:"items"`
}

type batchReport struct {
	Kind     string      `json:"kind"`
	OutDir   string      `json:"out_dir"`
	Manifest string      `json:"manifest"`
	Total    int         `json:"total"`
	Rendered int         `json:"rendered"`
	Reused   int         `json:"reused"`
	Resumed  int         `json:"resumed"`
	Skipped  int         `json:"skipped"`
	Failed   int         `json:"failed"`
	Credits  int         `json:"credits"`
	Items    []batchItem `json:"items"`
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagColumn, flagFormat, flagOutDir string
	var flagParams []string
	var flagConcurrency, flagMaxCredits int
	var flagNoReuse bool

	cmd := &cobra.Command{
		Use:   "batch [kind] [values...]",
		Short: "Render many QR codes, barcodes, charts, diagrams or labels into a folder",
		Long: `Render many images with one command, with bounded concurrency, a credit
budget, reuse and resume.

kind is qrcode, barcode, chart, diagram or label. For qrcode and barcode the
values come from the arguments, from --file (one per line, or a CSV column
picked with --column), or from stdin. For chart, diagram and label the input
is JSON Lines: one request body per line, from --file or stdin. --param
name=value is merged into every body (numbers and true/false are decoded);
--format sets the image format (output_format for diagrams).

Images go to --out-dir (default ./chartquery-batch) with a manifest.json.
A re-run resumes: items already done in the manifest are kept, not paid
again. Identical renders stored locally are reused for 0 credits.
--max-credits estimates the cost first and renders only what fits; the rest
is listed as skipped. A 401 or 402 answer stops the run. Exits 5 when any
item failed.`,
		Example: strings.Trim(`
  chartquery-pp-cli batch qrcode https://www.chartquery.com https://www.chartquery.com/docs --format png
  chartquery-pp-cli batch barcode --file orders.csv --column order_id --param type=code128 --max-credits 300
  chartquery-pp-cli batch chart --file charts.jsonl --out-dir charts --concurrency 2`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":     "live",
			"pp:live-happy-path": "true",
			"pp:happy-args":      "kind=qrcode;value=https://www.chartquery.com;--max-credits=3;--out-dir=cq-batch",
			"mcp:read-flags":     "file",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("batch needs a kind: qrcode, barcode, chart, diagram or label"))
			}
			kind := strings.ToLower(args[0])
			path, ok := batchKinds[kind]
			if !ok {
				return usageErr(fmt.Errorf("unknown kind %q: use qrcode, barcode, chart, diagram or label", args[0]))
			}
			params, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			items, err := readBatchItems(cmd, kind, args[1:], flagFile, flagColumn)
			if err != nil {
				return err
			}
			if len(items) == 0 {
				return usageErr(fmt.Errorf("no input: pass values, --file, or pipe input on stdin"))
			}
			for i := range items {
				for k, v := range params {
					items[i].body[k] = paramValue(v)
				}
				if flagFormat != "" {
					if kind == "diagram" {
						items[i].body["output_format"] = flagFormat
					} else {
						items[i].body["format"] = flagFormat
					}
				}
				if items[i].body["share"] == true || items[i].body["is_async"] == true {
					return usageErr(fmt.Errorf("item %d: batch renders images; share and is_async answers are JSON (use plot --share or the typed command)", items[i].Index))
				}
				items[i].Hash = renderHashFor(path, items[i].body)
			}
			return runBatch(cmd, flags, kind, path, items, flagOutDir, flagConcurrency, flagMaxCredits, flagNoReuse)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "Read inputs from this file: values (text or CSV) for qrcode/barcode, JSON Lines bodies otherwise")
	cmd.Flags().StringVar(&flagColumn, "column", "", "CSV column holding the values (name or 1-based number)")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Body field as name=value added to every request (repeatable)")
	cmd.Flags().StringVar(&flagFormat, "format", "", "Image format for every item (png, svg; diagrams also pdf, jpeg)")
	cmd.Flags().StringVar(&flagOutDir, "out-dir", "chartquery-batch", "Folder for the images and manifest.json")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 4, "Parallel requests")
	cmd.Flags().IntVar(&flagMaxCredits, "max-credits", 0, "Render only what fits in this many credits (0: no cap)")
	cmd.Flags().BoolVar(&flagNoReuse, "no-reuse", false, "Render again even when an identical render is stored")
	return cmd
}

// readBatchItems reads values or JSON Lines bodies into batch items.
func readBatchItems(cmd *cobra.Command, kind string, values []string, file, column string) ([]batchItem, error) {
	var raw []byte
	switch {
	case file != "":
		if len(values) > 0 {
			return nil, usageErr(fmt.Errorf("use values or --file, not both"))
		}
		b, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --file: %w", err))
		}
		raw = b
	case len(values) == 0:
		in := cmd.InOrStdin()
		if f, ok := in.(*os.File); ok {
			if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
				return nil, nil
			}
		}
		b, err := io.ReadAll(io.LimitReader(in, 64<<20))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading stdin: %w", err))
		}
		raw = b
	}
	items := make([]batchItem, 0)
	if kind == "qrcode" || kind == "barcode" {
		if raw != nil {
			if column != "" {
				t, err := parseTable(firstNonEmpty(file, "stdin.csv"), raw)
				if err != nil {
					return nil, err
				}
				ci, err := columnIndex(t, column)
				if err != nil {
					return nil, err
				}
				for _, r := range t.Rows {
					values = append(values, r[ci])
				}
			} else {
				sc := bufio.NewScanner(bytes.NewReader(raw))
				sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
				for sc.Scan() {
					values = append(values, sc.Text())
				}
				if err := sc.Err(); err != nil {
					return nil, usageErr(fmt.Errorf("reading values: %w (one value is longer than 4 MiB?)", err))
				}
			}
		}
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			items = append(items, batchItem{Index: len(items) + 1, Input: v, body: map[string]any{"data": v}})
		}
		return items, nil
	}
	if len(values) > 0 {
		return nil, usageErr(fmt.Errorf("%s batches read JSON Lines bodies from --file or stdin, not arguments", kind))
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	line := 0
	for sc.Scan() {
		line++
		t := strings.TrimSpace(sc.Text())
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		var body map[string]any
		if err := json.Unmarshal([]byte(t), &body); err != nil || body == nil {
			return nil, usageErr(fmt.Errorf("line %d: not a JSON object", line))
		}
		items = append(items, batchItem{Index: len(items) + 1, Input: truncate(t, 120), body: body})
	}
	if err := sc.Err(); err != nil {
		return nil, usageErr(fmt.Errorf("reading JSON Lines after line %d: %w (one line is longer than 16 MiB?)", line, err))
	}
	return items, nil
}

var slugUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

func batchSlug(s string) string {
	s = strings.ToLower(s)
	for _, p := range []string{"https://", "http://", "www."} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.Trim(slugUnsafe.ReplaceAllString(s, "-"), "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return firstNonEmpty(s, "item")
}

// batchOutputPath names an item's image after its index, a slug of its
// input and the start of its request hash, so two inputs with the same slug
// (http:// and https:// variants) never share a file. A path already held
// by a resumed item with another request is never reused.
func batchOutputPath(outDir string, it batchItem, ext string, taken map[string]string) string {
	h := it.Hash
	if len(h) > 8 {
		h = h[:8]
	}
	base := fmt.Sprintf("%04d-%s-%s", it.Index, batchSlug(it.Input), firstNonEmpty(h, "nohash"))
	p := filepath.Join(outDir, base+"."+ext)
	for n := 2; ; n++ {
		if owner, ok := taken[p]; !ok || owner == it.Hash {
			taken[p] = it.Hash
			return p
		}
		p = filepath.Join(outDir, fmt.Sprintf("%s-%d.%s", base, n, ext))
	}
}

// batchResume is one item the previous run finished. exists is false when
// its output file has since been deleted; the item still remembers the path
// it was written to so a rerun can restore it.
type batchResume struct {
	item   batchItem
	exists bool
}

// loadBatchManifest groups the previous run's finished items by request
// hash, in manifest order, keeping each item's own output. Duplicates of one
// request get separate files, so collapsing them to one entry per hash would
// lose the others.
func loadBatchManifest(p string) map[string][]batchResume {
	out := map[string][]batchResume{}
	b, err := os.ReadFile(filepath.Clean(p)) // #nosec G304 -- manifest.json inside the --out-dir the user chose
	if err != nil {
		return out
	}
	var m batchManifest
	if json.Unmarshal(b, &m) != nil {
		return out
	}
	for _, it := range m.Items {
		if (it.Status == "done" || it.Status == "resumed") && it.Output != "" {
			_, statErr := os.Stat(it.Output)
			out[it.Hash] = append(out[it.Hash], batchResume{item: it, exists: statErr == nil})
		}
	}
	return out
}

// pairBatchResumes matches this run's items to the previous run's finished
// items with the same request hash, in order. The k-th occurrence of a
// request in this run pairs with the k-th finished occurrence in the
// previous manifest, so each duplicate keeps its own output file.
func pairBatchResumes(items []batchItem, prev map[string][]batchResume) map[int]batchResume {
	paired := map[int]batchResume{}
	next := map[string]int{}
	for i := range items {
		h := items[i].Hash
		k := next[h]
		if k < len(prev[h]) {
			paired[i] = prev[h][k]
			next[h] = k + 1
		}
	}
	return paired
}

func runBatch(cmd *cobra.Command, flags *rootFlags, kind, path string, items []batchItem, outDir string, workers, maxCredits int, noReuse bool) error {
	outDir = firstNonEmpty(outDir, "chartquery-batch")
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return fmt.Errorf("creating --out-dir: %w", err)
	}
	manifestPath := filepath.Join(outDir, "manifest.json")
	prev := loadBatchManifest(manifestPath)
	ctx, cancel := workCtx(cmd, flags)
	defer cancel()
	ctx = withCommand(ctx, "batch")
	db := cqStore(ctx)
	price := creditsForPath(path)
	planned := 0
	var todo []int
	// Paths held by resumed items are reserved before any new name is given.
	taken := map[string]string{}
	paired := pairBatchResumes(items, prev)
	for i, p := range paired {
		taken[p.item.Output] = items[i].Hash
	}
	// restoreFrom maps an item whose own previous output is missing to a
	// surviving output of the same request, which is copied back into place.
	restoreFrom := map[int]string{}
	leader := map[string]int{} // request hash -> first pending item rendering it
	dupOf := map[int]int{}     // pending duplicate -> its leader
	for i := range items {
		it := &items[i]
		if p, ok := paired[i]; ok {
			if p.exists {
				it.Status, it.Output, it.Bytes, it.Reason = "resumed", p.item.Output, p.item.Bytes, "done in a previous run"
				continue
			}
			if src := survivingBatchOutput(prev[it.Hash]); src != "" && p.item.Output != "" {
				// This item's own output was deleted: put it back from a
				// surviving copy of the same request instead of reporting
				// success with the file missing.
				restoreFrom[i] = src
				it.Output = p.item.Output
				continue
			}
		}
		if l, ok := leader[it.Hash]; ok {
			// Same request as an item already queued: render once, copy after.
			dupOf[i] = l
			continue
		}
		if !noReuse {
			if row, b, ok := findRender(ctx, db, it.Hash); ok {
				it.Output = batchOutputPath(outDir, *it, row.Format, taken)
				if err := writeOutputFile(it.Output, b); err != nil {
					it.Status, it.Error = "failed", err.Error()
					continue
				}
				logReuse(ctx, path, "batch")
				it.Status, it.Bytes, it.Reused = "done", len(b), true
				continue
			}
		}
		if maxCredits > 0 && planned+price > maxCredits {
			it.Status, it.Reason = "skipped", fmt.Sprintf("max-credits %d reached", maxCredits)
			continue
		}
		planned += price
		todo = append(todo, i)
		leader[it.Hash] = i
	}
	if maxCredits > 0 && planned < price*(len(todo)+countStatus(items, "skipped")) {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: --max-credits %d covers %d of %d new renders (%d credits each)\n", maxCredits, len(todo), len(todo)+countStatus(items, "skipped"), price)
	}
	var fatal error
	if len(todo) > 0 {
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		var mu sync.Mutex
		runPool(workers, len(todo), func() bool { mu.Lock(); defer mu.Unlock(); return fatal != nil }, func(n int) {
			it := &items[todo[n]]
			ans, err := postRender(ctx, c, path, it.body)
			if err == nil && ans.JSON != nil {
				it.Credits = price // a 2xx JSON answer is still billed
				err = fmt.Errorf("%s answered with JSON instead of an image: %s", path, truncate(string(ans.JSON), 200))
			}
			if err != nil {
				mu.Lock()
				it.Status, it.Error = "failed", apiErrorText(err)
				if isFatalAPIError(err) && fatal == nil {
					fatal = err
				}
				mu.Unlock()
				return
			}
			it.Credits = price // billed: the call succeeded even if the write fails
			mu.Lock()
			it.Output = batchOutputPath(outDir, *it, ans.Ext, taken)
			mu.Unlock()
			if err := writeOutputFile(it.Output, ans.Bytes); err != nil {
				it.Status, it.Error = "failed", err.Error()
				return
			}
			it.Status, it.Bytes = "done", len(ans.Bytes)
		})
		for _, i := range todo {
			if items[i].Status == "" {
				items[i].Status, items[i].Reason = "skipped", "stopped after a fatal API error"
			}
		}
	}
	copyBatchDuplicates(ctx, path, items, dupOf, outDir, taken)
	restoreBatchOutputs(ctx, path, items, restoreFrom)
	rep := batchReport{Kind: kind, OutDir: outDir, Manifest: manifestPath, Total: len(items), Items: items}
	for _, it := range items {
		switch {
		case it.Status == "resumed":
			rep.Resumed++
		case it.Status == "done" && it.Reused:
			rep.Reused++
		case it.Status == "done":
			rep.Rendered++
		case it.Status == "failed":
			rep.Failed++
		default:
			rep.Skipped++
		}
		rep.Credits += it.Credits
	}
	man := batchManifest{Kind: kind, UpdatedAt: time.Now().UTC().Format(time.RFC3339), Items: items}
	if b, err := json.MarshalIndent(man, "", "  "); err == nil {
		if err := os.WriteFile(manifestPath, b, 0o644); err != nil { // #nosec G306 -- user output folder
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: writing manifest: %v\n", err)
		}
	}
	if err := emitBatch(cmd, flags, rep); err != nil {
		return err
	}
	if fatal != nil {
		return cqClassify(fatal)
	}
	if rep.Failed > 0 {
		return apiErr(fmt.Errorf("%d of %d batch item(s) failed; re-run to retry them (done items resume)", rep.Failed, rep.Total))
	}
	return nil
}

// survivingBatchOutput returns the output path of a previous item with the
// same request whose file still exists, or "" when none does.
func survivingBatchOutput(prev []batchResume) string {
	for _, p := range prev {
		if p.exists {
			return p.item.Output
		}
	}
	return ""
}

// restoreBatchOutputs copies a surviving image back to the output path of an
// item whose own file was deleted since the previous run. No paid call is
// made; the restored item counts as reused.
func restoreBatchOutputs(ctx context.Context, path string, items []batchItem, restoreFrom map[int]string) {
	for i, src := range restoreFrom {
		it := &items[i]
		b, err := os.ReadFile(filepath.Clean(src)) // #nosec G304 -- an image an earlier run wrote in --out-dir
		if err == nil {
			err = writeOutputFile(it.Output, b)
		}
		if err != nil {
			it.Status, it.Error = "failed", fmt.Sprintf("restoring %s: %v", it.Output, err)
			continue
		}
		it.Status, it.Bytes, it.Reused = "done", len(b), true
		it.Reason = "restored from " + src
		logReuse(ctx, path, "batch")
	}
}

// copyBatchDuplicates settles items whose request matched an earlier
// pending item: they get a copy of its image (no second paid call), or
// share its failure or skip.
func copyBatchDuplicates(ctx context.Context, path string, items []batchItem, dupOf map[int]int, outDir string, taken map[string]string) {
	idx := make([]int, 0, len(dupOf))
	for i := range dupOf {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	for _, i := range idx {
		it, l := &items[i], items[dupOf[i]]
		switch l.Status {
		case "done", "resumed":
			b, err := os.ReadFile(filepath.Clean(l.Output)) // #nosec G304 -- an image this run wrote in --out-dir
			if err != nil {
				it.Status, it.Error = "failed", fmt.Sprintf("copying item %d: %v", l.Index, err)
				continue
			}
			it.Output = batchOutputPath(outDir, *it, strings.TrimPrefix(filepath.Ext(l.Output), "."), taken)
			if err := writeOutputFile(it.Output, b); err != nil {
				it.Status, it.Error = "failed", err.Error()
				continue
			}
			it.Status, it.Bytes, it.Reused = "done", len(b), true
			it.Reason = fmt.Sprintf("same request as item %d", l.Index)
			logReuse(ctx, path, "batch")
		case "failed":
			it.Status, it.Error = "failed", fmt.Sprintf("same request as item %d: %s", l.Index, l.Error)
		default:
			it.Status, it.Reason = "skipped", fmt.Sprintf("same request as item %d: %s", l.Index, firstNonEmpty(l.Reason, "not rendered"))
		}
	}
}

func countStatus(items []batchItem, status string) int {
	n := 0
	for _, it := range items {
		if it.Status == status {
			n++
		}
	}
	return n
}

func emitBatch(cmd *cobra.Command, flags *rootFlags, rep batchReport) error {
	if flags.quiet {
		return nil
	}
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
	}
	w := cmd.OutOrStdout()
	for _, it := range rep.Items {
		detail := firstNonEmpty(it.Output, it.Reason, it.Error)
		if it.Error != "" {
			detail = it.Error
		}
		fmt.Fprintf(w, "%-8s %4d  %s  %s\n", it.Status, it.Index, truncate(it.Input, 40), detail)
	}
	fmt.Fprintf(w, "%d rendered, %d reused, %d resumed, %d skipped, %d failed, %d credits; manifest %s\n",
		rep.Rendered, rep.Reused, rep.Resumed, rep.Skipped, rep.Failed, rep.Credits, rep.Manifest)
	return nil
}
