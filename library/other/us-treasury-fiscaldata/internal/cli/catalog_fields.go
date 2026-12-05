// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type catalogField struct {
	ColumnName string `json:"column_name"`
	PrettyName string `json:"pretty_name"`
	DataType   string `json:"data_type"`
	Definition string `json:"definition"`
	IsRequired any    `json:"is_required"`
	SortOrder  any    `json:"sort_order_nbr"`
}

type catalogTable struct {
	TableName       string         `json:"table_name"`
	EndpointTxt     string         `json:"endpoint_txt"`
	UpdateFrequency string         `json:"update_frequency"`
	EarliestDate    string         `json:"earliest_date"`
	LatestDate      string         `json:"latest_date"`
	RowCount        any            `json:"row_count"`
	Fields          []catalogField `json:"fields"`
}

type catalogDataset struct {
	Title       string         `json:"title"`
	DatasetPath string         `json:"dataset_path"`
	APIs        []catalogTable `json:"apis"`
}

type catalogFieldOut struct {
	Name       string `json:"name"`
	Label      string `json:"label"`
	Type       string `json:"type"`
	Definition string `json:"definition"`
}

type catalogFieldsView struct {
	Dataset         string            `json:"dataset"`
	Table           string            `json:"table"`
	Endpoint        string            `json:"endpoint"`
	Command         string            `json:"command"`
	UpdateFrequency string            `json:"update_frequency"`
	EarliestDate    string            `json:"earliest_date"`
	LatestDate      string            `json:"latest_date"`
	RowCount        any               `json:"row_count"`
	Fields          []catalogFieldOut `json:"fields"`
}

func catalogKebab(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// catalogCommandFor mirrors how the CLI names table commands: the dataset
// slug, plus the table slug when the dataset has more than one table.
func catalogCommandFor(ds catalogDataset, t catalogTable) string {
	dsSlug := catalogKebab(ds.DatasetPath)
	tables := 0
	for _, a := range ds.APIs {
		if a.EndpointTxt != "" {
			tables++
		}
	}
	if tables <= 1 {
		return dsSlug
	}
	return dsSlug + " " + catalogKebab(lastPathSegment(t.EndpointTxt))
}

func lastPathSegment(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func newNovelCatalogFieldsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fields [table]",
		Short: "Field names, labels, data types and definitions for any table, looked up by API path or command name.",
		Long: strings.Trim(`
Look up a Fiscal Data table in the live metadata catalog and list its fields
with labels, data types and definitions, plus the table's update frequency and
date coverage. The table can be given as the API table name (debt_to_penny),
the endpoint path, the table title, or the CLI command name
("daily-treasury-statement operating-cash-balance"). Use it before writing a
--filter, --sort or --fields expression: an unknown field name makes the API
return a bare 404.
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli catalog fields debt_to_penny
  us-treasury-fiscaldata-pp-cli catalog fields "daily-treasury-statement operating-cash-balance" --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "table=debt_to_penny"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "catalog fields")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a table argument is required (e.g. debt_to_penny)"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(ctx, pathMetadata, nil)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var datasets []catalogDataset
			if err := json.Unmarshal(raw, &datasets); err != nil {
				return apiErr(fmt.Errorf("parsing metadata catalog: %w", err))
			}
			q := strings.ToLower(strings.Trim(query, "/ "))
			qKebab := catalogKebab(q)
			var hitDS *catalogDataset
			var hit *catalogTable
			for i := range datasets {
				ds := &datasets[i]
				for j := range ds.APIs {
					t := &ds.APIs[j]
					if t.EndpointTxt == "" {
						continue
					}
					seg := strings.ToLower(lastPathSegment(t.EndpointTxt))
					cmdName := catalogCommandFor(*ds, *t)
					if q == seg || qKebab == catalogKebab(seg) ||
						q == strings.ToLower(strings.Trim(t.EndpointTxt, "/")) ||
						strings.EqualFold(query, t.TableName) ||
						qKebab == catalogKebab(cmdName) {
						hitDS, hit = ds, t
						break
					}
				}
				if hit != nil {
					break
				}
			}
			if hit == nil {
				return notFoundErr(fmt.Errorf("no Fiscal Data table matches %q; run 'us-treasury-fiscaldata-pp-cli catalog --select title,apis.endpoint_txt' to list tables", query))
			}
			fields := append([]catalogField(nil), hit.Fields...)
			sort.SliceStable(fields, func(i, j int) bool {
				a, _ := parseAmount(fmt.Sprint(fields[i].SortOrder))
				b, _ := parseAmount(fmt.Sprint(fields[j].SortOrder))
				return a < b
			})
			view := catalogFieldsView{
				Dataset: hitDS.Title, Table: hit.TableName, Endpoint: hit.EndpointTxt,
				Command:         "us-treasury-fiscaldata-pp-cli " + catalogCommandFor(*hitDS, *hit),
				UpdateFrequency: hit.UpdateFrequency, EarliestDate: hit.EarliestDate,
				LatestDate: hit.LatestDate, RowCount: hit.RowCount,
				Fields: make([]catalogFieldOut, 0, len(fields)),
			}
			for _, f := range fields {
				view.Fields = append(view.Fields, catalogFieldOut{Name: f.ColumnName, Label: f.PrettyName, Type: f.DataType, Definition: strings.TrimSpace(f.Definition)})
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "dataset", "table", "endpoint", "command", "fields")
		},
	}
	return cmd
}
