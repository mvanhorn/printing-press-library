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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

type spendGroup struct {
	Key     string `json:"key"`
	Calls   int    `json:"calls"`
	Credits int    `json:"credits"`
	Reused  int    `json:"reused"`
	Errors  int    `json:"errors"`
}

type spendBalance struct {
	Remaining         int64   `json:"remaining"`
	RenewalDate       string  `json:"renewal_date,omitempty"`
	BurnPerDay        float64 `json:"burn_per_day"`
	DaysLeft          float64 `json:"days_left,omitempty"`
	DaysToRenewal     float64 `json:"days_to_renewal,omitempty"`
	LastsUntilRenewal *bool   `json:"lasts_until_renewal,omitempty"`
}

type spendView struct {
	Since        string        `json:"since"`
	By           string        `json:"by"`
	Calls        int           `json:"calls"`
	Credits      int           `json:"credits"`
	Reused       int           `json:"reused"`
	Errors       int           `json:"errors"`
	WindowDays   float64       `json:"window_days"`
	Groups       []spendGroup  `json:"groups"`
	Balance      *spendBalance `json:"balance,omitempty"`
	Note         string        `json:"note,omitempty"`
	firstCallISO string
}

var spendKeyExpr = map[string]string{
	"endpoint": "path",
	"day":      "substr(at, 1, 10)",
	"domain":   "CASE WHEN host = '' THEN '(none)' ELSE host END",
	"command":  "CASE WHEN command = '' THEN '(typed)' ELSE command END",
}

// spendGroups sums the ledger since a timestamp, grouped by the chosen key.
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
		SUM(CASE WHEN reused = 0 AND (status < 200 OR status > 299 OR error <> '') THEN 1 ELSE 0 END)
		FROM ck_requests WHERE at >= ? GROUP BY 1 ORDER BY `+order, since)
	if err != nil {
		return nil, "", err
	}
	for rows.Next() {
		var g spendGroup
		var credits, reused, errs sql.NullInt64
		if err := rows.Scan(&g.Key, &g.Calls, &credits, &reused, &errs); err != nil {
			_ = rows.Close()
			return nil, "", err
		}
		g.Credits, g.Reused, g.Errors = int(credits.Int64), int(reused.Int64), int(errs.Int64)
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
	if err := db.DB().QueryRowContext(ctx, `SELECT MIN(at) FROM ck_requests WHERE at >= ?`, since).Scan(&first); err != nil {
		return nil, "", err
	}
	return out, first.String, nil
}

// projectRunway estimates days of credits left at the window's burn rate
// and whether they last until the renewal date.
func projectRunway(b *spendBalance, credits int, windowDays float64, now time.Time) {
	if windowDays < 1 {
		windowDays = 1
	}
	b.BurnPerDay = math.Round(float64(credits)/windowDays*100) / 100
	if b.BurnPerDay > 0 {
		b.DaysLeft = math.Round(float64(b.Remaining)/b.BurnPerDay*10) / 10
	}
	if b.RenewalDate == "" {
		return
	}
	var renew time.Time
	var err error
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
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
		Short: "See credits this CLI spent by endpoint, day or domain and whether the balance lasts until renewal.",
		Long: `Sum the local ledger of every billable call this CLI made (typed commands,
novel commands and MCP tools; local reuses count 0 credits) since --since,
grouped by endpoint, day, domain or command. With live data (the default),
GET /v1/usage (free) adds the remaining balance and renewal date and
projects the burn rate: days of credits left and whether they last until
renewal. --data-source local skips the usage call.

Use this command to see how many credits this CLI spent, grouped by
endpoint, day or domain, and whether the remaining balance lasts until
renewal. Do NOT use this command for the raw account record (subscription,
packs, rate limits); use 'usage' instead.`,
		Example: strings.Trim(`
  capturekit-pp-cli spend --by endpoint --json
  capturekit-pp-cli spend --by day --since 7d
  capturekit-pp-cli spend --by domain --data-source local --csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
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
				return usageErr(fmt.Errorf("--by must be endpoint, day, domain or command"))
			}
			sinceDur := firstNonEmpty(flagSince, "30d")
			since, err := parseSinceFlag("since", sinceDur)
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
			db := ckStoreIfPresent(ctx)
			if db != nil {
				if view.Groups, view.firstCallISO, err = spendGroups(ctx, db, by, since); err != nil {
					return fmt.Errorf("reading the local ledger: %w", err)
				}
			}
			for _, g := range view.Groups {
				view.Calls += g.Calls
				view.Credits += g.Credits
				view.Reused += g.Reused
				view.Errors += g.Errors
			}
			now := time.Now().UTC()
			start, _ := time.Parse(tsLayout, since)
			if first, err := time.Parse(tsLayout, view.firstCallISO); err == nil && first.After(start) {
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
				}
			}
			if db == nil && view.Note == "" {
				view.Note = "no billable calls recorded yet; the ledger fills as you run capture, content, analyze and website"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d credits over %d calls since %s (%d reused for free, %d errors)\n", view.Credits, view.Calls, since[:10], view.Reused, view.Errors)
			if len(view.Groups) > 0 {
				rows := make([]map[string]any, 0, len(view.Groups))
				for _, g := range view.Groups {
					rows = append(rows, toRow(g, "key", "calls", "credits", "reused", "errors"))
				}
				if err := printAutoTable(w, rows); err != nil {
					return err
				}
			}
			if b := view.Balance; b != nil {
				fmt.Fprintf(w, "balance: %d credits left, burn %.2f/day", b.Remaining, b.BurnPerDay)
				if b.DaysLeft > 0 {
					fmt.Fprintf(w, ", about %.1f days", b.DaysLeft)
				}
				if b.LastsUntilRenewal != nil {
					verdict := "lasts until"
					if !*b.LastsUntilRenewal {
						verdict = "runs out before"
					}
					fmt.Fprintf(w, "; %s renewal on %s", verdict, b.RenewalDate)
				}
				fmt.Fprintln(w)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: "+view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagBy, "by", "endpoint", "Group by endpoint, day, domain or command")
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Window start: 30d, 2w, 12h or a date")
	return cmd
}
