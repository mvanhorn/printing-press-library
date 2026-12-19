// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const chartPath = "/v1/chart"

var plotTypes = map[string]bool{"bar": true, "line": true, "pie": true, "doughnut": true, "area": true, "scatter": true, "radar": true, "polarArea": true, "bubble": true, "mixed": true}

// plotResult is the JSON summary of one plot run.
type plotResult struct {
	Output   string     `json:"output,omitempty"`
	Bytes    int        `json:"bytes"`
	SHA256   string     `json:"sha256,omitempty"`
	Credits  int        `json:"credits"`
	Reused   bool       `json:"reused"`
	Hash     string     `json:"hash"`
	Type     string     `json:"type"`
	Format   string     `json:"format"`
	Datasets int        `json:"datasets"`
	Points   int        `json:"points"`
	Columns  *plotInput `json:"columns,omitempty"`
	Share    *shareRow  `json:"share,omitempty"`
}

type plotInput struct {
	X string   `json:"x"`
	Y []string `json:"y"`
}

type plotOptions struct {
	file, config, labels, series, x, y, typ, title, format, output, dataSource string
	data                                                                       []string
	width, height                                                              int
	share, printConfig, noReuse                                                bool
}

func newNovelPlotCmd(flags *rootFlags) *cobra.Command {
	var o plotOptions

	cmd := &cobra.Command{
		Use:   "plot [file]",
		Short: "Turn a CSV or JSON file into a bar, line, pie or other chart image in one command, without writing a Chart.js config.",
		Long: `Turn a CSV or JSON file into a bar, line, pie or other chart image in one command, without writing a Chart.js config.

Use this command to render a new chart from a CSV/JSON file or a Chart.js config. Do NOT use this command to update an existing shared chart with new numbers; use 'refill' instead (free while the share is alive).

Input is one of: a CSV, TSV or JSON-array file (or - for stdin), with --x
(default: first column) and --y (default: every other numeric column); inline
--labels Jan,Feb,Mar --data 12,15,9 (repeat --data for more series, name them
with --series); or --config chart.json, a Chart.js body sent as is (flags
such as --title or --format override its fields).

Every render is stored locally under a hash of the request: an identical
plot returns the stored image for 0 credits (reused=true) instead of paying
5 credits again. --no-reuse forces a new render; --share renders a 3-day share
link instead of an image and records it (see shares, refill).
--data-source local only reuses a stored render and exits 3 when there is
none. --print-config prints the Chart.js body and makes no call.

Exit codes: 0 success, 2 bad input, 3 no stored render with --data-source local.`,
		Example: strings.Trim(`
  chartquery-pp-cli plot --labels Jan,Feb,Mar --data 12,15,9 --type bar --json
  chartquery-pp-cli plot sales.csv --type bar --x month --y revenue,cost -o q1.png
  chartquery-pp-cli plot --labels Jan,Feb,Mar --data 12,15,9 --type line --title "Signups" -o signups.png
  chartquery-pp-cli plot sales.csv --print-config --json`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":      "auto",
			"pp:live-happy-path":  "true",
			"pp:happy-args":       "--labels=Jan,Feb,Mar;--data=12,15,9;--type=bar;--share",
			"pp:typed-exit-codes": "0,3",
			"mcp:read-flags":      "config",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "plot")
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("plot takes at most one input file"))
			}
			if len(args) == 1 {
				o.file = args[0]
			}
			ds := strings.ToLower(firstNonEmpty(o.dataSource, "auto"))
			if ds != "auto" && ds != "live" && ds != "local" {
				return usageErr(fmt.Errorf("--data-source must be auto, live or local"))
			}
			flags.dataSource = ds
			if ds == "local" && o.share {
				return usageErr(fmt.Errorf("--share makes a new render; it cannot run with --data-source local"))
			}
			body, info, err := buildPlotBody(cmd, o)
			if err != nil {
				return err
			}
			if o.printConfig {
				return printJSONFiltered(cmd.OutOrStdout(), body, flags)
			}
			return runPlot(cmd, flags, o, ds, body, info)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.labels, "labels", "", "Inline labels, comma-separated (Jan,Feb,Mar); use with --data")
	f.StringArrayVar(&o.data, "data", nil, "Inline values for one series, comma-separated (12,15,9); repeat for more series")
	f.StringVar(&o.series, "series", "", "Names of the inline --data series, comma-separated")
	f.StringVar(&o.config, "config", "", "Send this Chart.js config file (JSON object) as the request body")
	f.StringVar(&o.x, "x", "", "Label column of the input file (name or 1-based number; default: first column)")
	f.StringVar(&o.y, "y", "", "Value columns, comma-separated (default: every other numeric column)")
	f.StringVar(&o.typ, "type", "bar", "Chart type: bar, line, pie, doughnut, area, scatter, radar or polarArea")
	f.StringVar(&o.title, "title", "", "Chart title")
	f.StringVar(&o.format, "format", "png", "Image format: png or svg")
	f.IntVar(&o.width, "width", 0, "Image width in pixels (50-4000; API default when 0)")
	f.IntVar(&o.height, "height", 0, "Image height in pixels (50-4000; API default when 0)")
	f.BoolVar(&o.share, "share", false, "Render a 3-day share link (recorded locally) instead of an image")
	f.StringVarP(&o.output, "output", "o", "", "Output file, or - for stdout (default: <file-stem>.<format>, or chart-<hash8>.<format>)")
	f.BoolVar(&o.printConfig, "print-config", false, "Print the Chart.js request body and exit; no call, 0 credits")
	f.BoolVar(&o.noReuse, "no-reuse", false, "Render again even when an identical render is stored")
	f.StringVar(&o.dataSource, "data-source", "auto", "auto or live: reuse a stored render, else render; local: reuse only, exit 3 on a miss")
	return cmd
}

// buildPlotBody turns the plot inputs into a Chart.js request body.
func buildPlotBody(cmd *cobra.Command, o plotOptions) (map[string]any, plotInput, error) {
	info := plotInput{}
	sources := 0
	for _, set := range []bool{o.file != "", o.config != "", o.labels != "" || len(o.data) > 0} {
		if set {
			sources++
		}
	}
	if sources == 0 {
		return nil, info, usageErr(fmt.Errorf("give an input file, --config, or --labels with --data"))
	}
	if sources > 1 {
		return nil, info, usageErr(fmt.Errorf("use only one input: a file, --config, or --labels/--data"))
	}
	format := strings.ToLower(strings.TrimSpace(o.format))
	if format != "png" && format != "svg" {
		return nil, info, usageErr(fmt.Errorf("--format must be png or svg"))
	}
	typ := strings.TrimSpace(o.typ)
	if strings.EqualFold(typ, "polararea") {
		typ = "polarArea"
	}
	if !plotTypes[typ] {
		return nil, info, usageErr(fmt.Errorf("unknown --type %q: use bar, line, pie, doughnut, area, scatter, radar or polarArea", o.typ))
	}
	var body map[string]any
	switch {
	case o.config != "":
		raw, err := os.ReadFile(filepath.Clean(o.config))
		if err != nil {
			return nil, info, usageErr(fmt.Errorf("reading --config: %w", err))
		}
		if err := json.Unmarshal(raw, &body); err != nil || body == nil {
			return nil, info, usageErr(fmt.Errorf("--config must be a JSON object (a Chart.js body with type and data)"))
		}
		if cmd.Flags().Changed("type") || body["type"] == nil {
			body["type"] = typ
		}
		if cmd.Flags().Changed("format") || body["format"] == nil {
			body["format"] = format
		}
	case o.file != "":
		var raw []byte
		var err error
		if o.file == "-" {
			raw, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), 32<<20))
		} else {
			raw, err = os.ReadFile(filepath.Clean(o.file))
		}
		if err != nil {
			return nil, info, usageErr(fmt.Errorf("reading %s: %w", o.file, err))
		}
		t, err := parseTable(o.file, raw)
		if err != nil {
			return nil, info, err
		}
		data, in, err := tableChartData(t, o.x, o.y, typ)
		if err != nil {
			return nil, info, err
		}
		info = in
		body = map[string]any{"type": typ, "data": data, "format": format}
	default:
		data, err := inlineChartData(o.labels, o.data, o.series)
		if err != nil {
			return nil, info, err
		}
		body = map[string]any{"type": typ, "data": data, "format": format}
	}
	if o.title != "" {
		body["title"] = o.title
	}
	if o.width > 0 {
		body["width"] = o.width
	}
	if o.height > 0 {
		body["height"] = o.height
	}
	if o.share {
		body["share"] = true
	}
	return body, info, nil
}

// tableChartData builds {labels, datasets} from table columns.
func tableChartData(t table, xCol, yCols, typ string) (map[string]any, plotInput, error) {
	xi := 0
	if xCol != "" {
		i, err := columnIndex(t, xCol)
		if err != nil {
			return nil, plotInput{}, err
		}
		xi = i
	}
	var ys []int
	if yCols != "" {
		for _, name := range splitList(yCols) {
			i, err := columnIndex(t, name)
			if err != nil {
				return nil, plotInput{}, err
			}
			ys = append(ys, i)
		}
	} else {
		for i := range t.Header {
			if i != xi && numericColumn(t, i) {
				ys = append(ys, i)
			}
		}
	}
	if len(ys) == 0 {
		return nil, plotInput{}, usageErr(fmt.Errorf("no numeric value column found; name one with --y (columns: %s)", strings.Join(t.Header, ", ")))
	}
	info := plotInput{X: t.Header[xi]}
	labels := make([]any, 0, len(t.Rows))
	for _, r := range t.Rows {
		labels = append(labels, r[xi])
	}
	points := typ == "scatter" && numericColumn(t, xi)
	datasets := make([]any, 0, len(ys))
	for _, yi := range ys {
		info.Y = append(info.Y, t.Header[yi])
		values := make([]any, 0, len(t.Rows))
		for rn, r := range t.Rows {
			cell := strings.TrimSpace(r[yi])
			if cell == "" {
				values = append(values, nil)
				continue
			}
			v, ok := parseNumber(cell)
			if !ok {
				return nil, plotInput{}, usageErr(fmt.Errorf("column %q row %d: %q is not a number", t.Header[yi], rn+2, cell))
			}
			if points {
				xv, _ := parseNumber(r[xi])
				values = append(values, map[string]any{"x": xv, "y": v})
				continue
			}
			values = append(values, v)
		}
		datasets = append(datasets, map[string]any{"label": t.Header[yi], "data": values})
	}
	data := map[string]any{"datasets": datasets}
	if !points {
		data["labels"] = labels
	}
	return data, info, nil
}

// inlineChartData builds {labels, datasets} from --labels/--data/--series.
func inlineChartData(labelsFlag string, dataFlags []string, seriesFlag string) (map[string]any, error) {
	labels := splitList(labelsFlag)
	if len(dataFlags) == 0 {
		return nil, usageErr(fmt.Errorf("--labels needs at least one --data series"))
	}
	names := splitList(seriesFlag)
	datasets := make([]any, 0, len(dataFlags))
	n := 0
	for i, d := range dataFlags {
		parts := splitList(d)
		values := make([]any, 0, len(parts))
		for _, p := range parts {
			v, ok := parseFinite(p)
			if !ok {
				return nil, usageErr(fmt.Errorf("--data %q: %q is not a number", d, p))
			}
			values = append(values, v)
		}
		if len(labels) > 0 && len(values) != len(labels) {
			return nil, usageErr(fmt.Errorf("--data %q has %d values for %d labels", d, len(values), len(labels)))
		}
		n = max(n, len(values))
		name := fmt.Sprintf("Series %d", i+1)
		if i < len(names) {
			name = names[i]
		} else if len(dataFlags) == 1 {
			name = "Data"
		}
		datasets = append(datasets, map[string]any{"label": name, "data": values})
	}
	if len(labels) == 0 {
		for i := 1; i <= n; i++ {
			labels = append(labels, strconv.Itoa(i))
		}
	}
	lab := make([]any, len(labels))
	for i, l := range labels {
		lab[i] = l
	}
	return map[string]any{"labels": lab, "datasets": datasets}, nil
}

func countPlot(body map[string]any) (datasets, points int) {
	data, _ := body["data"].(map[string]any)
	ds, _ := data["datasets"].([]any)
	for _, d := range ds {
		if m, ok := d.(map[string]any); ok {
			if vals, ok := m["data"].([]any); ok {
				points += len(vals)
			}
		}
	}
	return len(ds), points
}

func runPlot(cmd *cobra.Command, flags *rootFlags, o plotOptions, ds string, body map[string]any, info plotInput) error {
	hash := renderHashFor(chartPath, body)
	format := strings.ToLower(firstNonEmpty(anyString(body["format"]), "png"))
	res := plotResult{Hash: hash, Type: anyString(body["type"]), Format: format}
	res.Datasets, res.Points = countPlot(body)
	if len(info.Y) > 0 {
		res.Columns = &info
	}
	output := o.output
	if output == "" {
		if o.file != "" && o.file != "-" {
			output = strings.TrimSuffix(filepath.Base(o.file), filepath.Ext(o.file)) + "." + format
		} else {
			output = "chart-" + hash[:8] + "." + format
		}
	}
	ctx, cancel := workCtx(cmd, flags)
	defer cancel()
	if !o.share && !o.noReuse {
		if row, b, ok := findRender(ctx, cqStore(ctx), hash); ok {
			if output != "-" {
				if err := writeOutputFile(output, b); err != nil {
					return err
				}
			}
			logReuse(ctx, chartPath, "plot")
			res.Output, res.Bytes, res.SHA256, res.Reused = output, len(b), row.SHA256, true
			return emitPlot(cmd, flags, res, b, output)
		}
	}
	if ds == "local" {
		return notFoundErr(fmt.Errorf("no stored render for this chart (hash %s); run plot without --data-source local to render it (5 credits)", hash[:12]))
	}
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	ans, err := postRender(withCommand(ctx, "plot"), c, chartPath, body)
	if err != nil {
		return cqClassify(err)
	}
	res.Credits = creditsForPath(chartPath)
	if ans.JSON != nil {
		if s, ok := shareFromBody("chart", hash, ans.JSON); ok {
			res.Share = &s
			return emitPlot(cmd, flags, res, nil, "")
		}
		return apiErr(fmt.Errorf("/v1/chart answered with JSON instead of an image: %s", truncate(string(ans.JSON), 300)))
	}
	if output != "-" {
		if err := writeOutputFile(output, ans.Bytes); err != nil {
			return err
		}
	}
	res.Output, res.Bytes, res.SHA256 = output, len(ans.Bytes), sha256Hex(ans.Bytes)
	return emitPlot(cmd, flags, res, ans.Bytes, output)
}

func emitPlot(cmd *cobra.Command, flags *rootFlags, res plotResult, b []byte, output string) error {
	if output == "-" {
		_, err := cmd.OutOrStdout().Write(b)
		return err
	}
	if flags.quiet {
		return nil
	}
	if wantsHumanTable(cmd.OutOrStdout(), flags) {
		switch {
		case res.Share != nil:
			fmt.Fprintf(cmd.OutOrStdout(), "shared chart %s (expires %s, %d credits)\n  view:   %s\n  render: %s\n", res.Share.ID, res.Share.ExpiresAt, res.Credits, res.Share.ViewURL, res.Share.RenderURL)
		case res.Reused:
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d bytes) from the stored render, 0 credits\n", res.Output, res.Bytes)
		default:
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d bytes, %d credits)\n", res.Output, res.Bytes, res.Credits)
		}
		return nil
	}
	return printJSONFiltered(cmd.OutOrStdout(), res, flags)
}
