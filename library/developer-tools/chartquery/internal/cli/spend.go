// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/config"
)

type spendRow struct {
	Key          string `json:"key"`
	Calls        int    `json:"calls"`
	PaidCalls    int    `json:"paid_calls"`
	ReusedCalls  int    `json:"reused_calls"`
	FreeCalls    int    `json:"free_calls"`
	Credits      int    `json:"credits"`
	CreditsSaved int    `json:"credits_saved"`
}

type spendReport struct {
	Since      string     `json:"since"`
	By         string     `json:"by"`
	Rows       []spendRow `json:"rows"`
	Totals     spendRow   `json:"totals"`
	Usage      *usageInfo `json:"usage,omitempty"`
	UsageError string     `json:"usage_error,omitempty"`
}

func newNovelSpendCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagBy, flagDataSource string

	cmd := &cobra.Command{
		Use:   "spend",
		Short: "Credits this CLI spent per endpoint, day, kind or command, credits saved by reuse, and the balance left in the current period.",
		Long: `Credits this CLI spent per endpoint, day, kind or command, credits saved by reuse, and the balance left in the current period.

Reads the local ledger of every billable call this CLI made (typed commands,
plot, build, batch, label lint, MCP tools) and groups it --by endpoint, day,
kind or command since --since (default 30d): paid calls and their credits,
renders reused from the local store and the credits they saved, free calls
(refill). Unless --data-source local, it also reads the live balance and the
period end from GET /v1/usage (free); a failed usage call is reported in
usage_error, not fatal. An empty ledger prints zero rows.`,
		Example: strings.Trim(`
  chartquery-pp-cli spend --since 7d --json
  chartquery-pp-cli spend --by day --since 30d
  chartquery-pp-cli spend --by command --data-source local`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--since=30d",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spend")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("spend takes no arguments"))
			}
			by := strings.ToLower(firstNonEmpty(flagBy, "endpoint"))
			col := map[string]string{"endpoint": "endpoint", "day": "substr(at, 1, 10)", "kind": "kind", "command": "command"}[by]
			if col == "" {
				return usageErr(fmt.Errorf("--by must be endpoint, day, kind or command"))
			}
			ds := strings.ToLower(firstNonEmpty(flagDataSource, "auto"))
			if ds != "auto" && ds != "live" && ds != "local" {
				return usageErr(fmt.Errorf("--data-source must be auto, live or local"))
			}
			flags.dataSource = ds
			since, err := parseSinceFlag("since", firstNonEmpty(flagSince, "30d"))
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			rep := spendReport{Since: displayTS(since), By: by, Rows: make([]spendRow, 0)}
			if db := cqStoreIfPresent(ctx); db != nil {
				rows, err := db.DB().QueryContext(ctx, `SELECT COALESCE(`+col+`, ''), COALESCE(endpoint,''), COALESCE(credits,0), COALESCE(reused,0)
					FROM cq_ledger WHERE at >= ? AND (credits > 0 OR reused = 1 OR status BETWEEN 200 AND 299)`, since)
				if err != nil {
					return fmt.Errorf("reading the ledger: %w", err)
				}
				groups := map[string]*spendRow{}
				for rows.Next() {
					var key, endpoint string
					var credits, reused int
					if err := rows.Scan(&key, &endpoint, &credits, &reused); err != nil {
						_ = rows.Close()
						return fmt.Errorf("reading the ledger: %w", err)
					}
					g := groups[key]
					if g == nil {
						g = &spendRow{Key: firstNonEmpty(key, "(unknown)")}
						groups[key] = g
					}
					g.Calls++
					switch {
					case reused == 1:
						g.ReusedCalls++
						g.CreditsSaved += creditsForPath(endpoint)
					case credits > 0:
						g.PaidCalls++
						g.Credits += credits
					default:
						g.FreeCalls++
					}
				}
				if err := rows.Err(); err != nil {
					_ = rows.Close()
					return fmt.Errorf("reading the ledger: %w", err)
				}
				_ = rows.Close()
				for _, g := range groups {
					rep.Rows = append(rep.Rows, *g)
				}
			}
			sort.Slice(rep.Rows, func(i, j int) bool {
				if by == "day" {
					return rep.Rows[i].Key > rep.Rows[j].Key
				}
				if rep.Rows[i].Credits != rep.Rows[j].Credits {
					return rep.Rows[i].Credits > rep.Rows[j].Credits
				}
				return rep.Rows[i].Key < rep.Rows[j].Key
			})
			rep.Totals.Key = "total"
			for _, r := range rep.Rows {
				rep.Totals.Calls += r.Calls
				rep.Totals.PaidCalls += r.PaidCalls
				rep.Totals.ReusedCalls += r.ReusedCalls
				rep.Totals.FreeCalls += r.FreeCalls
				rep.Totals.Credits += r.Credits
				rep.Totals.CreditsSaved += r.CreditsSaved
			}
			if ds != "local" {
				if hasAPIKey(flags) || ds == "live" {
					c, err := flags.newClient()
					if err == nil {
						var u usageInfo
						u, err = fetchUsage(ctx, c, "spend")
						if err == nil {
							rep.Usage = &u
						}
					}
					if err != nil {
						rep.UsageError = apiErrorText(err)
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: live balance unavailable: %s\n", rep.UsageError)
					}
				} else {
					rep.UsageError = "no API key configured; set CHARTQUERY_API_KEY to include the live balance"
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			w := cmd.OutOrStdout()
			if len(rep.Rows) == 0 {
				fmt.Fprintln(w, "No billable calls recorded in this window.")
			} else {
				rows := make([]map[string]any, 0, len(rep.Rows)+1)
				for _, r := range append(rep.Rows, rep.Totals) {
					rows = append(rows, map[string]any{by: r.Key, "calls": r.Calls, "paid": r.PaidCalls, "reused": r.ReusedCalls, "free": r.FreeCalls, "credits": r.Credits, "saved": r.CreditsSaved})
				}
				if err := printColumns(w, rows, []string{by, "calls", "paid", "reused", "free", "credits", "saved"}); err != nil {
					return err
				}
			}
			if rep.Usage != nil {
				fmt.Fprintf(w, "\nbalance: %d credits left (%d of %d used, %d%%), period ends %s\n", rep.Usage.Remaining, rep.Usage.Consumed, rep.Usage.Given, rep.Usage.PercentUsed, firstNonEmpty(rep.Usage.PeriodEnd, "?"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Window start: 30d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time")
	cmd.Flags().StringVar(&flagBy, "by", "endpoint", "Group by endpoint, day, kind or command")
	cmd.Flags().StringVar(&flagDataSource, "data-source", "auto", "auto: ledger plus live balance when a key is set; live: always ask /v1/usage; local: ledger only, no network")
	return cmd
}

// hasAPIKey reports whether a ChartQuery key is configured (env or config).
func hasAPIKey(flags *rootFlags) bool {
	cfg, err := config.Load(flags.configPath)
	if err != nil || cfg == nil {
		return false
	}
	h := cfg.AuthHeader()
	return strings.TrimSpace(h) != ""
}
