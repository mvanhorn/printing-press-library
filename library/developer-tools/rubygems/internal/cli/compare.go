// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type depChange struct {
	Name string `json:"name"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

type depDiff struct {
	Added   []depChange `json:"added"`
	Removed []depChange `json:"removed"`
	Changed []depChange `json:"changed"`
}

type compareReport struct {
	Gem               string           `json:"gem"`
	From              string           `json:"from"`
	To                string           `json:"to"`
	FromReleasedAt    string           `json:"from_released_at"`
	ToReleasedAt      string           `json:"to_released_at"`
	DaysBetween       *int             `json:"days_between"`
	RuntimeDeps       depDiff          `json:"runtime_dependencies"`
	DevelopmentDeps   depDiff          `json:"development_dependencies"`
	LicensesFrom      []string         `json:"licenses_from"`
	LicensesTo        []string         `json:"licenses_to"`
	LicenseChanged    bool             `json:"license_changed"`
	RubyVersionFrom   string           `json:"required_ruby_version_from"`
	RubyVersionTo     string           `json:"required_ruby_version_to"`
	FilesFrom         *int             `json:"file_count_from"`
	FilesTo           *int             `json:"file_count_to"`
	FilesAdded        []string         `json:"files_added"`
	FilesRemoved      []string         `json:"files_removed"`
	FilesAddedTotal   int              `json:"files_added_total"`
	FilesRemovedTotal int              `json:"files_removed_total"`
	FetchFailures     []rgFetchFailure `json:"fetch_failures,omitempty"`
}

// diffDeps compares two dependency lists by gem name.
func diffDeps(from, to []rgDependency) depDiff {
	d := depDiff{Added: []depChange{}, Removed: []depChange{}, Changed: []depChange{}}
	fm := map[string]string{}
	for _, x := range from {
		fm[x.Name] = x.Requirements
	}
	tm := map[string]string{}
	for _, x := range to {
		tm[x.Name] = x.Requirements
	}
	for name, req := range tm {
		old, ok := fm[name]
		switch {
		case !ok:
			d.Added = append(d.Added, depChange{Name: name, To: req})
		case old != req:
			d.Changed = append(d.Changed, depChange{Name: name, From: old, To: req})
		}
	}
	for name, req := range fm {
		if _, ok := tm[name]; !ok {
			d.Removed = append(d.Removed, depChange{Name: name, From: req})
		}
	}
	for _, list := range [][]depChange{d.Added, d.Removed, d.Changed} {
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	}
	return d
}

// diffFiles returns files present only in to (added) and only in from (removed).
func diffFiles(from, to []string) (added, removed []string) {
	fs := map[string]bool{}
	for _, f := range from {
		fs[f] = true
	}
	ts := map[string]bool{}
	for _, f := range to {
		ts[f] = true
		if !fs[f] {
			added = append(added, f)
		}
	}
	for _, f := range from {
		if !ts[f] {
			removed = append(removed, f)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	if added == nil {
		added = []string{}
	}
	if removed == nil {
		removed = []string{}
	}
	return added, removed
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, x := range a {
		m[x]++
	}
	for _, x := range b {
		m[x]--
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func capList(list []string, n int) []string {
	if n >= 0 && len(list) > n {
		return list[:n]
	}
	return list
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var maxFiles int
	cmd := &cobra.Command{
		Use:   "compare <gem> <from-version> <to-version>",
		Short: "Diff two versions of a gem: dependencies, files, license, required Ruby and days between releases",
		Long: `Diff two published versions of one gem without downloading either.

Reads both version records (API v2) and both file listings, then reports
runtime and development dependency changes, added and removed files, license
and required_ruby_version changes, and the days between the two releases.`,
		Example: strings.Trim(`
  rubygems-pp-cli compare rack 3.1.8 3.2.0
  rubygems-pp-cli compare rails 7.2.2 8.0.0 --agent --select runtime_dependencies,days_between`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "gem=rack;from-version=3.1.8;to-version=3.2.0"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if maxFiles < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--max-files must not be negative")))
			}
			if len(args) < 3 {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "compare")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("compare needs <gem> <from-version> <to-version>")))
			}
			gem, from, to := strings.TrimSpace(args[0]), strings.TrimSpace(args[1]), strings.TrimSpace(args[2])
			if gem == "" || from == "" || to == "" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("compare needs non-empty <gem> <from-version> <to-version>")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			base := "/api/v2/rubygems/" + rgEscape(gem) + "/versions/"
			var vf, vt rgVersion
			if err := rgGet(ctx, c, base+rgEscape(from)+".json", nil, &vf); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("version %s: %w", from, err), flags)
			}
			if err := rgGet(ctx, c, base+rgEscape(to)+".json", nil, &vt); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("version %s: %w", to, err), flags)
			}
			rep := compareReport{
				Gem: gem, From: vf.Number, To: vt.Number,
				FromReleasedAt: vf.CreatedAt, ToReleasedAt: vt.CreatedAt,
				RuntimeDeps:     diffDeps(vf.Dependencies.Runtime, vt.Dependencies.Runtime),
				DevelopmentDeps: diffDeps(vf.Dependencies.Development, vt.Dependencies.Development),
				LicensesFrom:    append([]string{}, vf.Licenses...),
				LicensesTo:      append([]string{}, vt.Licenses...),
				RubyVersionFrom: vf.RubyVersion, RubyVersionTo: vt.RubyVersion,
				FilesAdded: []string{}, FilesRemoved: []string{},
			}
			rep.LicenseChanged = !sameStringSet(vf.Licenses, vt.Licenses)
			if tf, ok := rgParseTime(vf.CreatedAt); ok {
				if tt, ok := rgParseTime(vt.CreatedAt); ok {
					d := int(tt.Sub(tf).Hours() / 24)
					rep.DaysBetween = &d
				}
			}
			var canceledErr error
			if ctx.Err() != nil {
				canceledErr = ctx.Err()
			}
			var filesFrom, filesTo []string
			var errFrom, errTo error
			if canceledErr == nil {
				filesFrom, errFrom = rgContents(ctx, c, base+rgEscape(from)+"/contents.json")
				if errFrom != nil {
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: "contents " + from, Error: errFrom.Error()})
					canceledErr = rgContextCancelErr(ctx, errFrom)
				}
			} else {
				errFrom = canceledErr
			}
			if canceledErr == nil {
				filesTo, errTo = rgContents(ctx, c, base+rgEscape(to)+"/contents.json")
				if errTo != nil {
					rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: "contents " + to, Error: errTo.Error()})
					canceledErr = rgContextCancelErr(ctx, errTo)
				}
			} else {
				errTo = canceledErr
			}
			if errFrom == nil && errTo == nil {
				nf, nt := len(filesFrom), len(filesTo)
				rep.FilesFrom, rep.FilesTo = &nf, &nt
				added, removed := diffFiles(filesFrom, filesTo)
				rep.FilesAddedTotal, rep.FilesRemovedTotal = len(added), len(removed)
				rep.FilesAdded, rep.FilesRemoved = capList(added, maxFiles), capList(removed, maxFiles)
			} else if len(rep.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: file listing unavailable for %d of 2 versions; file diff omitted\n", len(rep.FetchFailures))
			}
			var printErr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				printErr = printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s -> %s\n", terminalText(w, gem), terminalText(w, rep.From), terminalText(w, rep.To))
				if rep.DaysBetween != nil {
					fmt.Fprintf(w, "  days between releases: %d\n", *rep.DaysBetween)
				}
				printDepDiff := func(label string, d depDiff) {
					fmt.Fprintf(w, "  %s: +%d -%d ~%d\n", label, len(d.Added), len(d.Removed), len(d.Changed))
					for _, x := range d.Added {
						fmt.Fprintf(w, "    + %s %s\n", terminalText(w, x.Name), terminalText(w, x.To))
					}
					for _, x := range d.Removed {
						fmt.Fprintf(w, "    - %s %s\n", terminalText(w, x.Name), terminalText(w, x.From))
					}
					for _, x := range d.Changed {
						fmt.Fprintf(w, "    ~ %s %s -> %s\n", terminalText(w, x.Name), terminalText(w, x.From), terminalText(w, x.To))
					}
				}
				printDepDiff("runtime deps", rep.RuntimeDeps)
				printDepDiff("development deps", rep.DevelopmentDeps)
				if rep.LicenseChanged {
					fmt.Fprintf(w, "  license: %s -> %s\n", terminalText(w, fmt.Sprintf("%v", rep.LicensesFrom)), terminalText(w, fmt.Sprintf("%v", rep.LicensesTo)))
				}
				if rep.RubyVersionFrom != rep.RubyVersionTo {
					fmt.Fprintf(w, "  required ruby: %s -> %s\n", terminalText(w, rep.RubyVersionFrom), terminalText(w, rep.RubyVersionTo))
				}
				if rep.FilesFrom != nil {
					fmt.Fprintf(w, "  files: %d -> %d (+%d -%d)\n", *rep.FilesFrom, *rep.FilesTo, rep.FilesAddedTotal, rep.FilesRemovedTotal)
					for _, f := range rep.FilesAdded {
						fmt.Fprintf(w, "    + %s\n", terminalText(w, f))
					}
					for _, f := range rep.FilesRemoved {
						fmt.Fprintf(w, "    - %s\n", terminalText(w, f))
					}
				}
			}
			if printErr != nil {
				return printErr
			}
			if canceledErr != nil {
				return classifyAPIErrorOnly(fmt.Errorf("compare interrupted: %w", canceledErr))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&maxFiles, "max-files", 50, "Maximum added and removed file paths to list (totals are always reported)")
	return cmd
}
