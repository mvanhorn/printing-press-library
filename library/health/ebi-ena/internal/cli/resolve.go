// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type resolvedAccession struct {
	Accession string         `json:"accession"`
	Kind      string         `json:"kind"`
	Result    string         `json:"result,omitempty"`
	Found     bool           `json:"found"`
	Record    map[string]any `json:"record,omitempty"`
	Error     string         `json:"error,omitempty"`
	Note      string         `json:"note,omitempty"`
}

// resolveFields lists the core fields fetched per result type.
var resolveFields = map[string]string{
	"study":           "study_accession,secondary_study_accession,study_title,tax_id,scientific_name,first_public",
	"sample":          "sample_accession,secondary_sample_accession,sample_title,tax_id,scientific_name,country,collection_date",
	"read_experiment": "experiment_accession,study_accession,sample_accession,library_strategy,library_layout,instrument_model",
	"read_run":        "run_accession,experiment_accession,study_accession,sample_accession,library_strategy,library_layout,instrument_model,read_count,base_count",
	"analysis":        "analysis_accession,study_accession,sample_accession,analysis_type,analysis_title",
	"assembly":        "accession,version,assembly_name,assembly_level,tax_id,scientific_name",
	"taxon":           "tax_id,scientific_name,tax_lineage,tax_division",
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve [accession...]",
		Short: "Identify what kind of ENA, SRA or DDBJ record an accession is and fetch its core fields in one step.",
		Long: `Use this command to identify what an accession is and fetch its core record.
Do NOT use this command for FASTQ/FTP links; use 'runs-for' instead.

Accepts project (PRJ*), study (ERP/SRP/DRP), sample (SAM*, ERS/SRS/DRS),
experiment (ERX/SRX/DRX), run (ERR/SRR/DRR), analysis (ERZ), assembly (GCA_/GCF_)
and numeric taxon IDs, mixed in one call.`,
		Example: strings.Trim(`
  ebi-ena-pp-cli resolve SRR1553610 ERP001736 SAMEA2627327 --agent
  ebi-ena-pp-cli resolve 9606`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=SRR1553610"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one accession is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			out := make([]resolvedAccession, 0, len(args))
			found := 0
			var firstErr error
			for _, raw := range args {
				acc := strings.ToUpper(strings.TrimSpace(raw))
				kind, ok := classifyAccession(acc)
				if !ok {
					out = append(out, resolvedAccession{Accession: raw, Kind: "unknown", Error: "accession does not match any INSDC prefix pattern"})
					continue
				}
				r := resolvedAccession{Accession: raw, Kind: kind.Kind, Result: kind.Result}
				params := map[string]string{"result": kind.Result, "fields": resolveFields[kind.Result], "limit": "1"}
				switch kind.Result {
				case "taxon":
					params["query"] = fmt.Sprintf("tax_eq(%s)", acc)
				case "assembly":
					// ENA stores the assembly version in its own column.
					base, version, _ := strings.Cut(acc, ".")
					if strings.HasPrefix(base, "GCF_") {
						// RefSeq assemblies live at NCBI; ENA indexes the paired GCA_,
						// whose version numbering differs, so the version is dropped.
						base = "GCA_" + strings.TrimPrefix(base, "GCF_")
						version = ""
						r.Note = "RefSeq GCF_ accession matched to its paired GenBank GCA_ record"
					}
					params["query"] = fmt.Sprintf(`accession="%s"`, base)
					if version != "" {
						params["query"] += " AND version=" + version
					}
				default:
					params["query"] = fmt.Sprintf(`%s="%s"`, kind.Field, acc)
				}
				rows, err := enaGetRows(ctx, c, "/search", params)
				if err != nil {
					r.Error = err.Error()
					if firstErr == nil {
						firstErr = err
					}
				} else if len(rows) > 0 {
					r.Found = true
					r.Record = rows[0]
					found++
				}
				out = append(out, r)
			}
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, "accession", "kind", "result", "found", "record", "error"); err != nil {
				return err
			}
			if found == 0 && firstErr != nil {
				return classifyAPIError(cmd.ErrOrStderr(), firstErr, flags)
			}
			if found == 0 {
				return notFoundErr(fmt.Errorf("none of the %d accession(s) were found in ENA", len(args)))
			}
			return nil
		},
	}
	return cmd
}
