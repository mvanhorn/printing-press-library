// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/rxnorm/internal/client"
	"github.com/spf13/cobra"
)

type remapConcept struct {
	RxCUI  string `json:"rxcui"`
	Name   string `json:"name"`
	TTY    string `json:"tty"`
	Active string `json:"active,omitempty"`
}

type remapRow struct {
	Input        string         `json:"input"`
	Name         string         `json:"name,omitempty"`
	TTY          string         `json:"tty,omitempty"`
	Status       string         `json:"status,omitempty"`
	IsCurrent    bool           `json:"is_current"`
	Replacements []remapConcept `json:"replacements"`
	Via          string         `json:"via,omitempty"`
	Error        string         `json:"error,omitempty"`
}

func newNovelRemapCmd(flags *rootFlags) *cobra.Command {
	var file string
	var onlyChanged bool
	cmd := &cobra.Command{
		Use:   "remap [rxcui...]",
		Short: "Find retired or remapped RXCUIs in a list and their current active replacements.",
		Long: strings.Trim(`
Use this command to find retired RXCUIs in a list and their active replacements.
Do NOT use this command for NDCs; use 'ndc audit' instead.

For each RXCUI, reads RxNorm history status. Remapped and quantified concepts
list their replacement concepts; obsolete or not-current concepts with no direct
remap fall back to RxNorm's active-product search.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli remap 1000004 617314 --agent
  rxnorm-pp-cli remap --file stored_rxcuis.txt --changed-only --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "rxcui=1000004"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "remap")
			}
			inputs, err := collectInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("provide at least one RXCUI as an argument or via --file"))
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			// errs covers every lookup, including rows --changed-only hides, so
			// filtering never turns a partial success into an all-failed exit.
			rows := make([]remapRow, 0, len(inputs))
			errs := make([]string, 0, len(inputs))
			for _, in := range inputs {
				// --timeout bounds each lookup, not the whole batch.
				ctx, cancel := boundCtx(cmd.Context(), flags)
				row := remapOne(ctx, c, in)
				cancel()
				errs = append(errs, row.Error)
				if onlyChanged && strings.EqualFold(row.Status, "Active") && row.Error == "" {
					continue
				}
				rows = append(rows, row)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				t := make([][]string, 0, len(rows))
				for _, r := range rows {
					var ids []string
					for _, x := range r.Replacements {
						ids = append(ids, x.RxCUI)
					}
					t = append(t, []string{r.Input, r.Status, r.Name, strings.Join(ids, " "), r.Via, r.Error})
				}
				if err := flags.printTable(cmd, []string{"RXCUI", "STATUS", "NAME", "REPLACEMENTS", "VIA", "ERROR"}, t); err != nil {
					return err
				}
				return allRowsFailed(errs)
			}
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "error"); err != nil {
				return err
			}
			return allRowsFailed(errs)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read one RXCUI per line from this file ('-' for stdin)")
	cmd.Flags().BoolVar(&onlyChanged, "changed-only", false, "Omit RXCUIs that are still Active")
	return cmd
}

// remapOne reads one RXCUI's history status and its replacements.
func remapOne(ctx context.Context, c *client.Client, in string) remapRow {
	row := remapRow{Input: in, Replacements: []remapConcept{}}
	if !isAllDigits(in) {
		row.Error = "RXCUI must be numeric"
		return row
	}
	var h struct {
		H struct {
			Meta struct {
				Status    string `json:"status"`
				IsCurrent string `json:"isCurrent"`
			} `json:"metaData"`
			Attr struct {
				Name string `json:"name"`
				TTY  string `json:"tty"`
			} `json:"attributes"`
			Derived struct {
				Remapped []struct {
					RxCUI  string `json:"remappedRxCui"`
					Name   string `json:"remappedName"`
					TTY    string `json:"remappedTTY"`
					Active string `json:"remappedActive"`
				} `json:"remappedConcept"`
				Quantified []struct {
					RxCUI  string `json:"quantifiedRxcui"`
					Name   string `json:"quantifiedName"`
					TTY    string `json:"quantifiedTTY"`
					Active string `json:"quantifiedActive"`
				} `json:"quantifiedConcept"`
			} `json:"derivedConcepts"`
		} `json:"rxcuiStatusHistory"`
	}
	if err := rxGet(ctx, c, "/rxcui/"+in+"/historystatus.json", nil, &h); err != nil {
		row.Error = err.Error()
		return row
	}
	row.Status, row.Name, row.TTY = h.H.Meta.Status, h.H.Attr.Name, h.H.Attr.TTY
	row.IsCurrent = strings.EqualFold(h.H.Meta.IsCurrent, "YES")
	for _, r := range h.H.Derived.Remapped {
		row.Replacements = append(row.Replacements, remapConcept{r.RxCUI, r.Name, r.TTY, r.Active})
		row.Via = "remapped"
	}
	for _, q := range h.H.Derived.Quantified {
		row.Replacements = append(row.Replacements, remapConcept{q.RxCUI, q.Name, q.TTY, q.Active})
		row.Via = "quantified"
	}
	if row.Status == "" {
		row.Status = "Unknown"
	}
	hasActive := false
	for _, r := range row.Replacements {
		if strings.EqualFold(r.Active, "YES") {
			hasActive = true
		}
	}
	if !hasActive && !strings.EqualFold(row.Status, "Active") && !strings.EqualFold(row.Status, "Unknown") {
		var act struct {
			MinConceptGroup struct {
				MinConcept []conceptProps `json:"minConcept"`
			} `json:"minConceptGroup"`
		}
		if err := rxGet(ctx, c, "/rxcui/"+in+"/active.json", nil, &act); err != nil {
			row.Error = "active products lookup failed: " + err.Error()
		} else {
			for _, m := range act.MinConceptGroup.MinConcept {
				row.Replacements = append(row.Replacements, remapConcept{RxCUI: m.RxCUI, Name: m.Name, TTY: m.TTY, Active: "YES"})
				row.Via = "active-products"
			}
		}
	}
	return row
}
