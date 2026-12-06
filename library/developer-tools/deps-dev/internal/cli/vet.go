// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type vetRow struct {
	System           string   `json:"system"`
	Package          string   `json:"package"`
	Version          string   `json:"version"`
	IsDefault        bool     `json:"is_default"`
	Deprecated       bool     `json:"deprecated"`
	DeprecatedReason string   `json:"deprecated_reason,omitempty"`
	PublishedAt      string   `json:"published_at"`
	DaysSinceRelease int      `json:"days_since_latest_release"`
	VersionCount     int      `json:"version_count"`
	ReleasesLastYear int      `json:"releases_last_365d"`
	Licenses         []string `json:"licenses"`
	AdvisoryCount    int      `json:"advisory_count"`
	Advisories       []string `json:"advisories"`
	HasProvenance    bool     `json:"has_provenance"`
	Project          string   `json:"project,omitempty"`
	Stars            int      `json:"stars,omitempty"`
	ScorecardOverall *float64 `json:"scorecard_overall,omitempty"`
	Error            string   `json:"error,omitempty"`
}

func newNovelVetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "vet <system> <package[@version]>...",
		Short: "One row per package: default version, deprecation, days since release, licenses, direct advisories, provenance, stars and scorecard.",
		Long: "Use this command for a quick go/no-go on one or more packages themselves. Do NOT use it for transitive vulnerabilities; use 'audit' instead. Do NOT use it for per-check scorecard detail; use 'scorecard' instead.\n\n" +
			"Pass name@version to vet a specific version; otherwise the package's default version is used. Several packages render side by side.",
		Example: strings.Trim(`
  deps-dev-pp-cli vet npm express
  deps-dev-pp-cli vet npm left-pad lodash@4.17.20 --agent
  deps-dev-pp-cli vet pypi requests`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "system=npm;package=express",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "vet")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("vet needs <system> and at least one package"))
			}
			system, err := normSystem(args[0])
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := newFanoutClient(cmd, flags)
			if err != nil {
				return err
			}
			rows := make([]vetRow, 0, len(args)-1)
			failed := 0
			var lastErr error
			for _, spec := range args[1:] {
				name, version := splitNameVersion(spec)
				row := vetRow{System: system, Package: name, Licenses: []string{}, Advisories: []string{}}
				var pkg depsPackage
				if err := depsGet(ctx, c, packagePath(system, name), nil, &pkg); err != nil {
					lastErr = wrapLookupErr(fmt.Sprintf("package %s/%s", system, name), err)
					row.Error = lastErr.Error()
					rows = append(rows, row)
					failed++
					continue
				}
				if version == "" {
					version = defaultVersion(pkg)
				}
				if version == "" {
					lastErr = notFoundErr(fmt.Errorf("package %s/%s has no versions", system, name))
					row.Error = lastErr.Error()
					rows = append(rows, row)
					failed++
					continue
				}
				row.Version = version
				row.VersionCount = len(pkg.Versions)
				latest := time.Time{}
				yearAgo := time.Now().AddDate(-1, 0, 0)
				for _, pv := range pkg.Versions {
					t, err := time.Parse(time.RFC3339, pv.PublishedAt)
					if err != nil {
						continue
					}
					if t.After(latest) {
						latest = t
					}
					if t.After(yearAgo) {
						row.ReleasesLastYear++
					}
				}
				if !latest.IsZero() {
					row.DaysSinceRelease = int(math.Floor(time.Since(latest).Hours() / 24))
				}
				var v depsVersion
				if err := depsGet(ctx, c, versionPath(system, name, version), nil, &v); err != nil {
					lastErr = wrapLookupErr(fmt.Sprintf("version %s/%s@%s", system, name, version), err)
					row.Error = lastErr.Error()
					rows = append(rows, row)
					failed++
					continue
				}
				row.IsDefault = v.IsDefault
				row.Deprecated = v.IsDeprecated
				row.DeprecatedReason = v.DeprecatedWhy
				row.PublishedAt = v.PublishedAt
				if v.Licenses != nil {
					row.Licenses = v.Licenses
				}
				row.Advisories = v.advisoryIDs()
				row.AdvisoryCount = len(row.Advisories)
				row.HasProvenance = len(v.SlsaProvenances) > 0 || len(v.Attestations) > 0
				if pid := v.sourceProject(); pid != "" {
					row.Project = pid
					var p depsProject
					if err := depsGet(ctx, c, projectPath(pid), nil, &p); err == nil {
						row.Stars = p.StarsCount
						if p.Scorecard != nil {
							s := p.Scorecard.OverallScore
							row.ScorecardOverall = &s
						}
					} else if !isNotFound(err) {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: project %s lookup failed: %s\n", sanitizeText(pid), sanitizeText(err.Error()))
					}
				}
				rows = append(rows, row)
			}
			if failed == len(rows) && lastErr != nil {
				return lastErr
			}
			if failed > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d packages could not be vetted (see error field)\n", failed, len(rows))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return renderVetJSON(cmd.OutOrStdout(), rows, flags)
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				score := "-"
				if r.ScorecardOverall != nil {
					score = fmt.Sprintf("%.1f", *r.ScorecardOverall)
				}
				status := "ok"
				switch {
				case r.Error != "":
					status = "error: " + r.Error
				case r.Deprecated:
					status = "DEPRECATED"
				case r.AdvisoryCount > 0:
					status = fmt.Sprintf("%d advisories", r.AdvisoryCount)
				}
				table = append(table, map[string]any{
					"package":    r.Package + "@" + r.Version,
					"status":     status,
					"licenses":   strings.Join(r.Licenses, ","),
					"last_rel":   fmt.Sprintf("%dd ago", r.DaysSinceRelease),
					"rel_365d":   r.ReleasesLastYear,
					"provenance": r.HasProvenance,
					"stars":      r.Stars,
					"scorecard":  score,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), sanitizeRows(table))
		},
	}
	return cmd
}

// vetKeepFields survive --agent/--compact row compaction: a failed row must
// keep its error and the input it belongs to even when most rows succeeded.
var vetKeepFields = []string{"error", "system", "package", "version"}

func renderVetJSON(w io.Writer, rows []vetRow, flags *rootFlags) error {
	return printJSONFilteredKeep(w, rows, flags, vetKeepFields...)
}
