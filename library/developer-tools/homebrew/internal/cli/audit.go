// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type auditEntry struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type auditResult struct {
	Input        string   `json:"input"`
	Kind         string   `json:"kind"`
	Current      string   `json:"current,omitempty"`
	Status       string   `json:"status"`
	Issues       []string `json:"issues"`
	Version      string   `json:"version,omitempty"`
	Replacement  string   `json:"replacement,omitempty"`
	Date         string   `json:"date,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	OpenFindings int      `json:"open_security_findings,omitempty"`
	Critical     int      `json:"critical_findings,omitempty"`
	High         int      `json:"high_findings,omitempty"`
	ConflictsIn  []string `json:"conflicts_in_set,omitempty"`
	Note         string   `json:"note,omitempty"`
	License      string   `json:"license,omitempty"`
}

type auditReport struct {
	Checked         int           `json:"checked"`
	Problems        int           `json:"problems"`
	SecurityChecked bool          `json:"security_checked"`
	Skipped         []string      `json:"skipped_third_party"`
	Results         []auditResult `json:"results"`
}

var brewfileLine = regexp.MustCompile(`^\s*(brew|cask)\s+["']([^"']+)["']`)

// parseBrewfile extracts brew and cask entries from Brewfile text.
// Third-party tap entries (user/tap/name) are returned separately.
func parseBrewfile(r io.Reader) ([]auditEntry, []string, error) {
	entries := make([]auditEntry, 0)
	skipped := make([]string, 0)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		m := brewfileLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		kind := "formula"
		if m[1] == "cask" {
			kind = "cask"
		}
		name := strings.TrimPrefix(strings.TrimPrefix(m[2], "homebrew/core/"), "homebrew/cask/")
		if strings.Count(name, "/") >= 2 {
			skipped = append(skipped, m[2])
			continue
		}
		entries = append(entries, auditEntry{Kind: kind, Name: name})
	}
	return entries, skipped, sc.Err()
}

func newNovelAuditCmd(flags *rootFlags) *cobra.Command {
	var brewfile, dbPath string
	var noSecurity, failOnFindings bool
	cmd := &cobra.Command{
		Use:   "audit [name...]",
		Short: "Check a Brewfile or list of names for deprecated, disabled, renamed, conflicting or vulnerable packages.",
		Long: "Audit a Brewfile (--brewfile) or names given as arguments against the synced catalog. Reports unknown names, " +
			"renamed entries (oldnames, aliases, old cask tokens), deprecated and disabled packages with replacement and date, " +
			"conflicts between entries in the set, and open security findings. Exits 1 when any problem is found.\n\n" +
			"Use this command to check a specific set of packages (a Brewfile or named list) for problems. Do NOT use this command to browse every deprecated package in Homebrew; use 'deprecated' instead.",
		Example:     "  homebrew-pp-cli audit wget jq --agent\n  homebrew-pp-cli audit --brewfile ./Brewfile --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "name=wget"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "audit")
			}
			entries := make([]auditEntry, 0)
			skipped := make([]string, 0)
			if brewfile != "" {
				f, err := os.Open(filepath.Clean(brewfile)) // #nosec G304 -- reading the user-named Brewfile is the command's purpose
				if err != nil {
					return usageErr(fmt.Errorf("opening Brewfile: %w", err))
				}
				e, s, err := parseBrewfile(f)
				_ = f.Close()
				if err != nil {
					return fmt.Errorf("reading Brewfile: %w", err)
				}
				entries, skipped = append(entries, e...), append(skipped, s...)
			}
			for _, a := range args {
				entries = append(entries, auditEntry{Kind: "auto", Name: a})
			}
			if len(entries) == 0 && len(skipped) == 0 {
				return usageErr(fmt.Errorf("give package names or --brewfile <path>"))
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, true, true)
			if err != nil {
				return err
			}
			defer closeFn()
			var findings map[string]brewSecurityFinding
			securityChecked := !noSecurity && liveEnrichmentAllowed(flags)
			if !noSecurity && !securityChecked {
				// --data-source local promises synced data only; the
				// security feed is live-only, so report it as unchecked.
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: security findings need the live API and were skipped under --data-source local (security_checked=false)")
			}
			if securityChecked {
				// A requested security check that cannot finish fails the
				// audit instead of reporting unchecked packages as ok.
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				findings, err = fetchSecurityFindings(cmd.Context(), c)
				if err != nil {
					return securityLookupErr(err)
				}
			}
			report := runAudit(cat, entries, findings)
			report.Skipped = skipped
			report.SecurityChecked = securityChecked
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), report, flags); err != nil {
					return err
				}
			} else {
				rows := make([]map[string]any, 0, len(report.Results))
				for _, r := range report.Results {
					rows = append(rows, map[string]any{"input": r.Input, "kind": r.Kind, "status": r.Status,
						"current": r.Current, "replacement": r.Replacement, "issues": strings.Join(r.Issues, "; ")})
				}
				if err := printAutoTable(cmd.OutOrStdout(), rows); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "\n%d checked, %d with problems", report.Checked, report.Problems)
				if len(skipped) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), ", %d third-party tap entries skipped", len(skipped))
				}
				fmt.Fprintln(cmd.OutOrStdout())
			}
			if failOnFindings && report.Problems > 0 {
				return &cliError{code: 1, err: fmt.Errorf("audit found problems in %d of %d entries", report.Problems, report.Checked)}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&brewfile, "brewfile", "", "Path to a Brewfile to audit (brew and cask lines)")
	cmd.Flags().BoolVar(&noSecurity, "no-security", false, "Skip the live security findings lookup")
	cmd.Flags().BoolVar(&failOnFindings, "fail-on-findings", true, "Exit 1 when any entry has a problem (set false to always exit 0)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

// runAudit checks each entry against the catalog. It is pure so tests
// can drive it with a fixture catalog.
func runAudit(cat *brewCatalog, entries []auditEntry, findings map[string]brewSecurityFinding) auditReport {
	report := auditReport{Results: make([]auditResult, 0, len(entries)), Skipped: []string{}}
	type resolved struct{ kind, name string }
	set := map[resolved]bool{}
	results := make([]auditResult, 0, len(entries))
	for _, e := range entries {
		r := auditResult{Input: e.Name, Kind: e.Kind, Issues: []string{}}
		fname, fok := "", false
		cname, cok := "", false
		if e.Kind != "cask" {
			fname, fok = cat.resolveFormula(e.Name)
		}
		if e.Kind != "formula" && !fok {
			cname, cok = cat.resolveCask(e.Name)
		}
		switch {
		case fok:
			f := cat.Formulae[fname]
			r.Kind, r.Current, r.Version, r.License = "formula", fname, f.Versions.Stable, f.License
			if typed := strings.TrimPrefix(e.Name, "homebrew/core/"); fname != typed {
				if containsString(f.Aliases, typed) {
					r.Note = "alias of " + fname
				} else {
					r.Issues = append(r.Issues, "renamed: use "+fname)
				}
			}
			if f.Disabled {
				r.Issues = append(r.Issues, "disabled")
				r.Replacement = firstNonEmpty(f.DisableReplacementFormula, f.DisableReplacementCask)
				r.Date, r.Reason = f.DisableDate, f.DisableReason
			} else if f.Deprecated {
				r.Issues = append(r.Issues, "deprecated")
				r.Replacement = firstNonEmpty(f.DeprecationReplacementFormula, f.DeprecationReplacementCask)
				r.Date, r.Reason = f.DeprecationDate, f.DeprecationReason
			}
			if s, ok := findings[fname]; ok && s.Open > 0 {
				r.OpenFindings, r.Critical, r.High = s.Open, s.Critical, s.High
				r.Issues = append(r.Issues, fmt.Sprintf("%d open security findings", s.Open))
			}
			set[resolved{"formula", fname}] = true
		case cok:
			ck := cat.Casks[cname]
			r.Kind, r.Current, r.Version = "cask", cname, ck.Version
			if cname != strings.TrimPrefix(e.Name, "homebrew/cask/") {
				r.Issues = append(r.Issues, "renamed: use "+cname)
			}
			if ck.Disabled {
				r.Issues = append(r.Issues, "disabled")
				r.Replacement = firstNonEmpty(ck.DisableReplacementCask, ck.DisableReplacementFormula)
				r.Date, r.Reason = ck.DisableDate, ck.DisableReason
			} else if ck.Deprecated {
				r.Issues = append(r.Issues, "deprecated")
				r.Replacement = firstNonEmpty(ck.DeprecationReplacementCask, ck.DeprecationReplacementFormula)
				r.Date, r.Reason = ck.DeprecationDate, ck.DeprecationReason
			}
			set[resolved{"cask", cname}] = true
		default:
			if r.Kind == "auto" {
				r.Kind = "unknown"
			}
			r.Issues = append(r.Issues, "not a current Homebrew/core formula or Homebrew/cask cask")
		}
		results = append(results, r)
	}
	for i := range results {
		r := &results[i]
		if r.Current == "" {
			continue
		}
		var conflicts []string
		if r.Kind == "formula" {
			conflicts = cat.Formulae[r.Current].ConflictsWith
			for _, c := range conflicts {
				if set[resolved{"formula", c}] {
					r.ConflictsIn = append(r.ConflictsIn, c)
				}
			}
		} else if ck := cat.Casks[r.Current]; ck.ConflictsWith != nil {
			for _, c := range ck.ConflictsWith.Cask {
				if set[resolved{"cask", c}] {
					r.ConflictsIn = append(r.ConflictsIn, c)
				}
			}
			for _, c := range ck.ConflictsWith.Formula {
				if set[resolved{"formula", c}] {
					r.ConflictsIn = append(r.ConflictsIn, c)
				}
			}
		}
		if len(r.ConflictsIn) > 0 {
			sort.Strings(r.ConflictsIn)
			r.Issues = append(r.Issues, "conflicts with "+strings.Join(r.ConflictsIn, ", "))
		}
	}
	for i := range results {
		r := &results[i]
		switch {
		case r.Current == "":
			r.Status = "unknown"
		case len(r.Issues) == 0:
			r.Status = "ok"
		default:
			r.Status = "problem"
			report.Problems++
		}
		if r.Current == "" {
			report.Problems++
		}
	}
	report.Checked = len(results)
	report.Results = results
	return report
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// securityLookupErr wraps a failed security-feed lookup while keeping the
// typed exit code: HTTP 429 stays a rate-limit exit 7, everything else that
// is not already classified is an API error (exit 5).
func securityLookupErr(err error) error {
	return classifyAPIErrorOnly(fmt.Errorf("security findings unavailable (pass --no-security to audit without them): %w", err))
}
