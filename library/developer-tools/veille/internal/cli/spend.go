// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/store"
)

type spendGroup struct {
	Key          string `json:"key"`
	Calls        int    `json:"calls"`
	Credits      int    `json:"credits"`
	Reused       int    `json:"reused"`
	CreditsSaved int    `json:"credits_saved"`
	Errors       int    `json:"errors"`
}

type spendBalance struct {
	Remaining         int64   `json:"remaining"`
	RenewalDate       string  `json:"renewal_date,omitempty"`
	BurnPerDay        float64 `json:"burn_per_day"`
	DaysLeft          float64 `json:"days_left,omitempty"`
	RunsOutOn         string  `json:"runs_out_on,omitempty"`
	DaysToRenewal     float64 `json:"days_to_renewal,omitempty"`
	LastsUntilRenewal *bool   `json:"lasts_until_renewal,omitempty"`
}

type spendView struct {
	Since        string        `json:"since"`
	By           string        `json:"by"`
	Calls        int           `json:"calls"`
	Credits      int           `json:"credits"`
	Reused       int           `json:"reused"`
	CreditsSaved int           `json:"credits_saved"`
	Errors       int           `json:"errors"`
	WindowDays   float64       `json:"window_days"`
	Groups       []spendGroup  `json:"groups"`
	Balance      *spendBalance `json:"balance,omitempty"`
	Note         string        `json:"note,omitempty"`
}

var spendKeyExpr = map[string]string{
	"endpoint": "path",
	"kind":     "CASE WHEN kind = '' THEN '(other)' ELSE kind END",
	"day":      "substr(at, 1, 10)",
	"command":  "command",
}

// priceCase is a SQL expression giving the price of a ledger row's path.
func priceCase() string {
	var b strings.Builder
	b.WriteString("CASE path")
	for _, k := range kindNames {
		fmt.Fprintf(&b, " WHEN '%s' THEN %d", checkKinds[k].Path, checkKinds[k].Credits)
	}
	fmt.Fprintf(&b, " WHEN '%s' THEN %d ELSE 0 END", ratesPath, ratesCredits)
	return b.String()
}

// spendGroups sums the ledger since a timestamp, grouped by the chosen key,
// and returns the time of the first call in the window.
func spendGroups(ctx context.Context, db *store.Store, by, since string) ([]spendGroup, string, error) {
	out := make([]spendGroup, 0)
	if db == nil {
		return out, "", nil
	}
	order := "SUM(credits) DESC, 1"
	if by == "day" {
		order = "1 DESC"
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+spendKeyExpr[by]+`, COUNT(*), SUM(credits), SUM(reused),
		SUM(CASE WHEN reused = 1 THEN `+priceCase()+` ELSE 0 END),
		SUM(CASE WHEN reused = 0 AND (status < 200 OR status > 299 OR error <> '') THEN 1 ELSE 0 END)
		FROM vl_requests WHERE at >= ? GROUP BY 1 ORDER BY `+order, since)
	if err != nil {
		return nil, "", err
	}
	for rows.Next() {
		var g spendGroup
		var credits, reused, saved, errs sql.NullInt64
		if err := rows.Scan(&g.Key, &g.Calls, &credits, &reused, &saved, &errs); err != nil {
			_ = rows.Close()
			return nil, "", err
		}
		g.Credits, g.Reused, g.CreditsSaved, g.Errors = int(credits.Int64), int(reused.Int64), int(saved.Int64), int(errs.Int64)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, "", err
	}
	if err := rows.Close(); err != nil {
		return nil, "", err
	}
	var first sql.NullString
	if err := db.DB().QueryRowContext(ctx, `SELECT MIN(at) FROM vl_requests WHERE at >= ?`, since).Scan(&first); err != nil {
		return nil, "", err
	}
	return out, nullString(first), nil
}

// projectRunway estimates days of credits left at the window's burn rate,
// the run-out date, and whether the balance lasts until renewal.
func projectRunway(b *spendBalance, credits int, windowDays float64, now time.Time) {
	if windowDays < 1 {
		windowDays = 1
	}
	b.BurnPerDay = math.Round(float64(credits)/windowDays*100) / 100
	if b.BurnPerDay > 0 {
		b.DaysLeft = math.Round(float64(b.Remaining)/b.BurnPerDay*10) / 10
		b.RunsOutOn = now.Add(time.Duration(b.DaysLeft * 24 * float64(time.Hour))).Format("2006-01-02")
	}
	if b.RenewalDate == "" {
		return
	}
	var renew time.Time
	var err error
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if renew, err = time.Parse(layout, b.RenewalDate); err == nil {
			break
		}
	}
	if err != nil {
		return
	}
	b.DaysToRenewal = math.Max(0, math.Round(renew.Sub(now).Hours()/24*10)/10)
	lasts := b.BurnPerDay == 0 || b.DaysLeft >= b.DaysToRenewal
	b.LastsUntilRenewal = &lasts
}

func newNovelSpendCmd(flags *rootFlags) *cobra.Command {
	var flagBy, flagSince string

	cmd := &cobra.Command{
		Use:   "spend",
		Short: "Credits spent by endpoint, kind, day or command, credits saved by reusing answers, and the projected run-out date",
		Long: `Use this command to see credits already spent, saved by reuse, and the
projected run-out date. Do NOT use this command to ask whether a planned list
fits the remaining credits; use 'preflight' instead.

spend sums the local ledger of every billable call this CLI made (typed
commands, hand-written commands and MCP tools) since --since, grouped by
endpoint, kind, day or command. Answers served from the local history cost
0 and count as credits saved at the price of the call they replaced. With
live data (the default), GET /v1/usage (free) adds the remaining balance
and renewal date and projects the burn rate: days left, the run-out date
and whether the balance lasts until renewal. --data-source local skips the
usage call. An empty ledger reports zero spend.`,
		Example: strings.Trim(`
  veille-pp-cli spend --since 30d --by endpoint --json
  veille-pp-cli spend --by day --since 7d
  veille-pp-cli spend --by kind --data-source local --csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--since=30d;--by=endpoint",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spend")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("spend takes no arguments"))
			}
			by := strings.ToLower(strings.TrimSpace(firstNonEmpty(flagBy, "endpoint")))
			if _, ok := spendKeyExpr[by]; !ok {
				return usageErr(fmt.Errorf("--by must be endpoint, kind, day or command"))
			}
			since, err := parseSinceFlag("since", firstNonEmpty(flagSince, "30d"))
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			shownSince := since
			if t, perr := time.Parse(tsLayout, since); perr == nil {
				shownSince = t.UTC().Format(time.RFC3339)
			}
			view := spendView{Since: shownSince, By: by, Groups: make([]spendGroup, 0)}
			firstCall := ""
			db := vlStoreIfPresent(ctx)
			if db != nil {
				if view.Groups, firstCall, err = spendGroups(ctx, db, by, since); err != nil {
					return fmt.Errorf("reading the local ledger: %w", err)
				}
			}
			for _, g := range view.Groups {
				view.Calls += g.Calls
				view.Credits += g.Credits
				view.Reused += g.Reused
				view.CreditsSaved += g.CreditsSaved
				view.Errors += g.Errors
			}
			now := time.Now().UTC()
			start, _ := time.Parse(tsLayout, since)
			if first, err := time.Parse(tsLayout, firstCall); err == nil && first.After(start) {
				start = first
			}
			view.WindowDays = math.Round(now.Sub(start).Hours()/24*10) / 10
			if flags.dataSource != "local" {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				u, err := fetchUsage(ctx, c, "spend")
				switch {
				case err != nil && flags.dataSource == "live":
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				case err != nil:
					view.Note = "live balance unavailable (" + apiErrorText(err) + "); showing the local ledger only"
				default:
					view.Balance = &spendBalance{Remaining: u.Remaining, RenewalDate: u.RenewalDate}
					projectRunway(view.Balance, view.Credits, view.WindowDays, now)
					if view.Calls > 0 && view.WindowDays < 1 {
						view.Note = "less than a day of history: burn_per_day counts this window as one full day, so the runway is a rough first estimate"
					}
				}
			}
			if view.Calls == 0 && view.Note == "" {
				view.Note = "no billable calls recorded in this window; the ledger fills as you run checks"
			}
			rows := make([]map[string]any, 0, len(view.Groups))
			for _, g := range view.Groups {
				rows = append(rows, map[string]any{"key": g.Key, "calls": g.Calls, "credits": g.Credits, "reused": g.Reused, "credits_saved": g.CreditsSaved, "errors": g.Errors})
			}
			cols := []string{"key", "calls", "credits", "reused", "credits_saved", "errors"}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if flags.csv && flags.selectFields == "" {
					return emitResult(cmd, flags, view, rows, cols, "")
				}
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d credits over %d calls since %s (%d answers reused, %d credits saved, %d errors)\n",
				view.Credits, view.Calls, shownSince[:10], view.Reused, view.CreditsSaved, view.Errors)
			if len(rows) > 0 {
				if err := printColumns(w, rows, cols); err != nil {
					return err
				}
			}
			if b := view.Balance; b != nil {
				fmt.Fprintf(w, "balance: %d credits left, burn %.2f/day", b.Remaining, b.BurnPerDay)
				if b.RunsOutOn != "" {
					fmt.Fprintf(w, ", runs out around %s", b.RunsOutOn)
				}
				if b.LastsUntilRenewal != nil {
					verdict := "lasts until"
					if !*b.LastsUntilRenewal {
						verdict = "runs out before"
					}
					fmt.Fprintf(w, "; %s renewal on %s", verdict, terminalText(w, b.RenewalDate))
				}
				fmt.Fprintln(w)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: "+view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagBy, "by", "endpoint", "Group by endpoint, kind, day or command")
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Window start: 30d, 2w, 12h or a date")
	return cmd
}
