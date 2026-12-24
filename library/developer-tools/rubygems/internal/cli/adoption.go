// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type adoptionGroup struct {
	Group            string  `json:"group"`
	Downloads        int64   `json:"downloads"`
	SharePct         float64 `json:"share_pct"`
	Versions         int     `json:"versions"`
	NewestVersion    string  `json:"newest_version"`
	NewestReleasedAt string  `json:"newest_released_at"`
}

type adoptionReport struct {
	Gem            string          `json:"gem"`
	By             string          `json:"by"`
	TotalDownloads int64           `json:"total_downloads"`
	Basis          string          `json:"basis"`
	Groups         []adoptionGroup `json:"groups"`
}

// adoptionKey maps a version number to its group for --by.
func adoptionKey(number, by string) string {
	parts := rgVersionParts(number)
	switch by {
	case "major":
		if len(parts) > 0 {
			return parts[0]
		}
	case "minor":
		if len(parts) >= 2 {
			return parts[0] + "." + parts[1]
		}
		if len(parts) == 1 {
			return parts[0]
		}
	}
	return number
}

func buildAdoption(versions []rgVersion, by string, includePre bool) ([]adoptionGroup, int64) {
	groups := map[string]*adoptionGroup{}
	seenNum := map[string]map[string]bool{}
	var total int64
	for _, v := range versions {
		if v.Prerelease && !includePre {
			continue
		}
		key := adoptionKey(v.Number, by)
		g := groups[key]
		if g == nil {
			g = &adoptionGroup{Group: key}
			groups[key] = g
		}
		g.Downloads += v.DownloadsCount
		total += v.DownloadsCount
		if seenNum[key] == nil {
			seenNum[key] = map[string]bool{}
		}
		if !seenNum[key][v.Number] {
			seenNum[key][v.Number] = true
			g.Versions++
		}
		if g.NewestVersion == "" || rgCompareVersions(v.Number, g.NewestVersion) > 0 {
			g.NewestVersion = v.Number
			g.NewestReleasedAt = v.CreatedAt
		}
	}
	out := make([]adoptionGroup, 0, len(groups))
	for _, g := range groups {
		if total > 0 {
			g.SharePct = roundTo(float64(g.Downloads)*100/float64(total), 2)
		}
		out = append(out, *g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Downloads != out[j].Downloads {
			return out[i].Downloads > out[j].Downloads
		}
		return rgCompareVersions(out[i].Group, out[j].Group) > 0
	})
	return out, total
}

func newNovelAdoptionCmd(flags *rootFlags) *cobra.Command {
	var by string
	var limit int
	var includePre bool
	cmd := &cobra.Command{
		Use:   "adoption <gem>",
		Short: "Share of lifetime downloads per version, minor or major line",
		Long: `Use this command to see which version lines still hold download share. Do NOT use it for an overall health verdict; use 'health' instead.

Groups the per-version download counters from the gem's version history by
exact version, minor line or major line. Shares are lifetime-cumulative
download counts, not recent traffic.`,
		Example: strings.Trim(`
  rubygems-pp-cli adoption rails --by major
  rubygems-pp-cli adoption rack --by minor --limit 5 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "gem=rails"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			switch by {
			case "version", "minor", "major":
			default:
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--by must be one of version, minor, major (got %q)", by)))
			}
			if limit < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must not be negative")))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "adoption")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("gem name is required")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "adoption")
			}
			gem := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var versions []rgVersion
			if err := rgGet(ctx, c, rgVersionsPath(gem), nil, &versions); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			groups, total := buildAdoption(versions, by, includePre)
			if limit > 0 && len(groups) > limit {
				groups = groups[:limit]
			}
			rep := adoptionReport{Gem: gem, By: by, TotalDownloads: total, Basis: "lifetime cumulative downloads per version", Groups: groups}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s download share by %s (lifetime, %d total)\n", terminalText(w, gem), by, total)
			if len(groups) == 0 {
				fmt.Fprintln(w, "No versions found.")
				return nil
			}
			for _, g := range groups {
				fmt.Fprintf(w, "  %-16s %6.2f%%  %14d downloads  %3d versions  newest %s\n", terminalText(w, g.Group), g.SharePct, g.Downloads, g.Versions, terminalText(w, g.NewestVersion))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&by, "by", "major", "Group versions by: version, minor, or major")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum groups to list (0 = all)")
	cmd.Flags().BoolVar(&includePre, "include-prerelease", false, "Include prerelease versions in the totals")
	return cmd
}
