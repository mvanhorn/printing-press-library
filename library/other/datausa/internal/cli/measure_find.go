// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type catalogCube struct {
	Name        string         `json:"name"`
	Annotations map[string]any `json:"annotations"`
	Measures    []struct {
		Name string `json:"name"`
	} `json:"measures"`
	Dimensions []struct {
		Name        string `json:"name"`
		Type        string `json:"type"`
		Hierarchies []struct {
			Levels []struct {
				Name string `json:"name"`
			} `json:"levels"`
		} `json:"hierarchies"`
	} `json:"dimensions"`
}

type measureHit struct {
	Cube      string   `json:"cube"`
	Measure   string   `json:"measure"`
	Dataset   string   `json:"dataset"`
	TableID   string   `json:"table_id,omitempty"`
	Topic     string   `json:"topic,omitempty"`
	Subtopic  string   `json:"subtopic,omitempty"`
	GeoLevels []string `json:"geo_levels"`
	Example   string   `json:"example"`
}

type measureFindView struct {
	Query        string       `json:"query"`
	Level        string       `json:"level,omitempty"`
	CubesScanned int          `json:"cubes_scanned"`
	TotalMatches int          `json:"total_matches"`
	Truncated    bool         `json:"truncated,omitempty"`
	Matches      []measureHit `json:"matches"`
	Note         string       `json:"note,omitempty"`
}

func annotationString(a map[string]any, key string) string {
	if v, ok := a[key]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func newNovelMeasureFindCmd(flags *rootFlags) *cobra.Command {
	var flagLevel string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "find [text]",
		Short: "Find every cube that carries a measure, and which geography levels and dataset it covers.",
		Long: strings.Trim(`
Index the full Data USA cube catalog by measure name and list every cube whose
measure matches all words of the query, with its dataset, Census table ID,
geography levels, and a ready-to-run 'data' example. --level keeps only
cubes that expose that level.

Use this command to find which cubes hold a specific measure at a given geography level. Do NOT use this command for free-text catalog search across topics; use 'search' instead.`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli measure find "property value" --level County --agent
  datausa-pp-cli measure find wage --level State
  datausa-pp-cli measure find population --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "text=population"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			query := strings.ToLower(strings.TrimSpace(strings.Join(args, " ")))
			if query == "" && !(dryRunOK(flags) && requiredInputWaived()) {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("a measure text argument is required, e.g. 'measure find income'")))
			}
			if flagLimit < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must be at least 1")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "measure find")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := c.Get(ctx, "/tesseract/cubes", nil)
			if err != nil {
				return err
			}
			var schema struct {
				Cubes []catalogCube `json:"cubes"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				return fmt.Errorf("parsing cube catalog: %w", err)
			}
			words := strings.Fields(query)
			view := measureFindView{Query: query, Level: flagLevel, CubesScanned: len(schema.Cubes), Matches: []measureHit{}}
			for _, cube := range schema.Cubes {
				var geo, all []string
				for _, d := range cube.Dimensions {
					for _, h := range d.Hierarchies {
						for _, l := range h.Levels {
							all = append(all, l.Name)
							if d.Name == "Geography" {
								geo = append(geo, l.Name)
							}
						}
					}
				}
				if flagLevel != "" && !containsFold(all, flagLevel) {
					continue
				}
				for _, ms := range cube.Measures {
					name := strings.ToLower(ms.Name)
					if strings.HasSuffix(name, " moe") || !allWordsIn(words, name) {
						continue
					}
					drill := "Year"
					if flagLevel != "" {
						drill = matchFold(all, flagLevel) + ",Year"
					} else if len(geo) > 0 {
						drill = geo[0] + ",Year"
					}
					view.Matches = append(view.Matches, measureHit{
						Cube:      cube.Name,
						Measure:   ms.Name,
						Dataset:   annotationString(cube.Annotations, "dataset_name"),
						TableID:   annotationString(cube.Annotations, "table_id"),
						Topic:     annotationString(cube.Annotations, "topic"),
						Subtopic:  annotationString(cube.Annotations, "subtopic"),
						GeoLevels: dedupe(geo),
						Example:   fmt.Sprintf("datausa-pp-cli data --cube %q --drilldowns %q --measures %q --time Year.latest", cube.Name, drill, ms.Name),
					})
				}
			}
			sort.SliceStable(view.Matches, func(a, b int) bool {
				ea := strings.ToLower(view.Matches[a].Measure) == query
				eb := strings.ToLower(view.Matches[b].Measure) == query
				if ea != eb {
					return ea
				}
				return view.Matches[a].Cube < view.Matches[b].Cube
			})
			view.TotalMatches = len(view.Matches)
			if len(view.Matches) > flagLimit {
				view.Truncated = true
				view.Matches = view.Matches[:flagLimit]
				view.Note = fmt.Sprintf("showing %d of %d matching measures; pass --limit %d to see all", len(view.Matches), view.TotalMatches, view.TotalMatches)
			}
			if len(view.Matches) == 0 {
				view.Note = fmt.Sprintf("no measure in %d cubes matches %q", view.CubesScanned, query)
				if flagLevel != "" {
					view.Note += " at level " + flagLevel + "; retry without --level"
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := [][]string{}
				for _, h := range view.Matches {
					rows = append(rows, []string{h.Measure, h.Cube, h.Dataset, h.TableID})
				}
				if err := flags.printTable(cmd, []string{"MEASURE", "CUBE", "DATASET", "TABLE"}, rows); err != nil {
					return err
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), terminalText(cmd.ErrOrStderr(), view.Note))
				}
			} else {
				if view.Truncated && (flags.csv || flags.plain || flags.quiet) {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", terminalText(cmd.ErrOrStderr(), view.Note))
				}
				if err := flags.printJSON(cmd, view); err != nil {
					return err
				}
			}
			if len(view.Matches) == 0 {
				return notFoundErr(fmt.Errorf("%s", view.Note))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagLevel, "level", "", "Only cubes that expose this level, e.g. County, Place, State, PUMA")
	cmd.Flags().IntVar(&flagLimit, "limit", 25, "Maximum matches to return")
	return cmd
}

func allWordsIn(words []string, s string) bool {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '-' || r == '_' || r == '(' || r == ')' || r == '/' })
	for _, w := range words {
		found := false
		for _, f := range fields {
			if strings.HasPrefix(f, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func containsFold(list []string, s string) bool { return matchFold(list, s) != "" }

func matchFold(list []string, s string) string {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return v
		}
	}
	return ""
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
