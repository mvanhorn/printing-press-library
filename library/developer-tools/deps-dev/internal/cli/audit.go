// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type auditAdvisory struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Aliases []string `json:"aliases"`
	CVSS3   *float64 `json:"cvss3_score"`
	URL     string   `json:"url"`
}

type auditNode struct {
	Name       string          `json:"name"`
	Version    string          `json:"version"`
	Relation   string          `json:"relation"`
	Path       []string        `json:"path"`
	Advisories []auditAdvisory `json:"advisories"`
	MaxCVSS3   float64         `json:"max_cvss3"`
}

type auditReport struct {
	System            string         `json:"system"`
	Package           string         `json:"package"`
	Version           string         `json:"version"`
	NodesTotal        int            `json:"nodes_total"`
	NodesChecked      int            `json:"nodes_checked"`
	VulnerableCount   int            `json:"vulnerable_count"`
	Vulnerable        []auditNode    `json:"vulnerable"`
	MissingProvenance []string       `json:"missing_provenance,omitempty"`
	GraphErrors       []fetchFailure `json:"graph_errors"`
	FetchFailures     []fetchFailure `json:"fetch_failures"`
	FailOnThreshold   float64        `json:"fail_on,omitempty"`
	ThresholdBreached bool           `json:"threshold_breached"`
}

func newNovelAuditCmd(flags *rootFlags) *cobra.Command {
	var failOn float64
	var provenance bool
	var concurrency int
	cmd := &cobra.Command{
		Use:   "audit <system> <package> [version]",
		Short: "List every node in a package's resolved dependency graph that carries a security advisory, with path, aliases and CVSS.",
		Long: "Use this command for vulnerabilities across the full resolved dependency graph. Do NOT use it for a single-package go/no-go summary; use 'vet' instead. Do NOT use it for license inventory; use 'licenses' instead.\n\n" +
			"Resolves the graph (npm, pypi, maven, cargo), checks every node's advisories with bounded concurrency, and caches the result for the offline 'affected' command. " +
			"The version defaults to the package's default version. Exit code 4 when --fail-on is set and any advisory reaches that CVSS v3 score.",
		Example: strings.Trim(`
  deps-dev-pp-cli audit npm express 4.18.2 --agent
  deps-dev-pp-cli audit maven org.apache.logging.log4j:log4j-core 2.14.1 --fail-on 9
  deps-dev-pp-cli audit pypi requests --provenance`, "\n"),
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
				return writeDryRun(cmd.OutOrStdout(), flags, "audit")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("audit needs <system> <package> [version]"))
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

			advIDs := map[string]bool{}
			for _, v := range versions {
				for _, id := range v.advisoryIDs() {
					advIDs[id] = true
				}
			}
			ids := make([]string, 0, len(advIDs))
			for id := range advIDs {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			advisories, advFailures := fetchAdvisories(ctx, c, ids, clampWorkers(concurrency))
			warnFailures(cmd.ErrOrStderr(), "advisory", len(advFailures), len(ids))
			failures = append(failures, advFailures...)

			paths := g.paths()
			report := auditReport{
				System:        system,
				Package:       args[1],
				Version:       version,
				NodesTotal:    len(g.Nodes),
				NodesChecked:  len(versions),
				Vulnerable:    make([]auditNode, 0),
				GraphErrors:   graphErrs,
				FetchFailures: failures,
			}
			cached := cachedGraph{System: system, Name: args[1], Version: version, GraphErrors: graphErrs}
			for i, n := range g.Nodes {
				v, ok := versions[n.VersionKey.String()]
				cn := cachedGraphNode{Name: n.VersionKey.Name, Version: n.VersionKey.Version, Relation: n.Relation, Path: nonNil(paths[i]), Advisories: []string{}, Unchecked: !ok}
				if ok {
					cn.Advisories = v.advisoryIDs()
					if provenance && len(v.SlsaProvenances) == 0 && len(v.Attestations) == 0 {
						report.MissingProvenance = append(report.MissingProvenance, n.VersionKey.String())
					}
				}
				cached.Nodes = append(cached.Nodes, cn)
				if !ok || len(v.AdvisoryKeys) == 0 {
					continue
				}
				node := auditNode{Name: n.VersionKey.Name, Version: n.VersionKey.Version, Relation: n.Relation, Path: nonNil(paths[i]), Advisories: make([]auditAdvisory, 0)}
				seen := map[string]bool{}
				for _, id := range v.advisoryIDs() {
					// Skip an advisory already listed on this node under another id
					// (OSV records often name each other as aliases).
					if seen[strings.ToUpper(id)] {
						continue
					}
					seen[strings.ToUpper(id)] = true
					a := advisories[id]
					for _, al := range a.Aliases {
						seen[strings.ToUpper(al)] = true
					}
					aa := auditAdvisory{ID: id, Title: a.Title, Aliases: nonNil(a.Aliases), URL: a.URL}
					if a.Cvss3Score > 0 {
						score := a.Cvss3Score
						aa.CVSS3 = &score
					}
					node.Advisories = append(node.Advisories, aa)
					if a.Cvss3Score > node.MaxCVSS3 {
						node.MaxCVSS3 = a.Cvss3Score
					}
				}
				report.Vulnerable = append(report.Vulnerable, node)
			}
			sort.SliceStable(report.Vulnerable, func(i, j int) bool { return report.Vulnerable[i].MaxCVSS3 > report.Vulnerable[j].MaxCVSS3 })
			report.VulnerableCount = len(report.Vulnerable)
			cacheGraph(ctx, cmd.ErrOrStderr(), cached, advisories)

			if failOn > 0 {
				report.FailOnThreshold = failOn
				for _, n := range report.Vulnerable {
					if n.MaxCVSS3 >= failOn {
						report.ThresholdBreached = true
					}
				}
			}
			if err := renderAudit(cmd, flags, report); err != nil {
				return err
			}
			if report.ThresholdBreached {
				return exitErr(4, fmt.Errorf("advisory with CVSS v3 >= %.1f found in %s@%s", failOn, args[1], version))
			}
			if failOn > 0 && (len(graphErrs) > 0 || len(failures) > 0) {
				// A gate that could not see every node must not pass silently.
				return apiErr(incompleteGateErr("--fail-on gate", len(graphErrs), len(failures)))
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&failOn, "fail-on", 0, "Exit 4 when any advisory has a CVSS v3 score at or above this value (0 disables; advisories with no CVSS v3 score report max_cvss3 0 and never trip it)")
	cmd.Flags().BoolVar(&provenance, "provenance", false, "Also list graph nodes that have no SLSA provenance or attestation")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel version lookups (1-16)")
	return cmd
}

func renderAudit(cmd *cobra.Command, flags *rootFlags, r auditReport) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), r, flags)
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s %s@%s: %d of %d dependencies have advisories\n", r.System, sanitizeText(r.Package), sanitizeText(r.Version), r.VulnerableCount, r.NodesTotal)
	rows := make([]map[string]any, 0, len(r.Vulnerable))
	for _, n := range r.Vulnerable {
		ids := make([]string, 0, len(n.Advisories))
		for _, a := range n.Advisories {
			label := a.ID
			if len(a.Aliases) > 0 {
				label += " (" + strings.Join(a.Aliases, ",") + ")"
			}
			ids = append(ids, label)
		}
		rows = append(rows, map[string]any{
			"package":    n.Name + "@" + n.Version,
			"relation":   n.Relation,
			"max_cvss3":  n.MaxCVSS3,
			"advisories": strings.Join(ids, "; "),
			"path":       strings.Join(n.Path, " > "),
		})
	}
	if len(rows) > 0 {
		if err := printAutoTable(w, sanitizeRows(rows)); err != nil {
			return err
		}
	}
	if len(r.MissingProvenance) > 0 {
		fmt.Fprintf(w, "\n%d nodes without SLSA provenance or attestation:\n  %s\n", len(r.MissingProvenance), sanitizeText(strings.Join(r.MissingProvenance, "\n  ")))
	}
	return nil
}
