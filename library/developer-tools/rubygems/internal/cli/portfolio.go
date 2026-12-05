// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type portfolioRow struct {
	Name                 string `json:"name"`
	Version              string `json:"version"`
	Downloads            int64  `json:"downloads"`
	LatestReleasedAt     string `json:"latest_released_at"`
	DaysSinceLastRelease int    `json:"days_since_last_release"`
}

type portfolioReport struct {
	Handle         string         `json:"handle"`
	GemCount       int            `json:"gem_count"`
	TotalDownloads int64          `json:"total_downloads"`
	StaleCount     int            `json:"stale_count"`
	StaleDays      int            `json:"stale_days"`
	Sort           string         `json:"sort"`
	Gems           []portfolioRow `json:"gems"`
}

func sortPortfolio(rows []portfolioRow, by string) {
	sort.SliceStable(rows, func(i, j int) bool {
		switch by {
		case "downloads":
			if rows[i].Downloads != rows[j].Downloads {
				return rows[i].Downloads > rows[j].Downloads
			}
		case "name":
			return rows[i].Name < rows[j].Name
		default: // stale: oldest latest release first; unknown dates last
			di, dj := rows[i].DaysSinceLastRelease, rows[j].DaysSinceLastRelease
			if di != dj {
				return di > dj
			}
		}
		return rows[i].Name < rows[j].Name
	})
}

func newNovelPortfolioCmd(flags *rootFlags) *cobra.Command {
	var sortBy string
	var limit, staleDays int
	cmd := &cobra.Command{
		Use:   "portfolio <handle>",
		Short: "A maintainer's gems ranked by staleness or downloads, with portfolio totals",
		Long: `Use this command for a ranked, aggregated view of one owner's gems with staleness. Do NOT use it for the raw API list; use 'owners gems' instead.

Reads every gem owned by a RubyGems.org handle (or numeric user id), computes
days since each gem's latest release and reports totals plus how many gems
have gone more than --stale-days without a release.`,
		Example: strings.Trim(`
  rubygems-pp-cli portfolio qrush
  rubygems-pp-cli portfolio qrush --sort downloads --limit 10 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "handle=qrush"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			switch sortBy {
			case "stale", "downloads", "name":
			default:
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--sort must be one of stale, downloads, name (got %q)", sortBy)))
			}
			if limit < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must not be negative")))
			}
			if staleDays < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--stale-days must not be negative")))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "portfolio")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("user handle is required")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "portfolio")
			}
			handle := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var gems []rgGem
			if err := rgGet(ctx, c, "/api/v1/owners/"+rgEscape(handle)+"/gems.json", nil, &gems); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			now := time.Now().UTC()
			rep := portfolioReport{Handle: handle, GemCount: len(gems), StaleDays: staleDays, Sort: sortBy, Gems: []portfolioRow{}}
			rows := make([]portfolioRow, 0, len(gems))
			for _, g := range gems {
				row := portfolioRow{Name: g.Name, Version: g.Version, Downloads: g.Downloads, LatestReleasedAt: g.VersionCreatedAt, DaysSinceLastRelease: rgDaysSince(g.VersionCreatedAt, now)}
				rep.TotalDownloads += g.Downloads
				if row.DaysSinceLastRelease >= 0 && row.DaysSinceLastRelease > staleDays {
					rep.StaleCount++
				}
				rows = append(rows, row)
			}
			sortPortfolio(rows, sortBy)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			rep.Gems = rows
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s: %d gems, %d total downloads, %d with no release in %d days\n", terminalText(w, handle), rep.GemCount, rep.TotalDownloads, rep.StaleCount, staleDays)
			if len(rows) == 0 {
				fmt.Fprintln(w, "No gems found for this owner.")
				return nil
			}
			for _, r := range rows {
				fmt.Fprintf(w, "  %-36s %-12s %12d downloads  %5d days since release\n", terminalText(w, r.Name), terminalText(w, r.Version), r.Downloads, r.DaysSinceLastRelease)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&sortBy, "sort", "stale", "Sort order: stale (oldest release first), downloads, or name")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum gems to list (0 = all; totals always cover every gem)")
	cmd.Flags().IntVar(&staleDays, "stale-days", 365, "Count a gem as stale when its latest release is older than this many days")
	return cmd
}
