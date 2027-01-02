// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:novel-static-reference SPDX license family table used to flag copyleft licenses.

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// License families, from least to most restrictive for reporting. A license
// is only "permissive" when it is on the explicit allowlist below; anything
// unrecognized is "unknown" and never counted as permissive.
const (
	famPermissive      = "permissive"
	famUnknown         = "unknown"
	famWeakCopyleft    = "weak-copyleft"
	famCopyleft        = "copyleft"
	famSourceAvailable = "source-available"
)

var familyRank = map[string]int{famPermissive: 0, famUnknown: 1, famWeakCopyleft: 2, famCopyleft: 3, famSourceAvailable: 4}

var permissiveIDs = map[string]bool{
	"MIT": true, "MIT-0": true, "X11": true, "0BSD": true, "APACHE-2.0": true, "APACHE-1.1": true,
	"ISC": true, "ZLIB": true, "UNLICENSE": true, "CC0-1.0": true, "WTFPL": true, "BSL-1.0": true,
	"PSF-2.0": true, "PYTHON-2.0": true, "PYTHON-2.0.1": true, "NCSA": true, "UPL-1.0": true,
	"POSTGRESQL": true, "BLUEOAK-1.0.0": true, "UNICODE-DFS-2016": true, "UNICODE-3.0": true,
	"CC-BY-3.0": true, "CC-BY-4.0": true, "MS-PL": true, "HPND": true, "CURL": true,
	"ARTISTIC-2.0": true, "AFL-2.1": true, "AFL-3.0": true, "ZPL-2.1": true, "OFL-1.1": true,
}

// Prefix tables are checked after the exact allowlist.
var (
	permissivePrefixes      = []string{"BSD-"}
	weakCopyleftPrefixes    = []string{"LGPL", "MPL", "EPL", "CDDL", "MS-RL", "CPL", "CECILL-C"}
	copyleftPrefixes        = []string{"AGPL", "GPL", "OSL", "EUPL", "CECILL", "SLEEPYCAT", "RPL", "CPAL"}
	sourceAvailablePrefixes = []string{"BUSL", "SSPL", "ELASTIC", "COMMONS-CLAUSE", "POLYFORM", "CONFLUENT"}
)

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// licenseIDFamily classifies one SPDX id.
func licenseIDFamily(id string) string {
	s := strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(id), "+"))
	switch {
	case s == "" || s == "NON-STANDARD" || s == "UNKNOWN" || s == "NOASSERTION":
		return famUnknown
	case hasAnyPrefix(s, sourceAvailablePrefixes) || (strings.HasPrefix(s, "CC-") && strings.Contains(s, "-NC")):
		return famSourceAvailable
	case hasAnyPrefix(s, weakCopyleftPrefixes):
		return famWeakCopyleft
	case hasAnyPrefix(s, copyleftPrefixes):
		return famCopyleft
	case permissiveIDs[s] || hasAnyPrefix(s, permissivePrefixes):
		return famPermissive
	}
	return famUnknown
}

// licenseFamily classifies an SPDX expression by its most restrictive id, so
// "MIT OR GPL-2.0" reports copyleft and "MIT AND LicenseRef-x" reports unknown.
func licenseFamily(spdx string) string {
	ids := spdxIDs(spdx)
	if len(ids) == 0 {
		return famUnknown
	}
	fam := famPermissive
	for _, id := range ids {
		if f := licenseIDFamily(id); familyRank[f] > familyRank[fam] {
			fam = f
		}
	}
	return fam
}

type licenseGroup struct {
	License  string   `json:"license"`
	Family   string   `json:"family"`
	Count    int      `json:"count"`
	Packages []string `json:"packages"`
}

type licenseReport struct {
	System               string         `json:"system"`
	Package              string         `json:"package"`
	Version              string         `json:"version"`
	NodesTotal           int            `json:"nodes_total"`
	NodesChecked         int            `json:"nodes_checked"`
	Groups               []licenseGroup `json:"groups"`
	CopyleftCount        int            `json:"copyleft_count"`
	WeakCopyleftCount    int            `json:"weak_copyleft_count"`
	SourceAvailableCount int            `json:"source_available_count"`
	UnknownCount         int            `json:"unknown_count"`
	Denied               []string       `json:"denied"`
	GraphErrors          []fetchFailure `json:"graph_errors"`
	FetchFailures        []fetchFailure `json:"fetch_failures"`
}

func newNovelLicensesCmd(flags *rootFlags) *cobra.Command {
	var deny string
	var concurrency int
	cmd := &cobra.Command{
		Use:   "licenses <system> <package> [version]",
		Short: "Group every dependency in the resolved graph by license, flag copyleft and unknown licenses, and fail on a deny list.",
		Long: "Use this command for license compliance across the full graph. Do NOT use it for vulnerabilities; use 'audit' instead.\n\n" +
			"Families come from a static SPDX prefix table (AGPL, GPL, LGPL, MPL, EUPL, SSPL, OSL, CDDL, EPL, CPAL are copyleft). " +
			"Exit code 4 when --deny matches any dependency's license.",
		Example: strings.Trim(`
  deps-dev-pp-cli licenses npm express 4.18.2
  deps-dev-pp-cli licenses pypi requests --deny AGPL-3.0,GPL-3.0 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:happy-args":       "system=npm;package=express;version=4.18.2",
			"pp:typed-exit-codes": "0,4",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "licenses")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("licenses needs <system> <package> [version]"))
			}
			system, err := normSystem(args[0])
			if err != nil {
				return err
			}
			if err := requireGraphSystem(system); err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := newFanoutClient(cmd, flags)
			if err != nil {
				return err
			}
			version := ""
			if len(args) > 2 {
				version = args[2]
			}
			version, err = resolveVersion(ctx, c, system, args[1], version)
			if err != nil {
				return err
			}
			g, versions, graphErrs, failures, err := loadGraph(ctx, c, system, args[1], version, clampWorkers(concurrency))
			if err != nil {
				return err
			}
			warnGraphErrors(cmd.ErrOrStderr(), graphErrs)
			warnFailures(cmd.ErrOrStderr(), "version", len(failures), len(g.Nodes))
			denySet := map[string]bool{}
			for _, d := range strings.Split(deny, ",") {
				if d = strings.ToUpper(strings.TrimSpace(d)); d != "" {
					denySet[d] = true
				}
			}
			groups := map[string]*licenseGroup{}
			report := licenseReport{System: system, Package: args[1], Version: version, NodesTotal: len(g.Nodes), NodesChecked: len(versions), Denied: make([]string, 0), GraphErrors: graphErrs, FetchFailures: failures, Groups: make([]licenseGroup, 0)}
			for _, n := range g.Nodes {
				v, ok := versions[n.VersionKey.String()]
				if !ok {
					continue
				}
				lic := strings.Join(v.Licenses, " AND ")
				if lic == "" {
					lic = "unknown"
				}
				grp := groups[lic]
				if grp == nil {
					grp = &licenseGroup{License: lic, Family: licenseFamily(lic)}
					groups[lic] = grp
				}
				grp.Count++
				grp.Packages = append(grp.Packages, n.VersionKey.String())
				for _, l := range v.Licenses {
					if licenseDenied(l, denySet) {
						report.Denied = append(report.Denied, n.VersionKey.String()+" ("+l+")")
					}
				}
			}
			for _, grp := range groups {
				sort.Strings(grp.Packages)
				switch grp.Family {
				case famCopyleft:
					report.CopyleftCount += grp.Count
				case famWeakCopyleft:
					report.WeakCopyleftCount += grp.Count
				case famSourceAvailable:
					report.SourceAvailableCount += grp.Count
				case famUnknown:
					report.UnknownCount += grp.Count
				}
				report.Groups = append(report.Groups, *grp)
			}
			sort.Slice(report.Groups, func(i, j int) bool {
				if report.Groups[i].Count != report.Groups[j].Count {
					return report.Groups[i].Count > report.Groups[j].Count
				}
				return report.Groups[i].License < report.Groups[j].License
			})
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), report, flags); err != nil {
					return err
				}
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s@%s: %d dependencies, %d copyleft, %d weak copyleft, %d source-available, %d unknown\n", system, sanitizeText(args[1]), sanitizeText(version), report.NodesChecked, report.CopyleftCount, report.WeakCopyleftCount, report.SourceAvailableCount, report.UnknownCount)
				rows := make([]map[string]any, 0, len(report.Groups))
				for _, grp := range report.Groups {
					sample := grp.Packages
					if len(sample) > 5 {
						sample = append(append([]string{}, sample[:5]...), fmt.Sprintf("+%d more", len(grp.Packages)-5))
					}
					rows = append(rows, map[string]any{"license": grp.License, "family": grp.Family, "count": grp.Count, "packages": strings.Join(sample, ", ")})
				}
				if err := printAutoTable(w, sanitizeRows(rows)); err != nil {
					return err
				}
			}
			if len(report.Denied) > 0 {
				return exitErr(4, fmt.Errorf("denied licenses found: %s", sanitizeText(strings.Join(report.Denied, ", "))))
			}
			if len(denySet) > 0 && (len(graphErrs) > 0 || len(failures) > 0) {
				return apiErr(incompleteGateErr("--deny gate", len(graphErrs), len(failures)))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&deny, "deny", "", "Comma-separated SPDX ids that fail the run with exit 4 (for example AGPL-3.0,GPL-3.0)")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel version lookups (1-16)")
	return cmd
}

// spdxIDs splits an SPDX expression ("(MIT OR Apache-2.0) AND BSD-3-Clause")
// into its license ids, dropping operators, parentheses and WITH exceptions.
func spdxIDs(expr string) []string {
	f := strings.FieldsFunc(expr, func(r rune) bool { return r == '(' || r == ')' || r == ' ' || r == '\t' })
	ids := make([]string, 0, len(f))
	skipNext := false
	for _, t := range f {
		u := strings.ToUpper(t)
		switch {
		case skipNext:
			skipNext = false
		case u == "AND" || u == "OR":
		case u == "WITH":
			skipNext = true
		default:
			ids = append(ids, u)
		}
	}
	return ids
}

// licenseDenied reports whether any id in the expression is denied. A denied
// "GPL-3.0" also matches "GPL-3.0-only", "GPL-3.0-or-later" and "GPL-3.0+".
func licenseDenied(expr string, deny map[string]bool) bool {
	for _, id := range spdxIDs(expr) {
		base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(id, "+"), "-ONLY"), "-OR-LATER")
		if deny[id] || deny[base] {
			return true
		}
	}
	return false
}
