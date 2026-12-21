// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/store"
)

const diagramPath = "/v1/diagram"

// diagramEngines maps a source file extension to its ChartQuery diagram_type.
var diagramEngines = map[string]string{
	".mmd":      "mermaid",
	".mermaid":  "mermaid",
	".d2":       "d2",
	".puml":     "plantuml",
	".plantuml": "plantuml",
	".pu":       "plantuml",
	".dot":      "graphviz",
	".gv":       "graphviz",
	".dbml":     "dbml",
}

var buildFormats = map[string]bool{"svg": true, "png": true, "pdf": true, "jpeg": true}

type buildItem struct {
	Source string `json:"source"`
	Output string `json:"output,omitempty"`
	Engine string `json:"engine,omitempty"`
	SHA    string `json:"source_sha,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	Credit int    `json:"credits"`
	Reused bool   `json:"reused,omitempty"`
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
	abs    string
	text   string
	outSHA string
}

type buildReport struct {
	Root     string      `json:"root"`
	Format   string      `json:"format"`
	DryRun   bool        `json:"dry_run,omitempty"`
	Rendered []buildItem `json:"rendered"`
	Stale    []buildItem `json:"stale,omitempty"`
	Skipped  []buildItem `json:"skipped"`
	Failed   []buildItem `json:"failed"`
	Credits  int         `json:"credits"`
	Estimate int         `json:"estimated_credits,omitempty"`
}

type buildOptions struct {
	format, outDir, engine, output, source string
	force                                  bool
	concurrency, maxCredits                int
}

func newNovelBuildCmd(flags *rootFlags) *cobra.Command {
	var o buildOptions

	cmd := &cobra.Command{
		Use:   "build [dir|file|-]",
		Short: "Render every mermaid, d2, plantuml and graphviz source in a docs folder to SVG or PNG next to it, re-rendering only the files that changed.",
		Long: `Render every mermaid, d2, plantuml and graphviz source in a docs folder to SVG or PNG next to it, re-rendering only the files that changed.

Walks a folder (default: the current one), maps each file extension to an
engine (.mmd/.mermaid mermaid, .d2 d2, .puml/.plantuml plantuml, .dot/.gv
graphviz, .dbml dbml) and renders it through /v1/diagram (5 credits each).
Outputs land next to the sources (or under --out-dir, mirroring the tree).
The source hash of every rendered file is kept in the local store, so a
re-run renders only sources that changed since the last build in that format
(--force renders all). Hidden folders and node_modules are skipped.

One source can come from stdin (-) or inline with --source; both need
--engine and write to -o/--output (default diagram.<format>).
--dry-run lists the stale files and the credits they would cost, without a
call. --max-credits stops before the budget is exceeded; skipped and failed
files are listed in the summary, never hidden. Exits 5 when any render failed.`,
		Example: strings.Trim(`
  chartquery-pp-cli build --source 'graph TD; Start-->Review-->Done' --engine mermaid --json
  chartquery-pp-cli build docs --format svg
  chartquery-pp-cli build docs --out-dir site/diagrams --format png --max-credits 50`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":     "live",
			"pp:live-happy-path": "true",
			"pp:happy-args":      `--source=graph TD\; Start-->Review-->Done;--engine=mermaid;--output=flow.svg`,
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("build takes one folder, file, or - for stdin"))
			}
			o.format = strings.ToLower(strings.TrimSpace(o.format))
			if !buildFormats[o.format] {
				return usageErr(fmt.Errorf("--format must be svg, png, pdf or jpeg"))
			}
			target := "."
			if len(args) == 1 {
				target = args[0]
			}
			if o.source != "" && len(args) == 1 && target != "-" {
				return usageErr(fmt.Errorf("use --source or a folder/file argument, not both"))
			}
			if target == "-" || o.source != "" {
				return runBuildOne(cmd, flags, o, target)
			}
			return runBuildTree(cmd, flags, o, target)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.format, "format", "svg", "Output format: svg, png, pdf or jpeg")
	f.StringVar(&o.outDir, "out-dir", "", "Write outputs under this folder, mirroring the source tree (default: next to each source)")
	f.StringVar(&o.engine, "engine", "", "Diagram engine for stdin/--source (mermaid, d2, plantuml, graphviz, dbml, ...), or to force one for every file")
	f.StringVarP(&o.output, "output", "o", "", "Output file for a stdin/--source diagram (default: diagram.<format>)")
	f.StringVar(&o.source, "source", "", "Render this inline diagram source instead of files (needs --engine)")
	f.BoolVar(&o.force, "force", false, "Render every source, even unchanged ones")
	f.IntVar(&o.concurrency, "concurrency", 4, "Parallel renders")
	f.IntVar(&o.maxCredits, "max-credits", 0, "Stop before spending more than this many credits (0: no cap)")
	return cmd
}

// runBuildOne renders a single diagram from stdin or --source.
func runBuildOne(cmd *cobra.Command, flags *rootFlags, o buildOptions, target string) error {
	if dryRunOK(flags) {
		return writeDryRun(cmd.OutOrStdout(), flags, "build")
	}
	if o.source != "" && target == "-" {
		return usageErr(fmt.Errorf("use --source or - (stdin), not both"))
	}
	if o.engine == "" {
		_ = cmd.Usage()
		return usageErr(fmt.Errorf("--engine is required for a stdin or --source diagram (for example --engine mermaid)"))
	}
	text := o.source
	if target == "-" {
		b, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 8<<20))
		if err != nil {
			return usageErr(fmt.Errorf("reading stdin: %w", err))
		}
		text = string(b)
	}
	if strings.TrimSpace(text) == "" {
		return usageErr(fmt.Errorf("the diagram source is empty"))
	}
	output := firstNonEmpty(o.output, "diagram."+outputExt(o.format))
	rep := buildReport{Root: "-", Format: o.format, Rendered: make([]buildItem, 0), Skipped: make([]buildItem, 0), Failed: make([]buildItem, 0)}
	if o.maxCredits > 0 && creditsForPath(diagramPath) > o.maxCredits {
		rep.Skipped = append(rep.Skipped, buildItem{Source: "-", Engine: o.engine, Reason: "max-credits"})
		return emitBuild(cmd, flags, rep)
	}
	ctx, cancel := workCtx(cmd, flags)
	defer cancel()
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	it := buildItem{Source: "-", Output: output, Engine: o.engine, SHA: sha256Hex([]byte(text)), text: text}
	if err := renderDiagram(ctx, c, o.format, &it); err != nil {
		if it.Credit > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: the render was billed (%d credits) but not saved\n", it.Credit)
		}
		return cqClassify(err)
	}
	rep.Rendered = append(rep.Rendered, it)
	rep.Credits = it.Credit
	return emitBuild(cmd, flags, rep)
}

func outputExt(format string) string {
	if format == "jpeg" {
		return "jpg"
	}
	return format
}

// renderDiagram renders one source, reusing an identical stored render.
func renderDiagram(ctx context.Context, c *client.Client, format string, it *buildItem) error {
	body := map[string]any{"diagram_type": it.Engine, "diagram_source": it.text, "output_format": format}
	hash := renderHashFor(diagramPath, body)
	if _, b, ok := findRender(ctx, cqStore(ctx), hash); ok {
		if err := writeOutputFile(it.Output, b); err != nil {
			return err
		}
		logReuse(ctx, diagramPath, "build")
		it.Bytes, it.Reused, it.Credit, it.outSHA = len(b), true, 0, sha256Hex(b)
		return nil
	}
	ans, err := postRender(withCommand(ctx, "build"), c, diagramPath, body)
	if err != nil {
		return err
	}
	// The call succeeded, so it was billed even if the answer is unusable
	// or the output cannot be written; the report must count it.
	it.Credit = creditsForPath(diagramPath)
	if ans.JSON != nil {
		return fmt.Errorf("/v1/diagram answered with JSON instead of an image: %s", truncate(string(ans.JSON), 200))
	}
	if err := writeOutputFile(it.Output, ans.Bytes); err != nil {
		return err
	}
	it.Bytes, it.outSHA = len(ans.Bytes), sha256Hex(ans.Bytes)
	return nil
}

// runBuildTree walks a folder (or one file) and renders stale sources.
func runBuildTree(cmd *cobra.Command, flags *rootFlags, o buildOptions, target string) error {
	root, err := filepath.Abs(target)
	if err != nil {
		return usageErr(fmt.Errorf("resolving %s: %w", target, err))
	}
	st, statErr := os.Stat(root)
	if dryRunOK(flags) && statErr != nil {
		return writeDryRun(cmd.OutOrStdout(), flags, "build")
	}
	if statErr != nil {
		return usageErr(fmt.Errorf("%s: %w", target, statErr))
	}
	var outDir string
	if o.outDir != "" {
		if outDir, err = filepath.Abs(o.outDir); err != nil {
			return usageErr(fmt.Errorf("resolving --out-dir: %w", err))
		}
	}
	base := root
	var files []string
	if st.IsDir() {
		files, err = findDiagramSources(root, outDir)
		if err != nil {
			return err
		}
	} else {
		base = filepath.Dir(root)
		files = []string{root}
	}
	rep := buildReport{Root: target, Format: o.format, DryRun: flags.dryRun, Rendered: make([]buildItem, 0), Skipped: make([]buildItem, 0), Failed: make([]buildItem, 0)}
	ctx, cancel := workCtx(cmd, flags)
	defer cancel()
	db := cqStore(ctx)
	if flags.dryRun {
		db = cqStoreIfPresent(ctx)
	}
	prev := loadBuildState(ctx, db, o.format)
	var stale []buildItem
	outputs := map[string]string{}
	for _, abs := range files {
		rel, _ := filepath.Rel(base, abs)
		engine := firstNonEmpty(o.engine, diagramEngines[strings.ToLower(filepath.Ext(abs))])
		raw, err := os.ReadFile(filepath.Clean(abs)) // #nosec G304 -- diagram source found under the folder the user passed
		if err != nil {
			rep.Failed = append(rep.Failed, buildItem{Source: rel, Engine: engine, Error: err.Error()})
			continue
		}
		it := buildItem{Source: rel, Engine: engine, SHA: sha256Hex(raw), abs: abs, text: string(raw)}
		stem := strings.TrimSuffix(rel, filepath.Ext(rel)) + "." + outputExt(o.format)
		if outDir != "" {
			it.Output = filepath.Join(outDir, stem)
		} else {
			it.Output = filepath.Join(base, stem)
		}
		if engine == "" {
			// Only a single named file can get here: the folder walk keeps
			// known extensions only.
			return usageErr(fmt.Errorf("%s: unknown diagram extension; pass --engine (mermaid, d2, plantuml, graphviz, dbml, ...)", target))
		}
		if prevSrc, dup := outputs[it.Output]; dup {
			// a.mmd and a.mermaid both map to a.svg: rendering both would
			// race on one file and pay twice for one output.
			it.Error = fmt.Sprintf("output %s is also the output of %s; rename one source", it.Output, prevSrc)
			rep.Failed = append(rep.Failed, it)
			continue
		}
		outputs[it.Output] = rel
		if sameOutputFile(abs, it.Output) {
			// A source saved with the output extension (for example
			// flow.svg built with --engine mermaid --format svg) would be
			// replaced by its own render.
			it.Error = fmt.Sprintf("output %s is the source file itself; pass --out-dir or another --format", it.Output)
			rep.Failed = append(rep.Failed, it)
			continue
		}
		if strings.TrimSpace(it.text) == "" {
			it.Reason = "empty source"
			rep.Skipped = append(rep.Skipped, it)
			continue
		}
		if p, ok := prev[abs]; ok && !o.force && p.sha == it.SHA && p.engine == it.Engine && outputMatches(it.Output, p.outSHA) {
			it.Reason = "unchanged"
			rep.Skipped = append(rep.Skipped, it)
			continue
		}
		stale = append(stale, it)
	}
	price := creditsForPath(diagramPath)
	if flags.dryRun {
		rep.Stale = stale
		if rep.Stale == nil {
			rep.Stale = make([]buildItem, 0)
		}
		rep.Estimate = price * len(stale)
		return emitBuild(cmd, flags, rep)
	}
	budget := len(stale)
	if o.maxCredits > 0 {
		budget = min(budget, o.maxCredits/price)
	}
	for _, it := range stale[budget:] {
		it.Reason = "max-credits"
		rep.Skipped = append(rep.Skipped, it)
	}
	stale = stale[:budget]
	if len(stale) > 0 {
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		var mu sync.Mutex
		var fatal error
		runPool(o.concurrency, len(stale), func() bool { mu.Lock(); defer mu.Unlock(); return fatal != nil }, func(i int) {
			it := stale[i]
			err := renderDiagram(ctx, c, o.format, &it)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				it.Error = apiErrorText(err)
				rep.Failed = append(rep.Failed, it)
				rep.Credits += it.Credit
				if isFatalAPIError(err) && fatal == nil {
					fatal = err
				}
				return
			}
			rep.Rendered = append(rep.Rendered, it)
			rep.Credits += it.Credit
			saveBuildState(ctx, db, it, o.format)
		})
		done := map[string]bool{}
		for _, it := range rep.Rendered {
			done[it.Source] = true
		}
		for _, it := range rep.Failed {
			done[it.Source] = true
		}
		for _, it := range stale {
			if !done[it.Source] {
				it.Reason = "stopped after a fatal API error"
				rep.Skipped = append(rep.Skipped, it)
			}
		}
		if fatal != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: stopped: %s\n", apiErrorText(fatal))
		}
	}
	sortItems(rep.Rendered)
	sortItems(rep.Skipped)
	sortItems(rep.Failed)
	if err := emitBuild(cmd, flags, rep); err != nil {
		return err
	}
	if len(rep.Failed) > 0 {
		return apiErr(fmt.Errorf("%d of %d diagram sources failed to render", len(rep.Failed), len(rep.Failed)+len(rep.Rendered)))
	}
	return nil
}

func sortItems(items []buildItem) {
	sort.Slice(items, func(i, j int) bool { return items[i].Source < items[j].Source })
}

// sameOutputFile reports whether output names the same file as source,
// either by path or through a symlink or hard link.
func sameOutputFile(source, output string) bool {
	srcAbs, err1 := filepath.Abs(source)
	outAbs, err2 := filepath.Abs(output)
	if err1 != nil || err2 != nil {
		return false
	}
	if filepath.Clean(srcAbs) == filepath.Clean(outAbs) {
		return true
	}
	si, err1 := os.Stat(srcAbs)
	oi, err2 := os.Stat(outAbs)
	return err1 == nil && err2 == nil && os.SameFile(si, oi)
}

// findDiagramSources lists diagram sources under root, skipping hidden
// folders, node_modules and the output folder.
func findDiagramSources(root, outDir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// An unreadable folder would otherwise be skipped silently and
			// the build would report success with its diagrams missing.
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || (outDir != "" && p == outDir)) {
				return filepath.SkipDir
			}
			return nil
		}
		if _, ok := diagramEngines[strings.ToLower(filepath.Ext(p))]; ok {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", root, err)
	}
	sort.Strings(out)
	return out, nil
}

// buildPrev is what the last build recorded for one source and format:
// the source hash and the engine, which together with the format make up
// the whole render request, and the hash of the output file it wrote.
type buildPrev struct{ sha, engine, outSHA string }

// outputMatches reports whether path still holds the bytes the last build
// wrote. Another source rendered to the same path (or a hand edit) changes
// them, and a row from before output hashes were kept has none.
func outputMatches(path, wantSHA string) bool {
	if wantSHA == "" {
		return false
	}
	b, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 -- the output path this build writes
	return err == nil && sha256Hex(b) == wantSHA
}

func loadBuildState(ctx context.Context, db *store.Store, format string) map[string]buildPrev {
	out := map[string]buildPrev{}
	if db == nil {
		return out
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT source_path, COALESCE(source_sha,''), COALESCE(engine,''), COALESCE(output_sha,'') FROM cq_build WHERE format = ?`, format)
	if err != nil {
		return out
	}
	for rows.Next() {
		var p, sha, engine, outSHA string
		if rows.Scan(&p, &sha, &engine, &outSHA) == nil {
			out[p] = buildPrev{sha: sha, engine: engine, outSHA: outSHA}
		}
	}
	if err := rows.Err(); err != nil {
		// A partial read would mark unchanged files stale (extra renders),
		// never the reverse; say so instead of failing the build.
		fmt.Fprintf(os.Stderr, "warning: reading build state: %v\n", err)
	}
	_ = rows.Close()
	return out
}

func saveBuildState(ctx context.Context, db *store.Store, it buildItem, format string) {
	if db == nil || it.abs == "" {
		return
	}
	outAbs, _ := filepath.Abs(it.Output)
	if _, err := db.DB().ExecContext(context.WithoutCancel(ctx), `INSERT INTO cq_build (source_path, format, source_sha, engine, output_path, output_sha, rendered_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(source_path, format) DO UPDATE SET source_sha=excluded.source_sha, engine=excluded.engine,
			output_path=excluded.output_path, output_sha=excluded.output_sha, rendered_at=excluded.rendered_at`,
		it.abs, format, it.SHA, it.Engine, outAbs, it.outSHA, nowTS()); err != nil {
		fmt.Fprintf(os.Stderr, "warning: recording build state: %v\n", err)
	}
}

func emitBuild(cmd *cobra.Command, flags *rootFlags, rep buildReport) error {
	if flags.quiet {
		return nil
	}
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		if rep.DryRun {
			return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
				"dry_run": true, "success": true, "action": "build",
				"would":             fmt.Sprintf("render %d stale source(s) for %d credits; no calls made", len(rep.Stale), rep.Estimate),
				"root":              rep.Root,
				"format":            rep.Format,
				"stale":             rep.Stale,
				"skipped":           rep.Skipped,
				"estimated_credits": rep.Estimate,
			}, flags)
		}
		return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
	}
	w := cmd.OutOrStdout()
	if rep.DryRun {
		fmt.Fprintf(w, "dry-run: %d stale source(s), %d credits; no calls made\n", len(rep.Stale), rep.Estimate)
		for _, it := range rep.Stale {
			fmt.Fprintf(w, "  would render %s (%s) -> %s\n", it.Source, it.Engine, it.Output)
		}
		return nil
	}
	for _, it := range rep.Rendered {
		note := fmt.Sprintf("%d credits", it.Credit)
		if it.Reused {
			note = "reused, 0 credits"
		}
		fmt.Fprintf(w, "rendered %s -> %s (%s)\n", it.Source, it.Output, note)
	}
	for _, it := range rep.Failed {
		fmt.Fprintf(w, "FAILED   %s: %s\n", it.Source, it.Error)
	}
	fmt.Fprintf(w, "%d rendered, %d skipped, %d failed, %d credits\n", len(rep.Rendered), len(rep.Skipped), len(rep.Failed), rep.Credits)
	return nil
}
