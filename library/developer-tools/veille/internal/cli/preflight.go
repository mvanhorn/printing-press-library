// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/client"
)

type preflightView struct {
	costPlan
	Remaining      *int64           `json:"remaining,omitempty"`
	Fits           *bool            `json:"fits,omitempty"`
	Shortfall      int64            `json:"shortfall,omitempty"`
	RenewalDate    string           `json:"renewal_date,omitempty"`
	Quotas         map[string]int64 `json:"quotas,omitempty"`
	OverQuota      []string         `json:"over_quota,omitempty"`
	PerMinute      int64            `json:"rate_limit_per_minute,omitempty"`
	MinutesAtLimit float64          `json:"minutes_at_rate_limit,omitempty"`
	Engine         *engineHealth    `json:"engine,omitempty"`
	Note           string           `json:"note,omitempty"`
}

// engineHealth is the last hour of GET /v1/stats for the endpoint a run
// will call (a plan feature; absent when the key's plan lacks it).
type engineHealth struct {
	Health          string  `json:"health"`
	SuccessRate     float64 `json:"success_rate"`
	AvgResponseTime int     `json:"avg_response_time_ms"`
	Window          string  `json:"window,omitempty"`
}

// fetchEngineHealth reads /v1/stats for an endpoint path; any error
// (including the 403 of plans without stats) returns nil.
func fetchEngineHealth(ctx context.Context, c *client.Client, path string) *engineHealth {
	data, err := c.GetNoCache(withCommand(ctx, "preflight"), "/v1/stats", map[string]string{"path": path})
	if err != nil {
		return nil
	}
	m, err := decodeObject(data)
	if err != nil || jsonString(m, "health") == "" {
		return nil
	}
	h := &engineHealth{Health: jsonString(m, "health"), Window: jsonString(m, "window")}
	if v, ok := anyFloat(m["success_rate"]); ok {
		h.SuccessRate = v
	}
	if v, ok := anyFloat(m["avg_response_time_ms"]); ok {
		h.AvgResponseTime = int(v)
	}
	return h
}

func newNovelPreflightCmd(flags *rootFlags) *cobra.Command {
	var flagColumn, flagReuseWithin string
	var flagValues []string
	var flagCertTransparency bool

	cmd := &cobra.Command{
		Use:   "preflight [kind] [file...]",
		Short: "Check whether a planned list fits the remaining credits and key quotas before running it",
		Long: `Use this command to check whether a planned list fits the remaining credits
and quotas before running it. Do NOT use this command to report credits
already spent; use 'spend' instead.

preflight reads the list the way batch and clean would (a CSV/TSV column,
a plain list, "-" for stdin, or --value), drops duplicates and values that
cannot be valid, counts answers stored within --reuse-within that would be
reused for free, and prices the remaining calls (email 3, emailq 5, phone 1,
ip 2, domain 2, vat 1, iban 1). It then reads GET /v1/usage (free) for the
remaining balance, the key's daily/weekly/monthly quotas and its rate limit,
plus GET /v1/stats (free; plans with engine statistics) for the health of
the endpoint, and says whether the run fits. No check is called. --data-source local skips
the usage call and only prices the list.`,
		Example: strings.Trim(`
  veille-pp-cli preflight emailq --value jane.doe@example.com --json
  veille-pp-cli preflight emailq leads.csv --column email --json
  veille-pp-cli preflight vat vendors.csv --column vat_number
  veille-pp-cli preflight ip --value 8.8.8.8 --value 1.1.1.1 --data-source local`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "kind=emailq;--value=jane.doe@example.com",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "preflight")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("preflight needs a kind (%s) and a list", strings.Join(kindNames, ", ")))
			}
			kind, err := lookupKind(args[0])
			if err != nil {
				return err
			}
			maxAge, err := parseMaxAge("reuse-within", flagReuseWithin, flags.noCache)
			if err != nil {
				return err
			}
			values, _, err := readValues(cmd, args[1:], flagValues, flagColumn, kind.Name)
			if err != nil {
				return err
			}
			if len(values) == 0 {
				return usageErr(fmt.Errorf("no values to price: pass a file, - for stdin, or --value"))
			}
			extra := map[string]string{}
			if flagCertTransparency && kind.Name == "domain" {
				extra["certificate_transparency"] = "true"
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			view := preflightView{costPlan: planCost(ctx, kind.Name, values, extra, maxAge)}
			if flags.dataSource != "local" {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				u, err := fetchUsage(ctx, c, "preflight")
				switch {
				case err != nil && flags.dataSource == "live":
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				case err != nil:
					view.Note = "live balance unavailable (" + apiErrorText(err) + "); showing the cost only"
				default:
					rem := u.Remaining
					fits := int64(view.Credits) <= rem
					view.Remaining, view.Fits, view.RenewalDate = &rem, &fits, u.RenewalDate
					if !fits {
						view.Shortfall = int64(view.Credits) - rem
					}
					view.Quotas = u.Quotas
					for _, period := range []string{"daily", "weekly", "monthly", "total"} {
						if q, ok := u.Quotas[period]; ok && q > 0 && int64(view.Credits) > q {
							view.OverQuota = append(view.OverQuota, period)
						}
					}
					if len(view.OverQuota) > 0 {
						f := false
						view.Fits = &f
					}
					view.Engine = fetchEngineHealth(ctx, c, kind.Path)
					view.PerMinute = u.PerMinute
					if u.PerMinute > 0 && view.ToCall > 0 {
						view.MinutesAtLimit = math.Ceil(float64(view.ToCall)/float64(u.PerMinute)*10) / 10
					}
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s: %d values, %d unique, %d duplicates, %d invalid, %d reusable\n",
				view.Kind, view.Inputs, view.Unique, view.Duplicates, view.InvalidSyntax, view.Reusable)
			fmt.Fprintf(w, "%d calls x %d credits = %d credits (%d saved by reuse and de-duplication)\n",
				view.ToCall, view.PricePerCall, view.Credits, view.CreditsSaved)
			if view.Remaining != nil {
				verdict := "fits"
				if view.Fits != nil && !*view.Fits {
					verdict = "does NOT fit"
				}
				fmt.Fprintf(w, "balance %d: %s", *view.Remaining, verdict)
				if view.Shortfall > 0 {
					fmt.Fprintf(w, " (short by %d)", view.Shortfall)
				}
				if len(view.OverQuota) > 0 {
					fmt.Fprintf(w, " (over the key's %s quota)", strings.Join(view.OverQuota, ", "))
				}
				fmt.Fprintln(w)
				if view.MinutesAtLimit > 0 {
					fmt.Fprintf(w, "at %d calls/minute: about %.1f minutes\n", view.PerMinute, view.MinutesAtLimit)
				}
				if e := view.Engine; e != nil {
					fmt.Fprintf(w, "engine health: %s (%.1f%% success, %d ms average)\n", terminalText(w, e.Health), e.SuccessRate, e.AvgResponseTime)
				}
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: "+view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagColumn, "column", "", "CSV column holding the values, by header name or 1-based number (default: guessed from the kind)")
	cmd.Flags().StringArrayVar(&flagValues, "value", nil, "A value to price (repeatable, or comma-separated)")
	cmd.Flags().StringVar(&flagReuseWithin, "reuse-within", "7d", "Count stored answers younger than this as free reuses (0 = none)")
	cmd.Flags().BoolVar(&flagCertTransparency, "certificate-transparency", false, "domain only: price the certificate transparency variant")
	return cmd
}
