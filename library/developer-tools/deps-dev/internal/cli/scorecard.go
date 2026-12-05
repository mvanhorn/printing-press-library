// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type scorecardReport struct {
	Project      string               `json:"project"`
	ResolvedFrom string               `json:"resolved_from,omitempty"`
	Date         string               `json:"date"`
	OverallScore float64              `json:"overall_score"`
	Stars        int                  `json:"stars"`
	Checks       []depsScorecardCheck `json:"checks"`
	Below        int                  `json:"below,omitempty"`
	FailingCount int                  `json:"failing_count"`
}

func newNovelScorecardCmd(flags *rootFlags) *cobra.Command {
	var below int
	cmd := &cobra.Command{
		Use:   "scorecard <project-id-or-system> [package]",
		Short: "Show a project's OpenSSF Scorecard worst-first, from a repo id or a package name.",
		Long: "Use this command for per-check OpenSSF Scorecard detail. Do NOT use it for an overall package verdict; use 'vet' instead.\n\n" +
			"Pass a project id (github.com/owner/repo) or a system and package name; the package is resolved to its source repository through deps.dev. " +
			"No GitHub token is needed. Checks are sorted worst first; --below N keeps only checks scoring under N (scores of -1 mean the check was inconclusive; they sort last and never count as failing). " +
			"Exit code 4 when --below is set and at least one check scores under it.",
		Example: strings.Trim(`
  deps-dev-pp-cli scorecard github.com/expressjs/express
  deps-dev-pp-cli scorecard npm express --below 5 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:happy-args":       "project=github.com/expressjs/express",
			"pp:typed-exit-codes": "0,4",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "scorecard")
			}
			if len(args) == 0 || len(args) > 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("scorecard needs a project id or <system> <package>"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			report := scorecardReport{Checks: make([]depsScorecardCheck, 0)}
			projectID := args[0]
			if len(args) == 2 {
				system, err := normSystem(args[0])
				if err != nil {
					return err
				}
				name, version := splitNameVersion(args[1])
				version, err = resolveVersion(ctx, c, system, name, version)
				if err != nil {
					return err
				}
				var v depsVersion
				if err := depsGet(ctx, c, versionPath(system, name, version), nil, &v); err != nil {
					return wrapLookupErr(fmt.Sprintf("version %s/%s@%s", system, name, version), err)
				}
				projectID = v.sourceProject()
				if projectID == "" {
					return notFoundErr(fmt.Errorf("deps.dev knows no source repository for %s/%s@%s", system, name, version))
				}
				report.ResolvedFrom = system + "/" + name + "@" + version
			} else if !strings.Contains(projectID, "/") {
				return usageErr(fmt.Errorf("%q is not a project id; use github.com/owner/repo or pass <system> <package>", projectID))
			}
			var p depsProject
			if err := depsGet(ctx, c, projectPath(projectID), nil, &p); err != nil {
				return wrapLookupErr("project "+projectID, err)
			}
			report.Project = p.ProjectKey.ID
			report.Stars = p.StarsCount
			if p.Scorecard == nil {
				return notFoundErr(fmt.Errorf("no OpenSSF Scorecard published for %s", projectID))
			}
			report.Date = p.Scorecard.Date
			report.OverallScore = p.Scorecard.OverallScore
			checks := append([]depsScorecardCheck{}, p.Scorecard.Checks...)
			// Worst first; inconclusive checks (score -1) go last.
			sort.SliceStable(checks, func(i, j int) bool {
				a, b := checks[i].Score, checks[j].Score
				if (a < 0) != (b < 0) {
					return b < 0
				}
				return a < b
			})
			if below > 0 {
				report.Below = below
				kept := make([]depsScorecardCheck, 0)
				for _, ch := range checks {
					if ch.Score >= 0 && ch.Score < below {
						kept = append(kept, ch)
					}
				}
				checks = kept
				report.FailingCount = len(kept)
			}
			report.Checks = checks
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), report, flags); err != nil {
					return err
				}
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s  overall %.1f/10  (scorecard %s)\n", sanitizeText(report.Project), report.OverallScore, sanitizeText(report.Date))
				rows := make([]map[string]any, 0, len(checks))
				for _, ch := range checks {
					rows = append(rows, map[string]any{"check": ch.Name, "score": ch.Score, "reason": ch.Reason})
				}
				if err := printAutoTable(w, sanitizeRows(rows)); err != nil {
					return err
				}
			}
			if below > 0 && report.FailingCount > 0 {
				return exitErr(4, fmt.Errorf("%d scorecard checks score below %d", report.FailingCount, below))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&below, "below", 0, "Keep only checks scoring under N and exit 4 if any do (0 shows all)")
	return cmd
}
