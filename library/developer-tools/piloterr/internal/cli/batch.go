// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
	})
}

type batchItem struct {
	Input    string          `json:"input"`
	OK       bool            `json:"ok"`
	Credits  int             `json:"credits"`
	CacheHit bool            `json:"cache_hit"`
	Skipped  bool            `json:"skipped,omitempty"`
	Error    string          `json:"error,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
}

type batchView struct {
	Endpoint      string         `json:"endpoint"`
	InputParam    string         `json:"input_param"`
	Inputs        int            `json:"inputs"`
	Succeeded     int            `json:"succeeded"`
	Failed        int            `json:"failed"`
	Skipped       int            `json:"skipped"`
	Reused        int            `json:"reused"`
	Credits       int            `json:"credits"`
	Estimated     int            `json:"estimated_credits"`
	Results       []batchItem    `json:"results"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

// maxBatchInputs bounds one run (memory and accidental spend).
const maxBatchInputs = 10000

// batchInputParam picks the parameter each input fills: --input-param, else
// query when the endpoint has one, else its single required parameter.
func batchInputParam(ep piloterrEndpoint, flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	for _, p := range ep.Params {
		if p == "query" {
			return "query", nil
		}
	}
	if len(ep.Required) == 1 {
		return ep.Required[0], nil
	}
	return "", usageErr(fmt.Errorf("%s has no query parameter; name the one each input fills with --input-param", ep.Path))
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var flagFrom, flagInputParam, flagMaxAge string
	var flagParams []string
	var flagConcurrency, flagMaxCredits int
	var flagNoData bool

	cmd := &cobra.Command{
		Use:   "batch <command-or-path> [input...]",
		Short: "Run one Piloterr endpoint over a list of inputs with bounded concurrency and a credit cap",
		Long: `Call one endpoint once per input (queries, URLs, ASINs, domains...), --concurrency
at a time. Inputs come from the arguments after the endpoint or from --from
(a file, or - for stdin). Each input fills the endpoint's query parameter
(or --input-param); --param adds fixed parameters to every call.

Before any call, the credits for inputs not already answered within --reuse
are estimated; with --max-credits the batch refuses to start above the cap
and stops once the spend reaches it. Answers are stored as they arrive, so
running the same batch again after an interruption only pays for the inputs
that were not done yet. A bad key, rate limit or empty balance stops the batch.`,
		Example: strings.Trim(`
  piloterr-pp-cli batch 'google search' 'web scraping api' 'serp api' --param gl=us --json
  piloterr-pp-cli batch 'amazon product' --from asins.txt --param domain=fr --max-credits 20000
  cat domains.txt | piloterr-pp-cli batch 'website technology' --from - --concurrency 5 --no-data`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "endpoint=google search-autocomplete;input=piloterr;--max-credits=200",
			"mcp:read-flags": "from",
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
				return usageErr(fmt.Errorf("batch needs an endpoint and inputs"))
			}
			ep, err := resolveEndpointArg(cmd.Root(), args[0])
			if err != nil {
				return err
			}
			if err := rejectNonJSONEndpoint(ep); err != nil {
				return err
			}
			inputs := make([]string, 0)
			seen := map[string]bool{}
			for _, a := range args[1:] {
				if a = strings.TrimSpace(a); a != "" && !seen[a] {
					seen[a] = true
					inputs = append(inputs, a)
				}
			}
			if flagFrom != "" {
				more, err := readInputList(flagFrom, cmd.InOrStdin())
				if err != nil {
					return err
				}
				for _, a := range more {
					if !seen[a] {
						seen[a] = true
						inputs = append(inputs, a)
					}
				}
			}
			if len(inputs) > maxBatchInputs {
				return usageErr(fmt.Errorf("%d inputs: batch takes at most %d per run; split the list", len(inputs), maxBatchInputs))
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("no inputs: pass them after the endpoint or with --from"))
			}
			inputParam, err := batchInputParam(ep, flagInputParam)
			if err != nil {
				return err
			}
			fixed, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			if flagConcurrency < 1 || flagConcurrency > 20 {
				return usageErr(fmt.Errorf("--concurrency must be between 1 and 20"))
			}
			if flagMaxCredits < 0 {
				return usageErr(fmt.Errorf("--max-credits must be 0 or more (0 means no cap)"))
			}
			if flagMaxCredits > 0 && ep.Credits < 0 {
				return usageErr(fmt.Errorf("%s has no published price, so --max-credits cannot be enforced; drop it or check the price first", ep.Path))
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			if cliutil.IsDogfoodEnv() {
				inputs = inputs[:1]
			}
			paramsFor := func(in string) map[string]string {
				p := make(map[string]string, len(fixed)+1)
				for k, v := range fixed {
					p[k] = v
				}
				p[inputParam] = in
				return p
			}
			if missing, _ := checkEndpointParams(ep, paramsFor("x")); len(missing) > 0 {
				return missingParamsErr(ep, missing)
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			price := max(ep.Credits, 0)
			view := batchView{Endpoint: ep.Path, InputParam: inputParam, Inputs: len(inputs), Results: make([]batchItem, len(inputs))}
			db := piloterrStore(ctx)
			if db != nil && maxAge > 0 {
				for _, in := range inputs {
					if _, _, hit := cachedBody(ctx, db, requestKey(ep.Path, paramsFor(in)), maxAge); !hit {
						view.Estimated += price
					}
				}
			} else {
				view.Estimated = price * len(inputs)
			}
			if flagMaxCredits > 0 && view.Estimated > flagMaxCredits {
				return usageErr(fmt.Errorf("estimated %d credits (%d inputs at %d each, minus stored answers) is above --max-credits %d; raise the cap or trim the inputs",
					view.Estimated, len(inputs), price, flagMaxCredits))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Credit cap: each input reserves its price (0 when a stored answer
			// will be reused) before its call and settles to the real cost after.
			// When the cap is full but calls are still in flight, wait for them:
			// a cache hit or failure refunds its reservation.
			var capMu sync.Mutex
			capCond := sync.NewCond(&capMu)
			reserved, inflight := 0, 0
			reserve := func(cost int) bool {
				if flagMaxCredits <= 0 {
					return true
				}
				capMu.Lock()
				defer capMu.Unlock()
				for reserved+cost > flagMaxCredits {
					if inflight == 0 {
						return false
					}
					capCond.Wait()
				}
				reserved += cost
				inflight++
				return true
			}
			settle := func(cost, actual int) {
				if flagMaxCredits <= 0 {
					return
				}
				capMu.Lock()
				reserved += actual - cost
				inflight--
				capMu.Unlock()
				capCond.Broadcast()
			}
			var fatalOnce sync.Once
			var fatal error
			runCtx, stop := context.WithCancel(ctx)
			defer stop()
			next := make(chan int)
			var wg sync.WaitGroup
			for w := 0; w < min(flagConcurrency, len(inputs)); w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := range next {
						in := inputs[i]
						if runCtx.Err() != nil {
							view.Results[i] = batchItem{Input: in, Skipped: true, Error: "batch stopped before this input"}
							continue
						}
						// A stored answer is used as is: it costs nothing and needs no
						// reservation, so the cap cannot be crossed by a second lookup.
						call, reused := reuseStored(runCtx, ep.Path, paramsFor(in), maxAge, "batch")
						var err error
						if !reused {
							if !reserve(price) {
								view.Results[i] = batchItem{Input: in, Skipped: true, Error: "skipped: --max-credits reached"}
								continue
							}
							if runCtx.Err() != nil {
								settle(price, 0)
								view.Results[i] = batchItem{Input: in, Skipped: true, Error: "batch stopped before this input"}
								continue
							}
							call, err = callPiloterr(runCtx, c, ep.Path, paramsFor(in), 0, "batch")
							settle(price, call.Credits)
						}
						item := batchItem{Input: in, Credits: call.Credits, CacheHit: call.CacheHit}
						if err != nil {
							item.Error = apiErrorText(err)
							if isFatalAPIError(err) {
								fatalOnce.Do(func() { fatal = err; stop() })
							}
						} else {
							item.OK = true
							if !flagNoData {
								item.Data = call.Data
							}
						}
						view.Results[i] = item
					}
				}()
			}
			for i := range inputs {
				next <- i
			}
			close(next)
			wg.Wait()
			for _, r := range view.Results {
				view.Credits += r.Credits
				switch {
				case r.OK:
					view.Succeeded++
					if r.CacheHit {
						view.Reused++
					}
				case r.Skipped:
					view.Skipped++
				default:
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.Input, Error: r.Error})
				}
			}
			if view.Failed+view.Skipped > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d inputs failed and %d were skipped; %d succeeded (%d credits spent)",
					view.Failed, view.Inputs, view.Skipped, view.Succeeded, view.Credits)
			}
			rows := make([]map[string]any, 0, len(view.Results))
			for _, r := range view.Results {
				rows = append(rows, map[string]any{"input": truncate(r.Input, 50), "ok": r.OK, "credits": r.Credits,
					"cache_hit": r.CacheHit, "error": truncate(r.Error, 60)})
			}
			if err := emitResult(cmd, flags, view, rows, ""); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if view.Succeeded == 0 {
				return apiErr(fmt.Errorf("no input succeeded"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagFrom, "from", "", "File with one input per line, or - for stdin")
	cmd.Flags().StringVar(&flagInputParam, "input-param", "", "Parameter each input fills (default: query, else the endpoint's only required parameter)")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Fixed parameter for every call, name=value (repeatable)")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 3, "Calls in flight at once (1-20)")
	cmd.Flags().IntVar(&flagMaxCredits, "max-credits", 0, "Refuse to start, and stop, above this many credits (0 = no cap)")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "24h", "Reuse stored answers this recent, so a rerun only pays for unfinished inputs (0 always calls)")
	cmd.Flags().BoolVar(&flagNoData, "no-data", false, "Leave each answer out of the output (status and credits only)")
	return cmd
}
