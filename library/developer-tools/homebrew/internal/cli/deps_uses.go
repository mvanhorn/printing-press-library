// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type depsReport struct {
	Formula string    `json:"formula"`
	Direct  []string  `json:"direct"`
	Build   []string  `json:"build,omitempty"`
	All     []depNode `json:"all"`
	Count   int       `json:"transitive_count"`
}

func newDepsCmd(flags *rootFlags) *cobra.Command {
	var tree, includeBuild bool
	var dbPath string
	cmd := &cobra.Command{
		Use:         "deps <formula>",
		Short:       "Show a formula's runtime dependencies, recursively, from the synced catalog (no brew needed)",
		Example:     "  homebrew-pp-cli deps ffmpeg --agent\n  homebrew-pp-cli deps wget --tree",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "name=wget"},
		Args:        cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "deps")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("deps needs one formula name, e.g. deps wget"))
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, true, false)
			if err != nil {
				return err
			}
			defer closeFn()
			name, ok := cat.resolveFormula(args[0])
			if !ok {
				return notFoundErr(fmt.Errorf("formula %q not found in the synced catalog", args[0]))
			}
			f := cat.Formulae[name]
			all := cat.transitiveDeps(name, includeBuild)
			rep := depsReport{Formula: name, Direct: append([]string{}, f.Dependencies...), All: all, Count: len(all)}
			if includeBuild {
				rep.Build = f.BuildDependencies
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			if tree {
				printDepTree(cmd, cat, name, includeBuild)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %d direct, %d transitive\n", name, len(rep.Direct), rep.Count)
			for _, n := range all {
				fmt.Fprintln(cmd.OutOrStdout(), n.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&tree, "tree", false, "Print an indented tree (human output)")
	cmd.Flags().BoolVar(&includeBuild, "include-build", false, "Include the formula's own build dependencies")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func printDepTree(cmd *cobra.Command, cat *brewCatalog, root string, includeBuild bool) {
	seen := map[string]bool{}
	var walk func(name string, depth int, top bool)
	walk = func(name string, depth int, top bool) {
		fmt.Fprintf(cmd.OutOrStdout(), "%s%s\n", strings.Repeat("  ", depth), name)
		if seen[name] {
			return
		}
		seen[name] = true
		f := cat.Formulae[name]
		if f == nil {
			return
		}
		deps := f.Dependencies
		if includeBuild && top {
			deps = append(append([]string{}, deps...), f.BuildDependencies...)
		}
		for _, d := range deps {
			walk(d, depth+1, false)
		}
	}
	walk(root, 0, true)
}

type usesReport struct {
	Formula    string    `json:"formula"`
	Recursive  bool      `json:"recursive"`
	Count      int       `json:"count"`
	Dependents []depNode `json:"dependents"`
}

func newUsesCmd(flags *rootFlags) *cobra.Command {
	var recursive, includeBuild bool
	var dbPath string
	cmd := &cobra.Command{
		Use:   "uses <formula>",
		Short: "List formulae that depend on a formula across the whole catalog (brew uses without brew)",
		Long: "List every formula in the synced catalog that depends on the given formula. Unlike 'brew uses --installed', this covers the whole catalog.\n\n" +
			"Use this command for a plain list of dependents. Do NOT use this command to weigh dependents by installs; use 'impact' instead.",
		Example:     "  homebrew-pp-cli uses openssl@3 --agent\n  homebrew-pp-cli uses libyaml --recursive",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "name=libyaml"},
		Args:        cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "uses")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("uses needs one formula name, e.g. uses openssl@3"))
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, true, false)
			if err != nil {
				return err
			}
			defer closeFn()
			name, ok := cat.resolveFormula(args[0])
			if !ok {
				return notFoundErr(fmt.Errorf("formula %q not found in the synced catalog", args[0]))
			}
			nodes := cat.transitiveDependents(name, includeBuild, recursive)
			rep := usesReport{Formula: name, Recursive: recursive, Count: len(nodes), Dependents: nodes}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			if len(nodes) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No formulae depend on %s.\n", name)
				return nil
			}
			for _, n := range nodes {
				fmt.Fprintln(cmd.OutOrStdout(), n.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Include indirect dependents")
	cmd.Flags().BoolVar(&includeBuild, "include-build", false, "Also count build-only dependencies")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func init() {
	novelCommandHooks = append(novelCommandHooks, func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newDepsCmd(flags))
		addNovelCommandIfAbsent(root, newUsesCmd(flags))
	})
}
