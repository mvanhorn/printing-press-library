// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/cliutil"

	"github.com/spf13/cobra"
)

type tallyBucket struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

type tallyView struct {
	Result        string        `json:"result"`
	Query         string        `json:"query,omitempty"`
	By            string        `json:"by"`
	Total         int64         `json:"total"`
	Buckets       []tallyBucket `json:"buckets"`
	Unmatched     int64         `json:"unmatched"`
	ValuesChecked int           `json:"values_checked"`
	ValuesSkipped int           `json:"values_skipped,omitempty"`
	FetchFailures []string      `json:"fetch_failures,omitempty"`
	Complete      bool          `json:"complete"`
	Note          string        `json:"note,omitempty"`
}

func newNovelTallyCmd(flags *rootFlags) *cobra.Command {
	var flagQuery string
	var flagBy string
	var flagValues string
	var flagMaxValues int
	var flagIncludeZero bool

	cmd := &cobra.Command{
		Use:   "tally [result]",
		Short: "Count matches for a query broken down by every value of a facet field such as library_strategy or instrument_platform.",
		Long: `Count matches for a query broken down by every value of a facet field.

The ENA Portal API has no facet endpoint. tally reads the field's controlled
vocabulary (or the values you pass with --values), runs one count per value,
and reports the remainder that matched none of them.`,
		Example: strings.Trim(`
  ebi-ena-pp-cli tally read_run --query 'tax_tree(9606)' --by library_layout --agent
  ebi-ena-pp-cli tally read_run --query 'tax_tree(10090)' --by instrument_platform
  ebi-ena-pp-cli tally read_run --by library_layout --values PAIRED,SINGLE`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "result=read_run;--query=tax_tree(9606);--by=library_layout"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("result type is required (for example read_run, sample, study)"))
			}
			if strings.TrimSpace(flagBy) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--by <field> is required (for example library_strategy)"))
			}
			if !enaFieldNameRe.MatchString(strings.TrimSpace(flagBy)) {
				return usageErr(fmt.Errorf("--by %q is not a field name (letters, digits and underscores only)", flagBy))
			}
			flagBy = strings.TrimSpace(flagBy)
			if flagMaxValues < 0 {
				return usageErr(fmt.Errorf("--max-values must be 0 (all values) or a positive number"))
			}
			result := strings.TrimSpace(args[0])
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tally")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			values := splitCSVArg(flagValues)
			if len(values) == 0 {
				rows, err := enaGetRows(ctx, c, "/controlledVocab", map[string]string{"field": flagBy})
				if err != nil {
					if isHTTPStatus(err, 400) {
						return usageErr(fmt.Errorf("field %q has no controlled vocabulary; pass --values a,b,c", flagBy))
					}
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				for _, r := range rows {
					if v := rowString(r, "value"); v != "" {
						values = append(values, v)
					}
				}
				if len(values) == 0 {
					// ENA answers 200 with [] for free-text fields such as country.
					return usageErr(fmt.Errorf("field %q has no controlled vocabulary; pass --values a,b,c", flagBy))
				}
			}
			for _, v := range values {
				if strings.Contains(v, `"`) {
					return usageErr(fmt.Errorf("value %q contains a double quote, which ENA queries cannot express", v))
				}
			}
			maxValues := flagMaxValues
			if maxValues == 0 {
				maxValues = len(values)
			}
			if cliutil.IsDogfoodEnv() && maxValues > 6 {
				maxValues = 6
			}
			view := tallyView{Result: result, Query: flagQuery, By: flagBy, Buckets: []tallyBucket{}}
			if len(values) > maxValues {
				view.ValuesSkipped = len(values) - maxValues
				values = values[:maxValues]
			}
			total, err := enaCount(ctx, c, result, flagQuery)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			view.Total = total

			type res struct {
				value string
				n     int64
				err   error
			}
			out := make([]res, len(values))
			sem := make(chan struct{}, 6)
			var wg sync.WaitGroup
			for i, v := range values {
				wg.Add(1)
				go func(i int, v string) {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
					case <-ctx.Done():
						out[i] = res{v, 0, ctx.Err()}
						return
					}
					defer func() { <-sem }()
					term := fmt.Sprintf(`%s="%s"`, flagBy, v)
					q := term
					if strings.TrimSpace(flagQuery) != "" {
						q = "(" + flagQuery + ") AND " + term
					}
					n, err := enaCount(ctx, c, result, q)
					out[i] = res{v, n, err}
				}(i, v)
			}
			wg.Wait()
			if ctx.Err() != nil {
				return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("tally stopped before all counts finished (raise --timeout): %w", ctx.Err()), flags)
			}
			var sum int64
			for _, r := range out {
				if r.err != nil {
					view.FetchFailures = append(view.FetchFailures, fmt.Sprintf("%s: %v", r.value, r.err))
					continue
				}
				view.ValuesChecked++
				sum += r.n
				if r.n == 0 && !flagIncludeZero {
					continue
				}
				view.Buckets = append(view.Buckets, tallyBucket{Value: r.value, Count: r.n})
			}
			sort.SliceStable(view.Buckets, func(i, j int) bool { return view.Buckets[i].Count > view.Buckets[j].Count })
			view.Unmatched = total - sum
			view.Complete = view.ValuesSkipped == 0 && len(view.FetchFailures) == 0
			var notes []string
			if !view.Complete {
				notes = append(notes, "partial tally: some facet values were not counted, so unmatched includes records from uncounted values and the ranking may miss large buckets")
			}
			if view.Unmatched < 0 {
				// Multi-valued fields can count one record under several values.
				notes = append(notes, "bucket counts overlap (a record can carry several values), so unmatched is not meaningful")
				view.Unmatched = 0
			}
			view.Note = strings.Join(notes, "; ")
			if view.ValuesSkipped > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: counted the first %d values; %d more skipped (raise --max-values)\n", len(values), view.ValuesSkipped)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d counts failed; unmatched is computed over the remaining %d values\n", len(view.FetchFailures), len(values), view.ValuesChecked)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "value", "count")
		},
	}
	cmd.Flags().StringVar(&flagQuery, "query", "", `ENA query to scope the counts, e.g. 'tax_tree(9606) AND first_public>=2024-01-01'`)
	cmd.Flags().StringVar(&flagBy, "by", "", "Facet field to break down by, e.g. library_strategy, library_layout, instrument_platform")
	cmd.Flags().StringVar(&flagValues, "values", "", "Comma-separated values to count instead of the field's controlled vocabulary")
	cmd.Flags().IntVar(&flagMaxValues, "max-values", 0, "Maximum number of facet values to count, one API call each (0 = every value; raise --timeout for large facets)")
	cmd.Flags().BoolVar(&flagIncludeZero, "include-zero", false, "Keep values with zero matches in the output")
	return cmd
}
