// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type healthReport struct {
	Gem                  string           `json:"gem"`
	LatestVersion        string           `json:"latest_version"`
	LatestReleasedAt     string           `json:"latest_released_at"`
	DaysSinceLastRelease int              `json:"days_since_last_release"`
	FirstReleasedAt      string           `json:"first_released_at"`
	GemAgeDays           int              `json:"gem_age_days"`
	VersionCount         int              `json:"version_count"`
	PrereleaseCount      int              `json:"prerelease_count"`
	MedianReleaseGapDays float64          `json:"median_release_gap_days"` // between successive new-highest releases
	TotalDownloads       int64            `json:"total_downloads"`
	LatestDownloads      int64            `json:"latest_version_downloads"`
	Licenses             []string         `json:"licenses"`
	SourceCodeURI        string           `json:"source_code_uri"`
	RuntimeDependencies  int              `json:"runtime_dependencies"`
	OwnerCount           *int             `json:"owner_count"`
	Owners               []string         `json:"owners"`
	ReverseDependencies  *int             `json:"reverse_dependency_count"`
	LatestAttested       *bool            `json:"latest_attested"`
	Flags                []string         `json:"flags"`
	FetchFailures        []rgFetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelHealthCmd(flags *rootFlags) *cobra.Command {
	var staleDays, newDays int
	cmd := &cobra.Command{
		Use:   "health <gem>",
		Short: "Health summary for one gem: release age, cadence, downloads, owners, dependents, attestation and risk flags",
		Long: `Use this command to assess ONE gem by name. Do NOT use it to audit a whole project's dependencies; use 'lockfile check' instead. For download share by version line, use 'adoption'.

Combines gem info, version history, owners, reverse dependencies and the latest
version's attestations (5 requests) and reports computed risk flags:
single-owner, stale (no release in --stale-days), new-gem (first release within
--new-days), no-source (no source_code_uri) and unattested.`,
		Example: strings.Trim(`
  rubygems-pp-cli health rack
  rubygems-pp-cli health devise --agent
  rubygems-pp-cli health rack --stale-days 180 --select flags,days_since_last_release`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "gem=rack"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if staleDays < 0 || newDays < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--stale-days and --new-days must not be negative")))
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "health")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("gem name is required")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "health")
			}
			gem := strings.TrimSpace(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var info rgGem
			if err := rgGet(ctx, c, rgGemPath(gem), nil, &info); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var versions []rgVersion
			if err := rgGet(ctx, c, rgVersionsPath(gem), nil, &versions); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			now := time.Now().UTC()
			rep := healthReport{
				Gem:                 info.Name,
				LatestVersion:       info.Version,
				LatestReleasedAt:    info.VersionCreatedAt,
				TotalDownloads:      info.Downloads,
				LatestDownloads:     info.VersionDownloads,
				Licenses:            append([]string{}, info.Licenses...),
				SourceCodeURI:       info.SourceCodeURI,
				RuntimeDependencies: len(info.Dependencies.Runtime),
				Owners:              []string{},
				Flags:               []string{},
			}
			rep.DaysSinceLastRelease = rgDaysSince(info.VersionCreatedAt, now)
			distinct := rgDistinctVersions(versions)
			rep.VersionCount = len(distinct)
			var first time.Time
			for _, v := range distinct {
				if v.Prerelease {
					rep.PrereleaseCount++
				}
				if t, ok := rgReleasedAt(v); ok && (first.IsZero() || t.Before(first)) {
					first = t
				}
			}
			rep.GemAgeDays = -1
			if !first.IsZero() {
				rep.FirstReleasedAt = first.Format(time.RFC3339)
				rep.GemAgeDays = int(now.Sub(first).Hours() / 24)
			}
			rep.MedianReleaseGapDays = rgMedianGapDays(versions)

			var canceledErr error
			if ctx.Err() != nil {
				canceledErr = ctx.Err()
			}
			if canceledErr == nil {
				var owners []rgOwner
				if err := rgGet(ctx, c, "/api/v1/gems/"+rgEscape(gem)+"/owners.json", nil, &owners); err != nil {
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: "owners", Error: err.Error()})
					canceledErr = rgContextCancelErr(ctx, err)
				} else {
					n := len(owners)
					rep.OwnerCount = &n
					for _, o := range owners {
						rep.Owners = append(rep.Owners, o.Handle)
					}
				}
			}
			if canceledErr == nil {
				var rdeps []string
				if err := rgGet(ctx, c, "/api/v1/gems/"+rgEscape(gem)+"/reverse_dependencies.json", nil, &rdeps); err != nil {
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: "reverse_dependencies", Error: err.Error()})
					canceledErr = rgContextCancelErr(ctx, err)
				} else {
					n := len(rdeps)
					rep.ReverseDependencies = &n
				}
			}
			if canceledErr == nil {
				var attestations []any
				if err := rgGet(ctx, c, "/api/v1/attestations/"+rgEscape(gem)+"-"+rgEscape(info.Version)+".json", nil, &attestations); err != nil {
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: "attestations", Error: err.Error()})
					canceledErr = rgContextCancelErr(ctx, err)
				} else {
					attested := len(attestations) > 0
					rep.LatestAttested = &attested
				}
			}

			if rep.OwnerCount != nil && *rep.OwnerCount == 1 {
				rep.Flags = append(rep.Flags, "single-owner")
			}
			if rep.DaysSinceLastRelease >= 0 && rep.DaysSinceLastRelease > staleDays {
				rep.Flags = append(rep.Flags, "stale")
			}
			if rep.GemAgeDays >= 0 && rep.GemAgeDays < newDays {
				rep.Flags = append(rep.Flags, "new-gem")
			}
			if strings.TrimSpace(info.SourceCodeURI) == "" {
				rep.Flags = append(rep.Flags, "no-source")
			}
			if rep.LatestAttested != nil && !*rep.LatestAttested {
				rep.Flags = append(rep.Flags, "unattested")
			}
			if len(rep.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of 3 secondary fetches failed; affected fields are null\n", len(rep.FetchFailures))
			}
			var printErr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				printErr = printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s\n", terminalText(w, rep.Gem), terminalText(w, rep.LatestVersion))
				fmt.Fprintf(w, "  last release:      %s (%d days ago)\n", terminalText(w, rep.LatestReleasedAt), rep.DaysSinceLastRelease)
				fmt.Fprintf(w, "  versions:          %d (%d prerelease), median gap between new releases %.1f days\n", rep.VersionCount, rep.PrereleaseCount, rep.MedianReleaseGapDays)
				fmt.Fprintf(w, "  downloads:         %d total, %d for latest\n", rep.TotalDownloads, rep.LatestDownloads)
				fmt.Fprintf(w, "  licenses:          %s\n", terminalText(w, strings.Join(rep.Licenses, ", ")))
				if rep.OwnerCount != nil {
					fmt.Fprintf(w, "  owners:            %d (%s)\n", *rep.OwnerCount, terminalText(w, strings.Join(rep.Owners, ", ")))
				}
				if rep.ReverseDependencies != nil {
					fmt.Fprintf(w, "  dependents:        %d\n", *rep.ReverseDependencies)
				}
				if rep.LatestAttested != nil {
					fmt.Fprintf(w, "  latest attested:   %t\n", *rep.LatestAttested)
				}
				flagText := "none"
				if len(rep.Flags) > 0 {
					flagText = strings.Join(rep.Flags, ", ")
				}
				fmt.Fprintf(w, "  flags:             %s\n", flagText)
			}
			if printErr != nil {
				return printErr
			}
			if canceledErr != nil {
				return classifyAPIErrorOnly(fmt.Errorf("health interrupted: %w", canceledErr))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&staleDays, "stale-days", 365, "Flag the gem as stale when its latest release is older than this many days")
	cmd.Flags().IntVar(&newDays, "new-days", 30, "Flag the gem as new when its first release is younger than this many days")
	return cmd
}
