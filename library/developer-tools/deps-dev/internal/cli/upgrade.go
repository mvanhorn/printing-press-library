// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var prereleaseRe = regexp.MustCompile(`(?i)(alpha|beta|rc|pre|preview|snapshot|dev|canary|next|nightly|experimental|insiders|milestone|[.-]m\d|[-+]0\.|-\d{8})`)

var pep440PreRe = regexp.MustCompile(`(?i)\d(a|b|c)\d`)

var mavenDateSnapshotRe = regexp.MustCompile(`-\d{8}`)

// compareVersions orders versions with SemVer rules; upgrade uses the
// system-aware compareVersionsFor in version_order.go.
func compareVersions(a, b string) int { return compareVersionsFor("npm", a, b) }

// isMavenPrerelease checks Maven ComparableVersion qualifiers (alpha/a,
// beta/b, milestone/m, rc/cr, snapshot, ea/pre/preview/dev/...) and
// datestamped snapshots, while keeping final/ga/release/sp and classifier
// suffixes (e.g. -jre, -android) as stable releases.
func isMavenPrerelease(v string) bool {
	if mavenDateSnapshotRe.MatchString(v) {
		return true
	}
	_, rest := splitMaven(v)
	for _, tok := range rest {
		if _, err := strconv.Atoi(tok); err == nil {
			continue
		}
		if mavenQualifierRank(tok) < 5 {
			return true
		}
		switch strings.ToLower(tok) {
		case "pre", "preview", "dev", "canary", "next", "nightly", "experimental", "insiders", "ea":
			return true
		}
	}
	return false
}

// isPrerelease classifies prerelease versions using system-specific rules:
// SemVer hyphens for npm/cargo/nuget/go, PEP 440 parsing for PyPI, Maven
// ComparableVersion qualifiers for Maven, and ASCII letters for RubyGems.
func isPrerelease(system, v string) bool {
	switch strings.ToLower(strings.TrimSpace(system)) {
	case "maven":
		return isMavenPrerelease(v)
	case "pypi":
		if k, ok := parsePEP440(v); ok {
			return k.preRank != pepPlus || k.devN != pepPlus
		}
		return prereleaseRe.MatchString(v) || pep440PreRe.MatchString(v)
	case "npm", "cargo", "nuget", "go":
		if prereleaseRe.MatchString(v) {
			return true
		}
		core := strings.SplitN(v, "+", 2)[0]
		return strings.Contains(core, "-")
	case "rubygems":
		if prereleaseRe.MatchString(v) {
			return true
		}
		for i := 0; i < len(v); i++ {
			if (v[i] >= 'a' && v[i] <= 'z') || (v[i] >= 'A' && v[i] <= 'Z') {
				return true
			}
		}
		return false
	default:
		return prereleaseRe.MatchString(v)
	}
}

// majorOf returns the leading numeric component ("v1.2.3" -> "1"). A PEP 440
// epoch stays part of the major ("1!2.0" -> "1!2") so versions in different
// epochs never count as the same major line.
func majorOf(v string) string {
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if epoch, rest, ok := strings.Cut(v, "!"); ok {
		if m := majorOf(rest); m != "" && epoch != "" {
			return epoch + "!" + m
		}
		return ""
	}
	end := 0
	for end < len(v) && v[end] >= '0' && v[end] <= '9' {
		end++
	}
	return v[:end]
}

type upgradeCandidate struct {
	Version     string   `json:"version"`
	PublishedAt string   `json:"published_at"`
	IsDefault   bool     `json:"is_default"`
	Advisories  []string `json:"advisories"`
}

type upgradeReport struct {
	System            string             `json:"system"`
	Package           string             `json:"package"`
	Current           string             `json:"current"`
	CurrentAdvisories []string           `json:"current_advisories"`
	NearestSameMajor  *upgradeCandidate  `json:"nearest_clean_same_major"`
	NearestOverall    *upgradeCandidate  `json:"nearest_clean_overall"`
	DefaultVersion    string             `json:"default_version"`
	Probed            []upgradeCandidate `json:"probed"`
	ScannedVersions   int                `json:"scanned_versions"`
	MaxProbe          int                `json:"max_probe"`
	Note              string             `json:"note,omitempty"`
	FetchFailures     []fetchFailure     `json:"fetch_failures"`
}

func newNovelUpgradeCmd(flags *rootFlags) *cobra.Command {
	var maxProbe int
	var includePre bool
	cmd := &cobra.Command{
		Use:   "upgrade <system> <package> <current-version>",
		Short: "Find the nearest newer version with no known advisories, in the same major and overall.",
		Long: "Use this command to find the nearest version that clears advisories. Do NOT use it to diff two known versions; use 'compare' instead.\n\n" +
			"Walks versions newer than the current one in ascending version order (skipping deprecated and pre-release versions unless --include-prerelease), " +
			"checking each version's own advisories with bounded concurrency until a clean version is found in the same major and overall. " +
			"--max-probe bounds how many versions are checked. Advisories of transitive dependencies are not considered; run 'audit' on the result for that.",
		Example: strings.Trim(`
  deps-dev-pp-cli upgrade maven org.apache.logging.log4j:log4j-core 2.14.1
  deps-dev-pp-cli upgrade npm lodash 4.17.15 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "system=npm;package=lodash;version=4.17.15",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "upgrade")
			}
			if len(args) < 3 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("upgrade needs <system> <package> <current-version>"))
			}
			system, err := normSystem(args[0])
			if err != nil {
				return err
			}
			if maxProbe < 1 {
				return usageErr(fmt.Errorf("--max-probe must be at least 1"))
			}
			name, current := args[1], args[2]
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := newFanoutClient(cmd, flags)
			if err != nil {
				return err
			}
			var pkg depsPackage
			if err := depsGet(ctx, c, packagePath(system, name), nil, &pkg); err != nil {
				return wrapLookupErr(fmt.Sprintf("package %s/%s", system, name), err)
			}
			versions := append([]depsPackageVersion{}, pkg.Versions...)
			sort.SliceStable(versions, func(i, j int) bool {
				return compareVersionsFor(system, versions[i].VersionKey.Version, versions[j].VersionKey.Version) < 0
			})
			found := false
			for _, v := range versions {
				if v.VersionKey.Version == current {
					found = true
				}
			}
			if !found {
				return notFoundErr(fmt.Errorf("version %s of %s/%s not found on deps.dev", current, system, name))
			}
			report := upgradeReport{System: system, Package: name, Current: current, DefaultVersion: defaultVersion(pkg), MaxProbe: maxProbe,
				CurrentAdvisories: make([]string, 0), Probed: make([]upgradeCandidate, 0), FetchFailures: make([]fetchFailure, 0)}
			candidates := upgradeCandidates(system, current, versions, includePre)
			curMajor := majorOf(current)
			var curV depsVersion
			if err := depsGet(ctx, c, versionPath(system, name, current), nil, &curV); err != nil {
				return wrapLookupErr(fmt.Sprintf("version %s/%s@%s", system, name, current), err)
			}
			report.CurrentAdvisories = curV.advisoryIDs()
			const batch = 6
			for start := 0; start < len(candidates) && report.ScannedVersions < maxProbe; start += batch {
				end := min(start+batch, len(candidates), start+(maxProbe-report.ScannedVersions))
				keys := make([]depsVersionKey, 0, end-start)
				for _, v := range candidates[start:end] {
					keys = append(keys, v.VersionKey)
				}
				got, fails := fetchVersions(ctx, c, keys, batch)
				report.FetchFailures = append(report.FetchFailures, fails...)
				report.ScannedVersions += len(keys)
				for _, pv := range candidates[start:end] {
					v, ok := got[pv.VersionKey.String()]
					if !ok {
						continue
					}
					cand := upgradeCandidate{Version: pv.VersionKey.Version, PublishedAt: pv.PublishedAt, IsDefault: pv.IsDefault, Advisories: v.advisoryIDs()}
					report.Probed = append(report.Probed, cand)
					if len(cand.Advisories) != 0 {
						continue
					}
					if report.NearestOverall == nil {
						cc := cand
						report.NearestOverall = &cc
					}
					if report.NearestSameMajor == nil && majorOf(pv.VersionKey.Version) == curMajor {
						cc := cand
						report.NearestSameMajor = &cc
					}
				}
				if report.NearestOverall != nil && (report.NearestSameMajor != nil || allOtherMajor(candidates[end:], curMajor)) {
					break
				}
			}
			warnFailures(cmd.ErrOrStderr(), "version", len(report.FetchFailures), report.ScannedVersions)
			if report.NearestOverall == nil {
				switch {
				case len(candidates) == 0 && includePre:
					report.Note = "no newer versions exist"
				case len(candidates) == 0:
					report.Note = "no newer stable versions exist"
				case len(report.FetchFailures) > 0:
					report.Note = fmt.Sprintf("checked %d of %d newer versions (%d lookups failed; see fetch_failures) without finding one confirmed free of advisories", report.ScannedVersions, len(candidates), len(report.FetchFailures))
				case report.ScannedVersions >= len(candidates):
					report.Note = fmt.Sprintf("checked all %d newer versions without finding one free of advisories", len(candidates))
				default:
					report.Note = fmt.Sprintf("checked %d of %d newer versions without finding one free of advisories; raise --max-probe to look further", report.ScannedVersions, len(candidates))
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s %s@%s has %d advisories\n", system, sanitizeText(name), sanitizeText(current), len(report.CurrentAdvisories))
			if report.NearestSameMajor != nil {
				fmt.Fprintf(w, "nearest clean in major %s: %s (%s)\n", curMajor, sanitizeText(report.NearestSameMajor.Version), report.NearestSameMajor.PublishedAt)
			} else {
				fmt.Fprintf(w, "nearest clean in major %s: none found\n", curMajor)
			}
			if report.NearestOverall != nil {
				fmt.Fprintf(w, "nearest clean overall: %s (%s)\n", sanitizeText(report.NearestOverall.Version), report.NearestOverall.PublishedAt)
			}
			if report.Note != "" {
				fmt.Fprintln(w, report.Note)
			}
			fmt.Fprintf(w, "default version: %s; versions checked: %d\n", sanitizeText(report.DefaultVersion), report.ScannedVersions)
			return nil
		},
	}
	cmd.Flags().IntVar(&maxProbe, "max-probe", 30, "Maximum newer versions to check for advisories")
	cmd.Flags().BoolVar(&includePre, "include-prerelease", false, "Also consider pre-release versions")
	return cmd
}

func allOtherMajor(rest []depsPackageVersion, major string) bool {
	for _, v := range rest {
		if majorOf(v.VersionKey.Version) == major {
			return false
		}
	}
	return true
}

// upgradeCandidates returns the non-deprecated versions newer than current,
// in ascending order for the package system, optionally without pre-releases.
func upgradeCandidates(system, current string, versions []depsPackageVersion, includePre bool) []depsPackageVersion {
	sorted := append([]depsPackageVersion{}, versions...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return compareVersionsFor(system, sorted[i].VersionKey.Version, sorted[j].VersionKey.Version) < 0
	})
	out := make([]depsPackageVersion, 0)
	for _, v := range sorted {
		if compareVersionsFor(system, v.VersionKey.Version, current) <= 0 || v.IsDeprecated {
			continue
		}
		if !includePre && isPrerelease(system, v.VersionKey.Version) {
			continue
		}
		out = append(out, v)
	}
	return out
}
