// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"
)

type measureFailure struct {
	Measure string `json:"measure"`
	Level   string `json:"level"`
	Error   string `json:"error"`
}

type placeFacts struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Level   string             `json:"level"`
	Values  map[string]any     `json:"values"`
	Years   map[string]int     `json:"years"`
	Sources map[string]string  `json:"sources"`
	Missing []string           `json:"missing,omitempty"`
	numbers map[string]float64 `json:"-"`
}

// collectFacts fetches the latest value of each measure for every place,
// grouping places by level so each (measure, level) pair is one API call.
func collectFacts(cmd *cobra.Command, flags *rootFlags, places []placeRef, measures []headlineMeasure) ([]*placeFacts, []measureFailure, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := boundCtx(cmd.Context(), flags)
	defer cancel()
	facts := make([]*placeFacts, len(places))
	byLevel := map[string][]string{}
	var levelOrder []string
	for i, p := range places {
		facts[i] = &placeFacts{ID: p.ID, Name: p.Name, Level: p.Level, Values: map[string]any{}, Years: map[string]int{}, Sources: map[string]string{}, numbers: map[string]float64{}}
		if _, ok := byLevel[p.Level]; !ok {
			levelOrder = append(levelOrder, p.Level)
		}
		byLevel[p.Level] = append(byLevel[p.Level], p.ID)
	}
	var failures []measureFailure
	for _, m := range measures {
		for _, level := range levelOrder {
			vals, err := latestValues(ctx, c, m, level, byLevel[level])
			if err != nil {
				failures = append(failures, measureFailure{Measure: m.Key, Level: level, Error: err.Error()})
				continue
			}
			for _, f := range facts {
				if f.Level != level {
					continue
				}
				if v, ok := vals[f.ID]; ok {
					f.Values[m.Key] = round(v.Value, 4)
					f.numbers[m.Key] = v.Value
					f.Years[m.Key] = v.Year
					f.Sources[m.Key] = m.Cube
				}
			}
		}
	}
	for _, f := range facts {
		for _, m := range measures {
			if _, ok := f.Values[m.Key]; !ok {
				f.Values[m.Key] = nil
				f.Missing = append(f.Missing, m.Key)
			}
		}
	}
	return facts, failures, nil
}

type placeProfileView struct {
	Place         *placeFacts      `json:"place"`
	FetchFailures []measureFailure `json:"fetch_failures,omitempty"`
}

func newNovelPlaceProfileCmd(flags *rootFlags) *cobra.Command {
	var flagLevel string

	cmd := &cobra.Command{
		Use:   "profile [name]",
		Short: "Headline facts for one place: population, median household income, median property value and wage Gini, latest year.",
		Long: strings.Trim(`
Resolve one place (name or GEOID) and merge the latest ACS 5-year values for
population, median household income, median property value and wage Gini
into one record. Each value carries its year and source cube.

Use this command for a single place's headline facts. Do NOT use it to put several places side by side; use 'place compare' instead.`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli place profile "Seattle, WA" --agent
  datausa-pp-cli place profile Texas --level state
  datausa-pp-cli place profile 16000US5363000 --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "name=Seattle"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			name := strings.TrimSpace(strings.Join(args, " "))
			if name == "" && !(dryRunOK(flags) && requiredInputWaived()) {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("a place name or GEOID argument is required, e.g. 'place profile Seattle'")))
			}
			if flagLevel != "" {
				if _, err := lookupGeoLevel(flagLevel); err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(err))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "place profile")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			ref, err := resolvePlace(ctx, c, name, flagLevel)
			cancel()
			if err != nil {
				return err
			}
			facts, failures, err := collectFacts(cmd, flags, []placeRef{ref}, headlineMeasures)
			if err != nil {
				return err
			}
			if len(failures) == len(headlineMeasures) {
				return apiErr(fmt.Errorf("every measure query failed; first error: %s", failures[0].Error))
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d measure queries failed; see fetch_failures\n", len(failures), len(headlineMeasures))
			}
			view := placeProfileView{Place: facts[0], FetchFailures: failures}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := [][]string{}
				for _, m := range headlineMeasures {
					v := "n/a"
					if n, ok := facts[0].numbers[m.Key]; ok {
						v = fmt.Sprintf("%s (%d)", formatNumber(n), facts[0].Years[m.Key])
					}
					rows = append(rows, []string{m.Label, v})
				}
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s [%s %s]\n", terminalText(out, facts[0].Name), terminalText(out, facts[0].Level), terminalText(out, facts[0].ID))
				return flags.printTable(cmd, []string{"MEASURE", "VALUE (YEAR)"}, rows)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&flagLevel, "level", "", "Resolve the name at one geography level: place, county, msa, state, congressional-district or nation")
	return cmd
}

func formatNumber(v float64) string {
	if v != float64(int64(v)) && v > -1000 && v < 1000 {
		return fmt.Sprintf("%.4g", v)
	}
	s := fmt.Sprintf("%d", int64(math.Round(v)))
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
