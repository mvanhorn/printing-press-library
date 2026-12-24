// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type tagPulseRow struct {
	Tag           string  `json:"tag"`
	Instance      string  `json:"instance"`
	TotalUses     int     `json:"total_uses_7d"`
	TotalAccounts int     `json:"total_accounts_7d"`
	Today         int     `json:"today_uses"`
	DailyMean     float64 `json:"daily_mean"`
	TodayVsMean   float64 `json:"today_vs_mean"`
	Slope         float64 `json:"slope_per_day"`
	PeakDay       string  `json:"peak_day,omitempty"`
	PeakUses      int     `json:"peak_uses"`
}

// computePulse derives momentum stats from Mastodon tag history, which is
// ordered newest day first.
func computePulse(tag, host string, hist []mTagHistory) tagPulseRow {
	row := tagPulseRow{Tag: tag, Instance: host}
	n := len(hist)
	if n == 0 {
		return row
	}
	uses := make([]float64, n)
	for i, h := range hist {
		u := atoiSafe(h.Uses)
		uses[i] = float64(u)
		row.TotalUses += u
		row.TotalAccounts += atoiSafe(h.Accounts)
		if u > row.PeakUses || row.PeakDay == "" {
			row.PeakUses = u
			row.PeakDay = h.Day
		}
	}
	row.Today = int(uses[0])
	row.DailyMean = math.Round(float64(row.TotalUses)/float64(n)*100) / 100
	if row.DailyMean > 0 {
		row.TodayVsMean = math.Round(float64(row.Today)/row.DailyMean*100) / 100
	}
	// Least-squares slope with x = 0 for the oldest day.
	if n > 1 {
		var sx, sy, sxy, sxx float64
		for i := 0; i < n; i++ {
			x := float64(n - 1 - i)
			y := uses[i]
			sx += x
			sy += y
			sxy += x * y
			sxx += x * x
		}
		den := float64(n)*sxx - sx*sx
		if den != 0 {
			row.Slope = math.Round((float64(n)*sxy-sx*sy)/den*100) / 100
		}
	}
	if ts := atoiSafe(row.PeakDay); ts > 0 {
		row.PeakDay = time.Unix(int64(ts), 0).UTC().Format("2006-01-02")
	}
	return row
}

func newNovelTagsPulseCmd(flags *rootFlags) *cobra.Command {
	var flagInstance []string

	cmd := &cobra.Command{
		Use:   "pulse <tag> [<tag>...]",
		Short: "Rank hashtags by momentum using their 7-day usage history: totals, today vs average, slope and peak day",
		Long: "Use this command to compare momentum across several tags or instances. Do NOT use this command for one tag's raw info; use 'tags get' instead.\n\n" +
			"Rows sort by slope (uses per day), then by total uses.",
		Example:     "  mastodon-pp-cli tags pulse rustlang golang python --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "tag=mastodon"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tags pulse")
			}
			rows := make([]tagPulseRow, 0)
			var lastErr error
			for _, inst := range instanceList(flags, flagInstance) {
				c, host, err := instanceClient(flags, inst)
				if err != nil {
					return err
				}
				for _, raw := range args {
					tag := strings.TrimPrefix(strings.TrimSpace(raw), "#")
					if tag == "" {
						continue
					}
					var t mTag
					if err := getJSON(cmd.Context(), c, "/api/v1/tags/"+url.PathEscape(tag), nil, &t); err != nil {
						lastErr = err
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s #%s: %v\n", host, tag, err)
						continue
					}
					if t.ID == "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: hashtag #%s has never been used there\n", host, tag)
						continue
					}
					name := t.Name
					if name == "" {
						name = tag
					}
					rows = append(rows, computePulse(name, host, t.History))
				}
			}
			if len(rows) == 0 && lastErr != nil {
				return classifyAPIError(cmd.OutOrStdout(), lastErr, flags)
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("no tag history returned for %s", strings.Join(args, ", ")))
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].Slope != rows[j].Slope {
					return rows[i].Slope > rows[j].Slope
				}
				return rows[i].TotalUses > rows[j].TotalUses
			})
			return emitJSON(flags, cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringSliceVar(&flagInstance, "instance", nil, "Instance hostname to query (repeat for several; default is the configured instance)")
	return cmd
}
