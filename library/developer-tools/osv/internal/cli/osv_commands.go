// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/osv/internal/client"
)

const lockfileInputHelp = `Inputs are lockfile paths (package-lock.json, npm-shrinkwrap.json, go.sum,
requirements*.txt, Cargo.lock) or a comma-separated list of package URLs
starting with "pkg:" (pkg:npm/lodash@4.17.15,pkg:pypi/django@3.2.0).
Lockfiles are parsed as data only; no package manager or project code runs.`

func newOSVScanCmd(flags *rootFlags) *cobra.Command {
	var noDetails bool
	cmd := &cobra.Command{
		Use:   "scan <lockfile|pkg:...>...",
		Short: "Check every dependency in one or more lockfiles against OSV in batched lookups",
		Long: "Check every dependency in one or more lockfiles against OSV using /v1/querybatch (1000 packages per request, following next_page_token), then fetch each advisory for severity, summary and fixed versions.\n\n" + lockfileInputHelp +
			"\n\nUse this to list findings. For upgrade targets use 'fixes'; for a CI pass/fail use 'gate'.",
		Example: strings.Trim(`
  osv-pp-cli scan package-lock.json
  osv-pp-cli scan go.sum Cargo.lock --agent
  osv-pp-cli scan pkg:npm/lodash@4.17.15,pkg:pypi/django@3.2.0 --no-details`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "input=pkg:npm/lodash@4.17.15,pkg:npm/minimist@1.2.0"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "scan")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(errors.New("at least one lockfile or pkg: package URL is required"))
			}
			deps, skipped, err := loadDepInputs(args)
			if err != nil {
				return usageErr(err)
			}
			deps = dogfoodCap(deps, 50)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := runAudit(ctx, c, deps, !noDetails)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(skipped) > 0 {
				res.Skipped = sanitizeSkipped(skipped)
			}
			warnFailures(cmd, res)
			warnSkipped(cmd, skipped)
			return printOSVReport(cmd.OutOrStdout(), res, res.Findings, flags, "dep_source", "reason", "error", "fixed_in", "severity", "aliases", "summary")
		},
	}
	cmd.Flags().BoolVar(&noDetails, "no-details", false, "Skip fetching each advisory (IDs only, no severity or fixed versions)")
	return cmd
}

// printOSVReport renders the full report object in JSON/agent modes, and
// explicitly renders the primary row slice in --csv, --plain, and --quiet
// modes so auxiliary arrays (skipped_dependencies, fetch_failures,
// expired_ignores) never collapse tabular output into a single envelope row.
func printOSVReport(w io.Writer, report, rows any, flags *rootFlags, keep ...string) error {
	if flags != nil && (flags.csv || flags.plain || flags.quiet) {
		return printJSONFilteredKeep(w, rows, flags, keep...)
	}
	return printJSONFilteredKeep(w, report, flags, keep...)
}

func warnFailures(cmd *cobra.Command, res *scanResult) {
	if res != nil && res.Note != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+res.Note)
	}
}

func warnSkipped(cmd *cobra.Command, skipped []skippedDep) {
	if len(skipped) == 0 {
		return
	}
	noun := "dependencies"
	if len(skipped) == 1 {
		noun = "dependency"
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "warning: skipped %d %s with unsupported non-registry sources (see skipped_dependencies)\n", len(skipped), noun)
}

type fixRow struct {
	Source             string   `json:"source"`
	Ecosystem          string   `json:"ecosystem"`
	Name               string   `json:"name"`
	Version            string   `json:"current_version"`
	MinimumSafe        string   `json:"minimum_safe_version,omitempty"`
	Advisories         []string `json:"advisories"`
	UnfixedBy          []string `json:"no_fix_available,omitempty"`
	DetailsUnavailable []string `json:"details_unavailable,omitempty"`
	MaxSeverity        string   `json:"max_severity,omitempty"`
	FullyFixable       bool     `json:"fully_fixable"`
	Note               string   `json:"note,omitempty"`
	SearchStatus       string   `json:"search_status,omitempty"`
	LastChecked        string   `json:"last_checked_version,omitempty"`
	StillBlocked       []string `json:"still_affected_by,omitempty"`
	NextToCheck        string   `json:"next_candidate_version,omitempty"`
}

// applySafeSearch records a safe-version search on a fixes row. Only a safe
// result sets minimum_safe_version; an incomplete search is reported as
// such and never as "no fix available".
func applySafeSearch(row *fixRow, s safeSearch) {
	row.SearchStatus = s.Status
	switch s.Status {
	case safeFound:
		row.MinimumSafe = s.Version
		row.FullyFixable = true
	case safeNoFix:
		row.UnfixedBy = append(row.UnfixedBy, s.Blocking...)
		row.LastChecked = s.Candidate
		row.Note = "no released version clears every advisory; " + s.Candidate + " is affected by advisories with no later fix"
	case safeSearchIncomplete:
		row.LastChecked = s.Candidate
		row.StillBlocked = s.Blocking
		row.NextToCheck = s.Next
		row.Note = fmt.Sprintf("search stopped after %d upgrade steps; %s is still affected; %s was not checked and may be safe", s.Rounds, s.Candidate, s.Next)
	}
}

// buildFixRow computes the upgrade recommendation for one vulnerable
// dependency. Failed advisory fetches produce an incomplete result with
// details_unavailable rather than misreporting no_fix_available.
func buildFixRow(ctx context.Context, c osvClient, f depFinding) (fixRow, error) {
	row := fixRow{Source: f.Source, Ecosystem: f.Ecosystem, Name: f.Name, Version: f.Version, Advisories: []string{}}
	candidate := ""
	for _, v := range f.Vulns {
		row.Advisories = append(row.Advisories, v.ID)
		if severityRank[v.Severity] > severityRank[row.MaxSeverity] {
			row.MaxSeverity = v.Severity
		}
		if v.FetchFailed {
			row.DetailsUnavailable = append(row.DetailsUnavailable, v.ID)
			continue
		}
		if v.Fixed == "" {
			row.UnfixedBy = append(row.UnfixedBy, v.ID)
			continue
		}
		if candidate == "" || compareEcoVersions(f.Ecosystem, v.Fixed, candidate) > 0 {
			candidate = v.Fixed
		}
	}
	switch {
	case len(row.DetailsUnavailable) > 0:
		row.SearchStatus = safeDetailsIncomplete
		if len(row.UnfixedBy) > 0 {
			row.Note = "advisory details unavailable for some advisories, and other advisories have no released fix"
		} else {
			row.Note = "advisory details unavailable; upgrade target could not be determined"
		}
	case len(row.UnfixedBy) > 0:
		row.SearchStatus = safeNoFix
		row.Note = "no released version fixes every advisory for the current version"
	case candidate == "":
		row.SearchStatus = safeDetailsIncomplete
		row.Note = "advisory details unavailable; no upgrade target computed"
	default:
		search, verr := resolveSafeVersion(ctx, c, dep{Ecosystem: f.Ecosystem, Name: f.Name}, candidate)
		if verr != nil {
			return fixRow{}, verr
		}
		applySafeSearch(&row, search)
	}
	return row, nil
}

func newNovelFixesCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fixes <lockfile|pkg:...>...",
		Short: "Get the minimum safe upgrade version for every vulnerable dependency in your lockfiles.",
		Long: "Use this to get the minimum safe upgrade target for every vulnerable dependency in one or more lockfiles. Do NOT use it to compare two specific versions of one package; use 'bump-check'. For raw vuln listings use 'scan'.\n\n" +
			"The minimum safe version starts at the highest per-advisory fixed version above the current version, then is re-checked against OSV: while that version is still affected, it moves to the next fix those advisories name, until a version with no known advisories is found. Advisories with no reachable fix are listed under no_fix_available and no target is reported. If an advisory record cannot be fetched, search_status is incomplete with those IDs under details_unavailable rather than no_fix_available. If the search reaches its step limit while still moving up, search_status is search_incomplete with the last version checked and the advisories still affecting it.\n\n" + lockfileInputHelp,
		Example: strings.Trim(`
  osv-pp-cli fixes package-lock.json --agent
  osv-pp-cli fixes pkg:npm/lodash@4.17.15`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "input=pkg:npm/lodash@4.17.15"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fixes")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(errors.New("at least one lockfile or pkg: package URL is required"))
			}
			deps, skipped, err := loadDepInputs(args)
			if err != nil {
				return usageErr(err)
			}
			deps = dogfoodCap(deps, 50)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := runAudit(ctx, c, deps, true)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			warnFailures(cmd, res)
			warnSkipped(cmd, skipped)
			rows := make([]fixRow, 0, len(res.Findings))
			for _, f := range res.Findings {
				row, rerr := buildFixRow(ctx, c, f)
				if rerr != nil {
					return classifyAPIError(cmd.OutOrStdout(), rerr, flags)
				}
				rows = append(rows, row)
			}
			out := map[string]any{
				"dependencies_scanned": res.DependenciesScanned,
				"fixes":                rows,
			}
			if len(res.FetchFailures) > 0 {
				out["status"] = "incomplete"
				out["fetch_failures"] = res.FetchFailures
			}
			if len(skipped) > 0 {
				out["skipped_dependencies"] = sanitizeSkipped(skipped)
			}
			return printOSVReport(cmd.OutOrStdout(), out, rows, flags,
				"minimum_safe_version", "no_fix_available", "details_unavailable",
				"note", "search_status", "last_checked_version", "still_affected_by",
				"next_candidate_version", "max_severity", "dep_source", "reason", "error")
		},
	}
	return cmd
}

type ignoreEntry struct {
	ID     string `json:"id"`
	Until  string `json:"until,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// parseIgnoreFile reads lines of "ID [until=YYYY-MM-DD] [# reason]".
func parseIgnoreFile(path string, now time.Time) (active map[string]ignoreEntry, expired []ignoreEntry, err error) {
	data, err := readCapped(path)
	if err != nil {
		return nil, nil, err
	}
	active = map[string]ignoreEntry{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for sc.Scan() {
		line++
		text := sc.Text()
		reason := ""
		if i := strings.Index(text, "#"); i >= 0 {
			reason = strings.TrimSpace(text[i+1:])
			text = text[:i]
		}
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		e := ignoreEntry{ID: fields[0], Reason: reason}
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(f, "until="); ok {
				if _, perr := time.Parse("2006-01-02", v); perr != nil {
					return nil, nil, fmt.Errorf("%s line %d: until=%q is not a YYYY-MM-DD date", path, line, v)
				}
				e.Until = v
			}
		}
		if e.Until != "" {
			t, _ := time.Parse("2006-01-02", e.Until)
			if now.After(t.Add(24 * time.Hour)) {
				expired = append(expired, e)
				continue
			}
		}
		active[e.ID] = e
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}
	return active, expired, nil
}

func newNovelGateCmd(flags *rootFlags) *cobra.Command {
	var failOn, ignoreFile string
	cmd := &cobra.Command{
		Use:   "gate <lockfile|pkg:...>...",
		Short: "Fail a build only when a dependency has a vulnerability at or above a severity threshold, with expiring ignores.",
		Long: "Use this in CI to pass or fail a build at a severity threshold, with expiring ignores. Do NOT use it to browse findings; use 'scan'. For upgrade targets use 'fixes'.\n\n" +
			"Severity comes from the advisory's database_specific.severity, else from its CVSS v3 base score. Advisories with no severity data count as UNKNOWN and fail only with --fail-on unknown.\n\n" +
			"--ignore-file lines look like: GHSA-xxxx-xxxx-xxxx until=2027-01-31 # reason. Expired entries stop applying and are reported.\n\n" +
			"Exit codes: 0 pass, 1 one or more advisories at or above the threshold (status fail), 2 usage error, 5 some advisories could not be fetched and rated (status incomplete).\n\n" + lockfileInputHelp,
		Example: strings.Trim(`
  osv-pp-cli gate go.sum --fail-on high
  osv-pp-cli gate package-lock.json --fail-on critical --ignore-file .osvignore --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "input=pkg:npm/left-pad@1.3.0;--fail-on=high", "pp:typed-exit-codes": "0,1"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gate")
			}
			threshold := normalizeSeverity(failOn)
			if strings.EqualFold(failOn, "unknown") {
				threshold = "UNKNOWN"
			}
			if threshold == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--fail-on must be one of low, moderate, high, critical, unknown (got %q)", failOn))
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(errors.New("at least one lockfile or pkg: package URL is required"))
			}
			var ignores map[string]ignoreEntry
			var expired []ignoreEntry
			if ignoreFile != "" {
				var err error
				ignores, expired, err = parseIgnoreFile(ignoreFile, time.Now())
				if err != nil {
					return usageErr(err)
				}
				for _, e := range expired {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: ignore for %s expired on %s and no longer applies\n", termSafe(e.ID), termSafe(e.Until))
				}
			}
			deps, skipped, err := loadDepInputs(args)
			if err != nil {
				return usageErr(err)
			}
			deps = dogfoodCap(deps, 50)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := runAudit(ctx, c, deps, true)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			warnFailures(cmd, res)
			warnSkipped(cmd, skipped)
			type gateHit struct {
				Source    string `json:"source"`
				Ecosystem string `json:"ecosystem"`
				Name      string `json:"name"`
				Version   string `json:"version"`
				vulnRef
			}
			failing := []gateHit{}
			var ignored []gateHit
			below, unknown := 0, 0
			for _, f := range res.Findings {
				for _, v := range f.Vulns {
					hit := gateHit{Source: f.Source, Ecosystem: f.Ecosystem, Name: f.Name, Version: f.Version, vulnRef: v}
					if _, ok := ignores[v.ID]; ok {
						ignored = append(ignored, hit)
						continue
					}
					if isIgnoredAlias(ignores, v.Aliases) {
						ignored = append(ignored, hit)
						continue
					}
					sev := v.Severity
					if sev == "" {
						sev = "UNKNOWN"
					}
					if sev == "UNKNOWN" {
						unknown++
					}
					if severityRank[sev] >= severityRank[threshold] && (sev != "UNKNOWN" || threshold == "UNKNOWN") {
						failing = append(failing, hit)
					} else {
						below++
					}
				}
			}
			sort.SliceStable(failing, func(i, j int) bool {
				return severityRank[failing[i].Severity] > severityRank[failing[j].Severity]
			})
			status := gateStatus(len(failing), len(res.FetchFailures))
			sevCounts := res.SeverityCounts
			if sevCounts == nil {
				sevCounts = map[string]int{}
			}
			if expired == nil {
				expired = []ignoreEntry{}
			}
			out := map[string]any{
				"status":               status,
				"threshold":            threshold,
				"dependencies_scanned": res.DependenciesScanned,
				"failing":              failing,
				"below_threshold":      below,
				"ignored":              len(ignored),
				"expired_ignores":      expired,
				"severity_counts":      sevCounts,
			}
			if len(res.FetchFailures) > 0 {
				out["fetch_failures"] = res.FetchFailures
			}
			if len(skipped) > 0 {
				out["skipped_dependencies"] = sanitizeSkipped(skipped)
			}
			if err := printOSVReport(cmd.OutOrStdout(), out, failing, flags, "dep_source", "reason", "error", "fixed_in", "severity", "aliases", "until"); err != nil {
				return err
			}
			if len(failing) > 0 {
				return &cliError{code: 1, err: fmt.Errorf("gate failed: %d advisories at or above %s", len(failing), threshold)}
			}
			if len(res.FetchFailures) > 0 {
				return apiErr(fmt.Errorf("gate could not rate %d advisories (see fetch_failures); refusing to pass", len(res.FetchFailures)))
			}
			if unknown > 0 && threshold != "UNKNOWN" {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d advisories have no severity rating and were not counted against --fail-on %s; use --fail-on unknown to fail on them\n", unknown, strings.ToLower(threshold))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&failOn, "fail-on", "high", "Minimum severity that fails the gate: low, moderate, high, critical, or unknown")
	cmd.Flags().StringVar(&ignoreFile, "ignore-file", "", "File of advisory IDs to ignore, one per line, with optional until=YYYY-MM-DD expiry")
	return cmd
}

// gateStatus reports fail when any advisory crosses the threshold,
// incomplete when some advisories could not be fetched and rated, else pass.
// It always matches the exit code: 1 for fail, 5 for incomplete, 0 for pass.
func gateStatus(failing, fetchFailures int) string {
	switch {
	case failing > 0:
		return "fail"
	case fetchFailures > 0:
		return "incomplete"
	}
	return "pass"
}

func isIgnoredAlias(ignores map[string]ignoreEntry, aliases []string) bool {
	for _, a := range aliases {
		if _, ok := ignores[a]; ok {
			return true
		}
	}
	return false
}

func newNovelDiffCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "diff <old-lockfile|pkg:...> <new-lockfile|pkg:...>",
		Short: "See which vulnerabilities a lockfile change introduces, resolves, or leaves in place.",
		Long: "Use this to see which vulns a lockfile change adds or removes, for example base branch vs PR. Do NOT use it for a single lockfile; use 'scan' or 'gate'.\n\n" +
			"Both sides are looked up in the same batch. A vuln is keyed by advisory ID plus package name, so an advisory that moves to a different package counts as resolved and introduced.\n\n" + lockfileInputHelp,
		Example: strings.Trim(`
  osv-pp-cli diff base/package-lock.json package-lock.json --agent
  osv-pp-cli diff pkg:npm/lodash@4.17.15 pkg:npm/lodash@4.17.20`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "old=pkg:npm/lodash@4.17.15;new=pkg:npm/lodash@4.17.20"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "diff")
			}
			if len(args) != 2 {
				_ = cmd.Usage()
				return usageErr(errors.New("diff needs exactly two inputs: <old> <new>"))
			}
			oldDeps, oldSkipped, err := loadDepInputs(args[:1])
			if err != nil {
				return usageErr(err)
			}
			newDeps, newSkipped, err := loadDepInputs(args[1:])
			if err != nil {
				return usageErr(err)
			}
			if len(oldSkipped) > 0 || len(newSkipped) > 0 {
				warnSkipped(cmd, append(append([]skippedDep{}, oldSkipped...), newSkipped...))
			}
			oldDeps = dogfoodCap(oldDeps, 25)
			newDeps = dogfoodCap(newDeps, 25)
			all := append(append([]dep{}, oldDeps...), newDeps...)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			ids, err := batchLookup(ctx, c, all)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			type diffRow struct {
				ID        string `json:"id"`
				Ecosystem string `json:"ecosystem"`
				Name      string `json:"name"`
				Version   string `json:"version"`
			}
			collect := func(deps []dep, offset int) map[string]diffRow {
				m := map[string]diffRow{}
				for i, d := range deps {
					for _, id := range ids[offset+i] {
						m[id+"\x00"+d.Ecosystem+"\x00"+d.Name] = diffRow{ID: id, Ecosystem: d.Ecosystem, Name: d.Name, Version: d.Version}
					}
				}
				return m
			}
			oldSet := collect(oldDeps, 0)
			newSet := collect(newDeps, len(oldDeps))
			introduced, resolved, unchanged := []diffRow{}, []diffRow{}, []diffRow{}
			for k, r := range newSet {
				if _, ok := oldSet[k]; ok {
					unchanged = append(unchanged, r)
				} else {
					introduced = append(introduced, r)
				}
			}
			for k, r := range oldSet {
				if _, ok := newSet[k]; !ok {
					resolved = append(resolved, r)
				}
			}
			for _, s := range [][]diffRow{introduced, resolved, unchanged} {
				sort.Slice(s, func(i, j int) bool {
					if s[i].Name != s[j].Name {
						return s[i].Name < s[j].Name
					}
					return s[i].ID < s[j].ID
				})
			}
			out := map[string]any{
				"old":        args[0],
				"new":        args[1],
				"introduced": introduced,
				"resolved":   resolved,
				"unchanged":  unchanged,
			}
			if len(oldSkipped) > 0 {
				out["skipped_old"] = sanitizeSkipped(oldSkipped)
			}
			if len(newSkipped) > 0 {
				out["skipped_new"] = sanitizeSkipped(newSkipped)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, "dep_source", "reason")
		},
	}
	return cmd
}

func newNovelExposedCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exposed <vuln-id> <lockfile|pkg:...>...",
		Short: "Answer whether a CVE or GHSA affects any of your lockfiles, matching through aliases.",
		Long:  "Fetches the advisory, collects its ID and aliases (not related advisories, which are different vulnerabilities), scans every lockfile, and reports each dependency whose OSV results match any of them. A CVE ID that only appears as an alias of a GHSA record still matches.\n\n" + lockfileInputHelp,
		Example: strings.Trim(`
  osv-pp-cli exposed CVE-2021-23337 package-lock.json --agent
  osv-pp-cli exposed GHSA-35jh-r3h4-6jhm pkg:npm/lodash@4.17.15`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "id=CVE-2021-23337;input=pkg:npm/lodash@4.17.15"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "exposed")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(errors.New("exposed needs a vulnerability ID and at least one lockfile or pkg: package URL"))
			}
			id := strings.TrimSpace(args[0])
			deps, skipped, err := loadDepInputs(args[1:])
			if err != nil {
				return usageErr(err)
			}
			warnSkipped(cmd, skipped)
			deps = dogfoodCap(deps, 50)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			match := map[string]string{strings.ToUpper(id): id}
			advisoryFound := true
			v, err := fetchVuln(ctx, c, id)
			if err != nil {
				if !isNotFound(err) {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				advisoryFound = false
			} else {
				for _, a := range append([]string{v.ID}, v.Aliases...) {
					match[strings.ToUpper(a)] = a
				}
			}
			sortDeps(deps)
			ids, err := batchLookup(ctx, c, deps)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			type hit struct {
				Source    string `json:"source"`
				Ecosystem string `json:"ecosystem"`
				Name      string `json:"name"`
				Version   string `json:"version"`
				MatchedID string `json:"matched_id"`
			}
			// A dependency matches when an advisory returned for it is one of
			// the query IDs or lists one of them as an alias. Hydrating the
			// returned records catches a CVE that only exists as an alias of
			// a GHSA record (GET /v1/vulns/CVE-... returns 404).
			var candidates []string
			for i := range deps {
				for _, vid := range ids[i] {
					if _, ok := match[strings.ToUpper(vid)]; !ok {
						candidates = append(candidates, vid)
					}
				}
			}
			records, failures := hydrate(ctx, c, uniqueSorted(candidates))
			hits := []hit{}
			for i, d := range deps {
				for _, vid := range exposureMatches(ids[i], match, records) {
					hits = append(hits, hit{Source: d.Source, Ecosystem: d.Ecosystem, Name: d.Name, Version: d.Version, MatchedID: vid})
				}
			}
			matchIDs := make([]string, 0, len(match))
			for _, canonical := range match {
				matchIDs = append(matchIDs, canonical)
			}
			sort.Strings(matchIDs)
			out := map[string]any{
				"query":                id,
				"advisory_found":       advisoryFound,
				"matched_ids":          matchIDs,
				"exposed":              len(hits) > 0,
				"dependencies_scanned": len(deps),
				"hits":                 hits,
			}
			if !advisoryFound {
				out["note"] = "advisory not found by ID in OSV; matched on the ID and on the aliases of each dependency's advisories"
			}
			if len(skipped) > 0 {
				out["skipped_dependencies"] = sanitizeSkipped(skipped)
			}
			if len(failures) > 0 {
				out["fetch_failures"] = failures
				if len(hits) == 0 {
					out["exposed"] = nil
					out["status"] = "incomplete"
					if err := printOSVReport(cmd.OutOrStdout(), out, hits, flags, "dep_source", "reason", "error", "matched_id"); err != nil {
						return err
					}
					return apiErr(fmt.Errorf("could not fetch %d advisories to check aliases; exposure unknown", len(failures)))
				}
				noun := "advisories"
				if len(failures) == 1 {
					noun = "advisory"
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not fetch %d %s to check aliases; more dependencies may be exposed\n", len(failures), noun)
			}
			return printOSVReport(cmd.OutOrStdout(), out, hits, flags, "dep_source", "reason", "error", "matched_id")
		},
	}
	return cmd
}

// exposureMatches returns the advisory IDs from ids that match the query
// set directly or through their aliases.
func exposureMatches(ids []string, match map[string]string, records map[string]*osvVuln) []string {
	var out []string
	for _, vid := range ids {
		if _, ok := match[strings.ToUpper(vid)]; ok {
			out = append(out, vid)
			continue
		}
		if r := records[vid]; r != nil {
			for _, a := range r.Aliases {
				if _, ok := match[strings.ToUpper(a)]; ok {
					out = append(out, vid)
					break
				}
			}
		}
	}
	return out
}

// maxSafeVersionRounds bounds how many fix-version hops resolveSafeVersion
// follows. Each round moves the candidate strictly upward, so the search
// converges; the cap only guards against pathological advisory chains.
var maxSafeVersionRounds = 25

// Safe-version search outcomes.
const (
	safeFound             = "safe"
	safeNoFix             = "no_fix_available"
	safeSearchIncomplete  = "search_incomplete"
	safeDetailsIncomplete = "incomplete"
)

// safeSearch is the result of resolveSafeVersion. Version is set only when
// Status is safe. Candidate is the last version checked and Blocking the
// advisories still affecting it (no_fix_available or search_incomplete);
// the two always describe the same checked version. Next is the unchecked
// version a search_incomplete result would have tried next.
type safeSearch struct {
	Status    string
	Version   string
	Candidate string
	Blocking  []string
	Next      string
	Rounds    int
}

// resolveSafeVersion checks candidate against OSV and, while it is still
// affected, moves to the highest fix any blocking advisory names above the
// current candidate. The candidate only moves up. It stops with safe when a
// version has no advisories, no_fix_available when a blocking advisory has
// no fix above the candidate, and search_incomplete when the round cap is
// reached while the search is still progressing.
func resolveSafeVersion(ctx context.Context, c osvClient, d dep, candidate string) (safeSearch, error) {
	var lastChecked string
	var blocking []string
	for round := 1; round <= maxSafeVersionRounds; round++ {
		lastChecked = candidate
		d.Version = candidate
		ids, err := batchLookup(ctx, c, []dep{d})
		if err != nil {
			return safeSearch{}, err
		}
		if len(ids[0]) == 0 {
			return safeSearch{Status: safeFound, Version: candidate, Candidate: candidate, Rounds: round}, nil
		}
		blocking = ids[0]
		records, failures := hydrate(ctx, c, ids[0])
		if len(failures) > 0 {
			return safeSearch{}, fmt.Errorf("checking %s@%s: could not fetch %s: %s", d.Name, candidate, failures[0].ID, failures[0].Error)
		}
		next := ""
		var unfixable []string
		for _, id := range ids[0] {
			fix := fixedVersionFor(records[id], d)
			if fix == "" || compareEcoVersions(d.Ecosystem, fix, candidate) <= 0 {
				unfixable = append(unfixable, id)
				continue
			}
			if next == "" || compareEcoVersions(d.Ecosystem, fix, next) > 0 {
				next = fix
			}
		}
		if len(unfixable) > 0 {
			return safeSearch{Status: safeNoFix, Candidate: candidate, Blocking: unfixable, Rounds: round}, nil
		}
		candidate = next
	}
	// candidate has moved past the last checked version; report the checked
	// version with its own blockers and the unchecked next step separately.
	return safeSearch{Status: safeSearchIncomplete, Candidate: lastChecked, Blocking: blocking, Next: candidate, Rounds: maxSafeVersionRounds}, nil
}

func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

func newNovelBumpCheckCmd(flags *rootFlags) *cobra.Command {
	var from, to string
	cmd := &cobra.Command{
		Use:   "bump-check <ecosystem> <package>",
		Short: "Compare two versions of one package and see which advisories the upgrade fixes and which remain.",
		Long: "Use this to check one package's specific upgrade before making it. Do NOT use it on lockfiles; use 'fixes' to find the safe target for every dependency.\n\n" +
			"Ecosystem names follow OSV: npm, PyPI, Go, crates.io, Maven, RubyGems, NuGet, Packagist.",
		Example: strings.Trim(`
  osv-pp-cli bump-check npm lodash --from 4.17.15 --to 4.17.20
  osv-pp-cli bump-check PyPI django --from 3.2.0 --to 3.2.25 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "ecosystem=npm;package=lodash;--from=4.17.15;--to=4.17.20"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bump-check")
			}
			if len(args) != 2 {
				_ = cmd.Usage()
				return usageErr(errors.New("bump-check needs <ecosystem> <package>"))
			}
			if from == "" || to == "" {
				_ = cmd.Usage()
				return usageErr(errors.New("--from and --to are required"))
			}
			deps := []dep{
				{Ecosystem: args[0], Name: args[1], Version: from},
				{Ecosystem: args[0], Name: args[1], Version: to},
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			ids, err := batchLookup(ctx, c, deps)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			fromSet := map[string]bool{}
			for _, id := range ids[0] {
				fromSet[id] = true
			}
			toSet := map[string]bool{}
			for _, id := range ids[1] {
				toSet[id] = true
			}
			fixed, remaining, introduced := []string{}, []string{}, []string{}
			for _, id := range ids[0] {
				if toSet[id] {
					remaining = append(remaining, id)
				} else {
					fixed = append(fixed, id)
				}
			}
			for _, id := range ids[1] {
				if !fromSet[id] {
					introduced = append(introduced, id)
				}
			}
			if len(ids[0]) == 0 && len(ids[1]) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: OSV lists no advisories for either version; check the ecosystem and package name spelling")
			}
			return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
				"ecosystem":          args[0],
				"package":            args[1],
				"from":               from,
				"to":                 to,
				"fixed_by_bump":      fixed,
				"still_present":      remaining,
				"introduced_by_bump": introduced,
				"safe_after_bump":    len(remaining) == 0 && len(introduced) == 0,
			}, flags)
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "Current version")
	cmd.Flags().StringVar(&to, "to", "", "Target version")
	return cmd
}
