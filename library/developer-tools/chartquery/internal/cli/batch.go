// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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

func loadBatchManifest(p string) map[string]batchItem {
	out := map[string]batchItem{}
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
			if _, err := os.Stat(it.Output); err == nil {
				out[it.Hash] = it
			}
		}
	}
	return out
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
	for i := range items {
		it := &items[i]
		if p, ok := prev[it.Hash]; ok {
			it.Status, it.Output, it.Bytes, it.Reason = "resumed", p.Output, p.Bytes, "done in a previous run"
			continue
		}
		if !noReuse {
			if row, b, ok := findRender(ctx, db, it.Hash); ok {
				it.Output = filepath.Join(outDir, fmt.Sprintf("%04d-%s.%s", it.Index, batchSlug(it.Input), row.Format))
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
			it.Output = filepath.Join(outDir, fmt.Sprintf("%04d-%s.%s", it.Index, batchSlug(it.Input), ans.Ext))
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
