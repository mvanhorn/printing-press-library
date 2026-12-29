// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newRequestCmd(flags))
	})
}

// parseParamFlags turns ["query=iphone", "page=2"] into a map.
func parseParamFlags(in []string) (map[string]string, error) {
	out := map[string]string{}
	for _, kv := range in {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, usageErr(fmt.Errorf("invalid --param %q: use name=value", kv))
		}
		out[k] = v
	}
	return out, nil
}

// checkEndpointParams reports missing required params (an error) and names
// the catalog does not list (a warning: the document may lag the API).
func checkEndpointParams(ep piloterrEndpoint, params map[string]string) (missing, unknown []string) {
	known := map[string]bool{"fields": true, "is_async": true, "soft_fail": true}
	for _, p := range ep.Params {
		known[p] = true
	}
	for _, r := range ep.Required {
		if strings.TrimSpace(params[r]) == "" {
			missing = append(missing, r)
		}
	}
	for k := range params {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	return missing, unknown
}

func newRequestCmd(flags *rootFlags) *cobra.Command {
	var flagParams []string
	var flagMaxAge, flagWaitTimeout string
	var flagAsync, flagWait bool

	cmd := &cobra.Command{
		Use:   "request <command-or-path>",
		Short: "Call any Piloterr GET endpoint, including the ones without a typed command",
		Long: `Call any of the Piloterr API's GET endpoints by path (/v2/fnac/search) or name
('fnac search'), with --param name=value for each query parameter. Required
parameters are checked against the API document, the credit price is printed
on stderr, the call is logged in history, and with --reuse a stored answer
for the same request is reused for free. --async starts a background job;
add --wait to poll it to the end.

Use 'piloterr-pp-cli cost <endpoint>' to see the price first and
'piloterr-pp-cli which <words>' to find a typed command.`,
		Example: strings.Trim(`
  piloterr-pp-cli request /v2/usage
  piloterr-pp-cli request /v2/fnac/search --param query=iphone --param page=2
  piloterr-pp-cli request 'leboncoin search' --param query=velo --reuse 24h --json
  piloterr-pp-cli request /v2/google/search --param query=piloterr --async --wait`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "path=/v2/usage",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "request")
			}
			target := strings.TrimSpace(strings.Join(args, " "))
			if target == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("request needs an endpoint path or name"))
			}
			ep, err := resolveEndpointArg(cmd.Root(), target)
			if err != nil {
				return err
			}
			if err := rejectNonJSONEndpoint(ep); err != nil {
				return err
			}
			params, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			missing, unknown := checkEndpointParams(ep, params)
			if len(missing) > 0 {
				return missingParamsErr(ep, missing)
			}
			if len(unknown) > 0 {
				warnf(cmd.ErrOrStderr(), "%s does not list parameter(s) %s; sending them anyway", ep.Path, strings.Join(unknown, ", "))
			}
			if flagWait && !flagAsync {
				return usageErr(fmt.Errorf("--wait needs --async"))
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			var waitTimeout time.Duration
			if flagWait {
				if waitTimeout, err = parseWaitTimeout(flagWaitTimeout); err != nil {
					return err
				}
			}
			if flagAsync {
				params["is_async"] = "true"
				maxAge = 0
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			call, err := callPiloterr(ctx, c, ep.Path, params, maxAge, "request")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !flags.quiet {
				switch {
				case call.CacheHit:
					fmt.Fprintf(cmd.ErrOrStderr(), "%s: reused the answer stored at %s (0 credits)\n", ep.Path, call.At)
				case ep.Credits < 0:
					fmt.Fprintf(cmd.ErrOrStderr(), "%s: price not published\n", ep.Path)
				default:
					fmt.Fprintf(cmd.ErrOrStderr(), "%s: %d credit(s)\n", ep.Path, call.Credits)
				}
			}
			if flagWait {
				m, perr := decodeObject(call.Data)
				if perr != nil {
					return apiErr(perr)
				}
				id := firstNonEmpty(jsonString(m, "job_id"), jsonString(m, "id"))
				if id == "" {
					return apiErr(fmt.Errorf("%s did not return a job_id for the async call", ep.Path))
				}
				job, werr := waitForJob(ctx, c, id, "request", 2*time.Second, waitTimeout, flags.quiet, cmd.ErrOrStderr())
				if werr != nil && !errors.Is(werr, errJobWaitTimeout) {
					return classifyAPIError(cmd.OutOrStdout(), werr, flags)
				}
				if err := printJSONFiltered(cmd.OutOrStdout(), job, flags); err != nil {
					return err
				}
				if errors.Is(werr, errJobWaitTimeout) {
					return apiErr(fmt.Errorf("job %s still %s after %s; run 'piloterr-pp-cli wait %s'", id, job.Status, waitTimeout, id))
				}
				return jobOutcomeErr(job)
			}
			return printJSONFiltered(cmd.OutOrStdout(), call.Data, flags)
		},
	}
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Query parameter as name=value (repeatable)")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "0", "Reuse a stored answer for the same request this recent, e.g. 24h (0 always calls the API)")
	cmd.Flags().BoolVar(&flagAsync, "async", false, "Start a background job and print its job_id (see the wait command)")
	cmd.Flags().BoolVar(&flagWait, "wait", false, "With --async, poll the job until it finishes and print it")
	cmd.Flags().StringVar(&flagWaitTimeout, "wait-timeout", "10m", "With --wait, stop polling after this long")
	return cmd
}
