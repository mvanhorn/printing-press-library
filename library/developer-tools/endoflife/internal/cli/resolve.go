// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: purl / CPE / repology id -> product -> cycle -> support status.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type resolveRow struct {
	Identifier     string `json:"identifier"`
	IdentifierType string `json:"identifier_type,omitempty"`
	MatchedID      string `json:"matched_id,omitempty"`
	Product        string `json:"product,omitempty"`
	Version        string `json:"version,omitempty"`
	Cycle          string `json:"cycle,omitempty"`
	Status         string `json:"status"`
	EolFrom        string `json:"eol_from,omitempty"`
	DaysToEOL      *int   `json:"days_to_eol"`
	Latest         string `json:"latest,omitempty"`
	Note           string `json:"note,omitempty"`
}

var resolveKeep = []string{"identifier", "product", "version", "cycle", "status", "eol_from", "days_to_eol", "latest", "note"}

// splitIdentifier separates the product-level identifier from the version
// it carries. Supported shapes:
//
//	pkg:npm/react@17.0.2?arch=x64  -> pkg:npm/react, 17.0.2
//	cpe:2.3:a:vendor:product:1.2:* -> cpe:2.3:a:vendor:product, 1.2
//	cpe:/a:vendor:product:1.2      -> cpe:/a:vendor:product, 1.2
//	anything else                  -> unchanged, ""
func splitIdentifier(id string) (string, string, string) {
	id = strings.TrimSpace(id)
	lower := strings.ToLower(id)
	switch {
	case strings.HasPrefix(lower, "pkg:"):
		base := id
		if i := strings.IndexAny(base, "?#"); i >= 0 {
			base = base[:i]
		}
		version := ""
		slash := strings.LastIndex(base, "/")
		if at := strings.LastIndex(base, "@"); at > slash && at > 0 {
			version = base[at+1:]
			base = base[:at]
		}
		return base, version, "purl"
	case strings.HasPrefix(lower, "cpe:2.3:"):
		parts := strings.Split(id, ":")
		if len(parts) >= 5 {
			version := ""
			if len(parts) >= 6 && parts[5] != "*" && parts[5] != "-" {
				version = parts[5]
			}
			return strings.Join(parts[:5], ":"), version, "cpe"
		}
		return id, "", "cpe"
	case strings.HasPrefix(lower, "cpe:/"):
		parts := strings.Split(id, ":")
		if len(parts) >= 4 {
			version := ""
			if len(parts) >= 5 && parts[4] != "" {
				version = parts[4]
			}
			return strings.Join(parts[:4], ":"), version, "cpe"
		}
		return id, "", "cpe"
	}
	return id, "", ""
}

// identifierWithoutVersion keeps purl qualifiers (some endoflife.date
// identifiers carry them, e.g. pkg:oci/caddy?repository_url=...) while
// dropping the version, so both qualified and bare ids can match.
func identifierWithoutVersion(raw, base string) string {
	if !strings.HasPrefix(strings.ToLower(raw), "pkg:") {
		return base
	}
	if i := strings.Index(raw, "?"); i >= 0 {
		q := raw[i:]
		if j := strings.Index(q, "#"); j >= 0 {
			q = q[:j]
		}
		return base + q
	}
	return base
}

// identifierKeys returns the lookup keys for an identifier: the lowercased
// id, its qualifier-free purl base, and for CPEs a binding-neutral
// part:vendor:product key so CPE 2.2 (cpe:/a:...) and 2.3 (cpe:2.3:a:...)
// forms match each other.
func identifierKeys(id string) []string {
	id = strings.ToLower(strings.TrimSpace(id))
	keys := []string{id}
	if strings.HasPrefix(id, "pkg:") {
		if i := strings.IndexAny(id, "?#"); i >= 0 {
			keys = append(keys, id[:i])
		}
	}
	var fields []string
	switch {
	case strings.HasPrefix(id, "cpe:2.3:"):
		parts := strings.Split(id, ":")
		if len(parts) >= 5 {
			fields = parts[2:5]
		}
	case strings.HasPrefix(id, "cpe:/"):
		parts := strings.Split(strings.TrimPrefix(id, "cpe:/"), ":")
		if len(parts) >= 3 {
			fields = parts[0:3]
		}
	}
	if len(fields) == 3 {
		keys = append(keys, "cpe-key:"+strings.Join(fields, ":"))
	}
	return keys
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var version string
	var stdin bool

	cmd := &cobra.Command{
		Use:   "resolve <purl|cpe|repology-id>...",
		Short: "Turn a purl, CPE or repology id into the endoflife.date product, release cycle and support status.",
		Long: `Use this command when the input is a purl, CPE or repology id. Do NOT use it for product@version pairs; use 'stack check' instead.

The version is read from the identifier (purl @version, CPE version field) or
from --version. Without a version the product is still resolved and the
status is reported as unknown-cycle.`,
		Example: strings.Trim(`
  endoflife-pp-cli resolve pkg:npm/react@17.0.2 --agent
  endoflife-pp-cli resolve cpe:2.3:a:nodejs:node.js:20.11.0`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "<identifier>=pkg:npm/react@17.0.2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			inputs := append([]string{}, args...)
			if stdin {
				lines, err := readPairLines(os.Stdin)
				if err != nil {
					return usageErr(fmt.Errorf("reading stdin: %w", err))
				}
				inputs = append(inputs, lines...)
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give at least one purl, CPE or repology id (or --stdin)"))
			}
			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			index := map[string]*eolProduct{}
			idType := map[string]string{}
			for i := range snap.Products {
				p := &snap.Products[i]
				for _, ident := range p.Identifiers {
					for _, key := range identifierKeys(ident.ID) {
						if _, seen := index[key]; !seen {
							index[key] = p
							idType[key] = ident.Type
						}
					}
				}
			}
			today := eolToday()
			var rows []resolveRow
			resolved := 0
			for _, in := range inputs {
				base, v, kind := splitIdentifier(in)
				if version != "" {
					v = version
				}
				row := resolveRow{Identifier: in, IdentifierType: kind, Version: v}
				var p *eolProduct
				var key string
				for _, k := range identifierKeys(identifierWithoutVersion(in, base)) {
					if p = index[k]; p != nil {
						key = k
						break
					}
				}
				if p == nil && kind == "" {
					// repology identifiers are bare project names; accept a "repology:" prefix.
					key = strings.TrimPrefix(strings.ToLower(base), "repology:")
					p = index[key]
				}
				if p == nil {
					row.Status = "unknown-identifier"
					row.Note = "endoflife.date lists no product for this identifier"
					rows = append(rows, row)
					continue
				}
				resolved++
				row.Product = p.Name
				row.MatchedID = key
				if row.IdentifierType == "" {
					row.IdentifierType = idType[key]
				}
				if v == "" {
					row.Status = "unknown-cycle"
					row.Note = "identifier carries no version; pass --version"
					rows = append(rows, row)
					continue
				}
				r := p.matchCycle(v)
				if r == nil {
					row.Status = "unknown-cycle"
					row.Note = fmt.Sprintf("no %s release cycle matches %q", p.Name, v)
					rows = append(rows, row)
					continue
				}
				row.Cycle = r.Name
				row.Status, row.DaysToEOL = eolStatus(r, today, 90)
				row.EolFrom = strPtrValue(r.EolFrom)
				row.Latest = latestName(r)
				rows = append(rows, row)
			}
			headers := []string{"IDENTIFIER", "PRODUCT", "VERSION", "CYCLE", "STATUS", "EOL", "LATEST"}
			var table [][]string
			for _, r := range rows {
				table = append(table, []string{r.Identifier, dashIfEmpty(r.Product), dashIfEmpty(r.Version), dashIfEmpty(r.Cycle), r.Status, dashIfEmpty(r.EolFrom), dashIfEmpty(r.Latest)})
			}
			if err := printEOLRows(cmd, flags, rows, headers, table, resolveKeep); err != nil {
				return err
			}
			if resolved == 0 {
				return notFoundErr(fmt.Errorf("no identifier matched an endoflife.date product"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&version, "version", "", "Version to check when the identifier carries none (overrides the identifier's version)")
	cmd.Flags().BoolVar(&stdin, "stdin", false, "Also read identifiers from stdin, one per line")
	return cmd
}
