// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed
// pp:novel-static-reference

package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
)

// workflowCosts prices the novel commands per input, as a min-max range,
// from the endpoint prices they chain.
var workflowCosts = map[string]struct {
	Min, Max int
	Note     string
}{
	"fetch":       {100, 700, "crawler 100, plus rendering 200 and WebUnlocker 300 only when a cheaper rung fails (600 at most); +100 with --probe"},
	"enrich":      {100, 700, "company 100, linkedin 100, crunchbase 200, trustpilot 100, technology 100, whois 100; all six by default (700)"},
	"serp-pages":  {400, 2200, "per query with --top 3: 1 search (100) plus 3 fetches of 100 to 600 credits each, +100 each with --probe"},
	"serp-track":  {100, 100, "one Google search per query"},
	"price-track": {100, 300, "Amazon 100 (+100 with --offers), Walmart 200, eBay 300"},
}

type costView struct {
	Target          string `json:"target"`
	Kind            string `json:"kind"`
	Path            string `json:"path,omitempty"`
	Summary         string `json:"summary,omitempty"`
	PriceKnown      bool   `json:"price_known"`
	CreditsPerCall  int    `json:"credits_per_call"`
	CreditsPerMax   int    `json:"credits_per_call_max"`
	Count           int    `json:"count"`
	Cached          int    `json:"cached"`
	Billable        int    `json:"billable"`
	TotalCredits    int    `json:"total_credits"`
	TotalCreditsMax int    `json:"total_credits_max"`
	Note            string `json:"note,omitempty"`
	Balance         *int64 `json:"balance,omitempty"`
	Covered         *bool  `json:"covered,omitempty"`
	RemainingAfter  *int64 `json:"remaining_after,omitempty"`
}

// readInputList reads one input per line from a file or "-" (stdin),
// skipping blanks and # comments and keeping the first of duplicates.
func readInputList(src string, stdin io.Reader) ([]string, error) {
	var r io.Reader
	if src == "-" {
		r = stdin
	} else {
		if cliutil.IsMCPChildEnv() {
			return nil, usageErr(fmt.Errorf("reading a local input file (--from) is not available through MCP; pass the inputs as arguments"))
		}
		f, err := os.Open(filepath.Clean(src))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading %q: %w", src, err))
		}
		defer f.Close()
		r = f
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || seen[line] {
			continue
		}
		if len(out) >= maxBatchInputs {
			return nil, usageErr(fmt.Errorf("more than %d inputs; split the list", maxBatchInputs))
		}
		seen[line] = true
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading inputs: %w", err)
	}
	return out, nil
}

func newNovelCostCmd(flags *rootFlags) *cobra.Command {
	var flagCount int
	var flagFrom, flagMaxAge string
	var flagBalance bool

	cmd := &cobra.Command{
		Use:   "cost <command-or-path>",
		Short: "See how many credits a command or a batch will cost before running it, and whether your balance covers it.",
		Long: `Estimate credits from the published price of every Piloterr GET endpoint
(the full catalog, not only the typed commands) times the number of inputs.
Name the target as a command ('google search', 'linkedin company-info'), an
API path (/v2/fnac/search) or a workflow (fetch, enrich, 'serp pages',
'serp track', 'price track'; priced as a range).

With --from, inputs already answered within --reuse (same query, stored
locally) are free and left out of the total. --balance reads the remaining
credits from the free usage endpoint and says whether they cover the run.

Use this command to estimate credits before running a command or batch. Do
NOT use this command to report credits already spent; use 'history' instead.`,
		Example: strings.Trim(`
  piloterr-pp-cli cost 'google search' --count 50 --balance
  piloterr-pp-cli cost 'linkedin company-info' --count 100 --balance
  piloterr-pp-cli cost /v2/website/crawler --from urls.txt --json
  piloterr-pp-cli cost enrich --count 20`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "computed",
			"pp:happy-args":  "target=google search;--count=50",
			"mcp:read-flags": "from",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cost")
			}
			target := strings.TrimSpace(strings.Join(args, " "))
			if target == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("cost needs a command, API path or workflow to price"))
			}
			if flagCount < 0 {
				return usageErr(fmt.Errorf("--count must be 0 or more"))
			}
			if flagFrom != "" && cmd.Flags().Changed("count") {
				return usageErr(fmt.Errorf("use --count or --from, not both"))
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			view := costView{Target: target, Count: flagCount}
			var inputs []string
			if flagFrom != "" {
				inputs, err = readInputList(flagFrom, cmd.InOrStdin())
				if err != nil {
					return err
				}
				view.Count = len(inputs)
			}
			if wf, ok := workflowCosts[normEndpointName(target)]; ok {
				view.Kind, view.PriceKnown, view.Note = "workflow", true, wf.Note
				view.CreditsPerCall, view.CreditsPerMax = wf.Min, wf.Max
			} else {
				ep, err := resolveEndpointArg(cmd.Root(), target)
				if err != nil {
					return err
				}
				view.Kind, view.Path, view.Summary = "endpoint", ep.Path, ep.Summary
				view.PriceKnown = ep.Credits >= 0
				if view.PriceKnown {
					view.CreditsPerCall, view.CreditsPerMax = ep.Credits, ep.Credits
				} else {
					view.Note = "the API document gives no price for this endpoint"
				}
				if len(inputs) > 0 && maxAge > 0 {
					param, perr := batchInputParam(ep, "")
					if db := piloterrStoreIfPresent(cmd.Context()); db != nil && perr == nil {
						for _, in := range inputs {
							if _, _, hit := cachedBody(cmd.Context(), db, requestKey(ep.Path, map[string]string{param: in}), maxAge); hit {
								view.Cached++
							}
						}
					}
				}
			}
			view.Billable = view.Count - view.Cached
			view.TotalCredits = view.Billable * view.CreditsPerCall
			view.TotalCreditsMax = view.Billable * view.CreditsPerMax
			if flagBalance {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				bal, err := fetchRemainingCredits(cmd.Context(), c, "cost")
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				view.Balance = &bal
				if view.PriceKnown {
					covered := bal >= int64(view.TotalCreditsMax)
					after := bal - int64(view.TotalCreditsMax)
					view.Covered, view.RemainingAfter = &covered, &after
				}
			}
			rows := []map[string]any{toRow(view, "target", "kind", "path", "credits_per_call", "count", "cached", "total_credits", "total_credits_max", "balance", "covered")}
			return emitResult(cmd, flags, view, rows, "")
		},
	}
	cmd.Flags().IntVar(&flagCount, "count", 1, "Number of calls or inputs to price")
	cmd.Flags().StringVar(&flagFrom, "from", "", "File with one input per line (or - for stdin); counts inputs and skips cached ones")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "24h", "With --from, inputs answered this recently count as free")
	cmd.Flags().BoolVar(&flagBalance, "balance", false, "Compare with the remaining credits (free usage call)")
	return cmd
}
