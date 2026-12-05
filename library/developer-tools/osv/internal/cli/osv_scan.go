// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"sort"
)

type vulnRef struct {
	ID          string   `json:"id"`
	Severity    string   `json:"severity,omitempty"`
	CVSS        *float64 `json:"cvss_v3,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Fixed       string   `json:"fixed_in,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
	FetchFailed bool     `json:"-"`
}

type depFinding struct {
	Source    string    `json:"source"`
	Ecosystem string    `json:"ecosystem"`
	Name      string    `json:"name"`
	Version   string    `json:"version"`
	Vulns     []vulnRef `json:"vulns"`
}

type scanResult struct {
	DependenciesScanned int              `json:"dependencies_scanned"`
	VulnerablePackages  int              `json:"vulnerable_packages"`
	UniqueVulns         int              `json:"unique_vulns"`
	SeverityCounts      map[string]int   `json:"severity_counts,omitempty"`
	Findings            []depFinding     `json:"findings"`
	Skipped             []skippedDep     `json:"skipped_dependencies,omitempty"`
	FetchFailures       []hydrateFailure `json:"fetch_failures,omitempty"`
	Note                string           `json:"note,omitempty"`
}

// runAudit looks up every dep in one or more batches and, when details is
// true, hydrates each unique advisory for severity, summary and fix data.
func runAudit(ctx context.Context, c osvClient, deps []dep, details bool) (*scanResult, error) {
	sortDeps(deps)
	ids, err := batchLookup(ctx, c, deps)
	if err != nil {
		return nil, err
	}
	res := &scanResult{DependenciesScanned: len(deps), Findings: []depFinding{}}
	unique := map[string]bool{}
	for i, d := range deps {
		if len(ids[i]) == 0 {
			continue
		}
		f := depFinding{Source: d.Source, Ecosystem: d.Ecosystem, Name: d.Name, Version: d.Version}
		for _, id := range ids[i] {
			unique[id] = true
			f.Vulns = append(f.Vulns, vulnRef{ID: id})
		}
		res.Findings = append(res.Findings, f)
	}
	res.VulnerablePackages = len(res.Findings)
	res.UniqueVulns = len(unique)
	if !details || len(unique) == 0 {
		return res, nil
	}
	list := make([]string, 0, len(unique))
	for id := range unique {
		list = append(list, id)
	}
	sort.Strings(list)
	records, failures := hydrate(ctx, c, list)
	res.FetchFailures = failures
	for fi := range res.Findings {
		f := &res.Findings[fi]
		d := dep{Ecosystem: f.Ecosystem, Name: f.Name, Version: f.Version}
		for vi := range f.Vulns {
			v, ok := records[f.Vulns[vi].ID]
			if !ok {
				f.Vulns[vi].FetchFailed = true
				continue
			}
			label, score := vulnSeverity(v)
			f.Vulns[vi].Severity = label
			if score >= 0 {
				s := score
				f.Vulns[vi].CVSS = &s
			}
			f.Vulns[vi].Summary = termSafe(v.Summary)
			f.Vulns[vi].Fixed = fixedVersionFor(v, d)
			f.Vulns[vi].Aliases = v.Aliases
		}
		f.Vulns = collapseAliases(f.Vulns)
		f.Name = termSafe(f.Name)
		f.Version = termSafe(f.Version)
		f.Source = termSafe(f.Source)
	}
	res.SeverityCounts = map[string]int{}
	counted := map[string]bool{}
	for _, f := range res.Findings {
		for _, v := range f.Vulns {
			if counted[v.ID] || v.Severity == "" {
				continue
			}
			counted[v.ID] = true
			res.SeverityCounts[v.Severity]++
		}
	}
	res.UniqueVulns = 0
	seenIDs := map[string]bool{}
	for _, f := range res.Findings {
		for _, v := range f.Vulns {
			if !seenIDs[v.ID] {
				seenIDs[v.ID] = true
				res.UniqueVulns++
			}
		}
	}
	if len(failures) > 0 {
		res.Note = fmt.Sprintf("%d of %d advisories could not be fetched; severity counts cover the remaining %d", len(failures), len(unique), len(unique)-len(failures))
	}
	return res, nil
}

// collapseAliases merges advisories for one package that describe the same
// vulnerability (for example a GO-xxxx record and its GHSA alias), keeping
// the record with the highest known severity and folding the other IDs into
// its aliases.
func collapseAliases(vulns []vulnRef) []vulnRef {
	if len(vulns) < 2 {
		return vulns
	}
	parent := make([]int, len(vulns))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	owner := map[string]int{}
	for i, v := range vulns {
		for _, key := range append([]string{v.ID}, v.Aliases...) {
			if j, ok := owner[key]; ok {
				parent[find(i)] = find(j)
			} else {
				owner[key] = i
			}
		}
	}
	groups := map[int][]int{}
	var order []int
	for i := range vulns {
		r := find(i)
		if _, ok := groups[r]; !ok {
			order = append(order, r)
		}
		groups[r] = append(groups[r], i)
	}
	out := make([]vulnRef, 0, len(order))
	for _, r := range order {
		members := groups[r]
		best := members[0]
		for _, m := range members[1:] {
			if vulns[best].FetchFailed && !vulns[m].FetchFailed {
				best = m
				continue
			}
			if !vulns[best].FetchFailed && vulns[m].FetchFailed {
				continue
			}
			if severityRank[vulns[m].Severity] > severityRank[vulns[best].Severity] {
				best = m
			}
		}
		rep := vulns[best]
		aliasSet := map[string]bool{}
		for _, m := range members {
			for _, a := range append([]string{vulns[m].ID}, vulns[m].Aliases...) {
				if a != rep.ID {
					aliasSet[a] = true
				}
			}
			if rep.Fixed == "" && vulns[m].Fixed != "" {
				rep.Fixed = vulns[m].Fixed
			}
		}
		rep.Aliases = make([]string, 0, len(aliasSet))
		for a := range aliasSet {
			rep.Aliases = append(rep.Aliases, a)
		}
		sort.Strings(rep.Aliases)
		out = append(out, rep)
	}
	return out
}
