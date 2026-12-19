// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newDepGraphCmd(flags))
	})
}

func newDepGraphCmd(flags *rootFlags) *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "graph <system> <package> [version]",
		Short: "Render a version's resolved dependency graph as Graphviz DOT or Mermaid",
		Long:  "Render the resolved dependency graph (npm, pypi, maven, cargo) as Graphviz DOT (default) or a Mermaid flowchart. The version defaults to the package's default version. Pipe DOT output to Graphviz to render it, for example into 'dot -Tsvg'.",
		Example: strings.Trim(`
  deps-dev-pp-cli graph npm express 4.18.2
  deps-dev-pp-cli graph cargo serde --format mermaid`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "system=npm;package=express;version=4.18.2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "graph")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("graph needs <system> <package> [version]"))
			}
			if format != "dot" && format != "mermaid" {
				return usageErr(fmt.Errorf("--format must be dot or mermaid, got %q", format))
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
			c, err := flags.newClient()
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
			g, graphErrs, err := fetchGraph(ctx, c, system, args[1], version)
			if err != nil {
				return err
			}
			warnGraphErrors(cmd.ErrOrStderr(), graphErrs)
			var b strings.Builder
			label := func(i int) string { return sanitizeText(g.Nodes[i].VersionKey.String()) }
			if format == "dot" {
				b.WriteString("digraph deps {\n  rankdir=LR;\n  node [shape=box];\n")
				for i := range g.Nodes {
					fmt.Fprintf(&b, "  n%d [label=%s];\n", i, strconv.Quote(label(i)))
				}
				for _, e := range g.Edges {
					if e.FromNode < 0 || e.FromNode >= len(g.Nodes) || e.ToNode < 0 || e.ToNode >= len(g.Nodes) {
						continue
					}
					fmt.Fprintf(&b, "  n%d -> n%d [label=%s];\n", e.FromNode, e.ToNode, strconv.Quote(sanitizeText(e.Requirement)))
				}
				b.WriteString("}\n")
			} else {
				b.WriteString("flowchart LR\n")
				for i := range g.Nodes {
					fmt.Fprintf(&b, "  n%d[\"%s\"]\n", i, strings.ReplaceAll(label(i), `"`, "'"))
				}
				for _, e := range g.Edges {
					if e.FromNode < 0 || e.FromNode >= len(g.Nodes) || e.ToNode < 0 || e.ToNode >= len(g.Nodes) {
						continue
					}
					fmt.Fprintf(&b, "  n%d --> n%d\n", e.FromNode, e.ToNode)
				}
			}
			if wantsMachineOutput(flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"system": system, "package": args[1], "version": version, "format": format,
					"nodes": len(g.Nodes), "edges": len(g.Edges), "graph": b.String(),
					"graph_errors": graphErrs,
				}, flags); err != nil {
					return err
				}
			} else if _, err := fmt.Fprint(cmd.OutOrStdout(), b.String()); err != nil {
				return err
			}
			if len(graphErrs) > 0 {
				return apiErr(incompleteGateErr("dependency graph", len(graphErrs), 0))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "dot", "Output format: dot or mermaid")
	return cmd
}
